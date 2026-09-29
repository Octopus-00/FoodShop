package passwordtokens

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Beginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

type PostgreSQLStore struct{ db Beginner }

func NewPostgreSQLStore(db Beginner) *PostgreSQLStore { return &PostgreSQLStore{db: db} }

func (s *PostgreSQLStore) Issue(ctx context.Context, params IssueParams) (token PasswordToken, result error) {
	if !validIssueParams(params) {
		return PasswordToken{}, ErrIssueForbidden
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return PasswordToken{}, repositoryError("begin issue", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(context.Background()); result == nil && rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			result = repositoryError("rollback issue", rollbackErr)
		}
	}()

	// Le verrou du User stabilise son état pendant la révocation des anciens
	// tokens, la création du nouveau token et l'audit de sécurité.
	var email, role, firstName, lastName string
	var passwordHash *string
	var active bool
	err = tx.QueryRow(ctx, `SELECT email,password_hash,role::text,active,first_name,last_name FROM users WHERE id=$1 FOR UPDATE;`, params.UserID).
		Scan(&email, &passwordHash, &role, &active, &firstName, &lastName)
	if errors.Is(err, pgx.ErrNoRows) {
		return PasswordToken{}, ErrTargetNotFound
	}
	if err != nil {
		return PasswordToken{}, repositoryError("lock target", err)
	}
	if !active {
		return PasswordToken{}, ErrTargetInactive
	}
	// Un Admin sans mot de passe peut recevoir une nouvelle invitation initiale.
	// Les resets assistés et terminaux d'un Admin restent interdits.
	if params.Purpose == PurposeReset &&
		(params.InitiatedByUserID != nil || params.EventType == EventTerminalReset) && role == "ADMIN" {
		return PasswordToken{}, ErrTargetForbidden
	}
	if params.Purpose == PurposeInvitation && passwordHash != nil {
		return PasswordToken{}, ErrPasswordAlreadySet
	}
	if params.Purpose == PurposeReset && passwordHash == nil {
		return PasswordToken{}, ErrPasswordNotSet
	}

	var now time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp();`).Scan(&now); err != nil {
		return PasswordToken{}, repositoryError("read issue time", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE user_password_tokens SET revoked_at=$3
WHERE user_id=$1 AND purpose=$2 AND consumed_at IS NULL AND revoked_at IS NULL;`, params.UserID, params.Purpose, now); err != nil {
		return PasswordToken{}, repositoryError("revoke previous token", err)
	}
	token = PasswordToken{UserID: params.UserID, Purpose: params.Purpose, TokenHash: params.TokenHash,
		EmailAtIssue: email, CreatedAt: now, ExpiresAt: now.Add(params.Lifetime), InitiatedByUserID: params.InitiatedByUserID,
		RecipientName: firstName + " " + lastName}
	err = tx.QueryRow(ctx, `INSERT INTO user_password_tokens
    (user_id,purpose,token_hash,email_at_issue,created_at,expires_at,initiated_by_user_id)
VALUES ($1,$2,$3,$4,$5,$6,$7)
RETURNING id;`, token.UserID, token.Purpose, token.TokenHash, token.EmailAtIssue,
		token.CreatedAt, token.ExpiresAt, token.InitiatedByUserID).Scan(&token.ID)
	if err != nil {
		return PasswordToken{}, repositoryError("insert token", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO security_events(event_type,target_user_id,actor_user_id,created_at)
VALUES ($1,$2,$3,$4);`, params.EventType, params.UserID, params.InitiatedByUserID, now); err != nil {
		return PasswordToken{}, repositoryError("insert issue event", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return PasswordToken{}, repositoryError("commit issue", err)
	}
	return token, nil
}

func (s *PostgreSQLStore) Revoke(ctx context.Context, tokenID int64) error {
	if tokenID <= 0 {
		return repositoryError("revoke token", errors.New("invalid token id"))
	}
	executor, ok := s.db.(interface {
		Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	})
	if !ok {
		return repositoryError("revoke token", errors.New("exec unsupported"))
	}
	command, err := executor.Exec(ctx, `UPDATE user_password_tokens SET revoked_at=clock_timestamp() WHERE id=$1 AND consumed_at IS NULL AND revoked_at IS NULL;`, tokenID)
	if err != nil || command.RowsAffected() != 1 {
		return repositoryError("revoke token", err)
	}
	return nil
}

func validIssueParams(params IssueParams) bool {
	if params.UserID <= 0 || len(params.TokenHash) != 32 || params.Lifetime <= 0 {
		return false
	}
	if params.Purpose == PurposeInvitation {
		return params.EventType == EventInvitationCreated && params.InitiatedByUserID != nil && *params.InitiatedByUserID > 0
	}
	if params.Purpose != PurposeReset {
		return false
	}
	if params.EventType == EventAdminReset {
		return params.InitiatedByUserID != nil && *params.InitiatedByUserID > 0
	}
	if params.EventType == EventTerminalReset {
		return params.InitiatedByUserID == nil && params.Lifetime == TerminalLifetime
	}
	return params.EventType == EventResetRequested && params.InitiatedByUserID == nil
}

func (s *PostgreSQLStore) Consume(ctx context.Context, params ConsumeParams) (result error) {
	expectedEvent := EventInvitationConsumed
	if params.Purpose == PurposeReset {
		expectedEvent = EventResetCompleted
	}
	if (params.Purpose != PurposeInvitation && params.Purpose != PurposeReset) || params.EventType != expectedEvent || len(params.TokenHash) != 32 || params.PasswordHash == "" {
		return ErrInvalidToken
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return repositoryError("begin consume", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(context.Background()); result == nil && rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			result = repositoryError("rollback consume", rollbackErr)
		}
	}()

	// FOR UPDATE verrouille ensemble le token et son User. Deux consommations
	// concurrentes du même secret ne peuvent donc pas toutes deux observer un
	// token disponible puis valider leur transaction.
	var tokenID, userID int64
	var purpose Purpose
	var emailAtIssue, currentEmail string
	var expiresAt time.Time
	var consumedAt, revokedAt *time.Time
	var passwordHash *string
	var active bool
	err = tx.QueryRow(ctx, `SELECT t.id,t.user_id,t.purpose::text,t.email_at_issue,t.expires_at,
       t.consumed_at,t.revoked_at,u.email,u.password_hash,u.active
FROM user_password_tokens t
JOIN users u ON u.id=t.user_id
WHERE t.token_hash=$1
FOR UPDATE OF t,u;`, params.TokenHash).Scan(&tokenID, &userID, &purpose, &emailAtIssue,
		&expiresAt, &consumedAt, &revokedAt, &currentEmail, &passwordHash, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	if err != nil {
		return repositoryError("lock token", err)
	}
	var now time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp();`).Scan(&now); err != nil {
		return repositoryError("read consume time", err)
	}
	if purpose != params.Purpose || consumedAt != nil || revokedAt != nil || !expiresAt.After(now) ||
		!active || currentEmail != emailAtIssue ||
		(purpose == PurposeInvitation && passwordHash != nil) ||
		(purpose == PurposeReset && passwordHash == nil) {
		return ErrInvalidToken
	}
	// La modification du mot de passe, la consommation, la révocation des autres
	// tokens et de toutes les sessions, puis l'événement de sécurité forment une
	// seule transaction : aucun effet partiel ne survit à un échec.
	if _, err = tx.Exec(ctx, `UPDATE users SET password_hash=$2,password_set_at=$3,
updated_at=GREATEST($3,updated_at+INTERVAL '1 microsecond') WHERE id=$1;`, userID, params.PasswordHash, now); err != nil {
		return repositoryError("set password", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE user_password_tokens SET consumed_at=$2 WHERE id=$1;`, tokenID, now); err != nil {
		return repositoryError("consume token", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE user_password_tokens SET revoked_at=$2
WHERE user_id=$1 AND id<>$3 AND consumed_at IS NULL AND revoked_at IS NULL;`, userID, now, tokenID); err != nil {
		return repositoryError("revoke other tokens", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE sessions SET revoked_at=$2 WHERE user_id=$1 AND revoked_at IS NULL;`, userID, now); err != nil {
		return repositoryError("revoke sessions", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO security_events(event_type,target_user_id,created_at)
VALUES ($1,$2,$3);`, params.EventType, userID, now); err != nil {
		return repositoryError("insert consume event", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return repositoryError("commit consume", err)
	}
	return nil
}

type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database failure" }
func (e databaseCause) Unwrap() error { return e.cause }

func repositoryError(operation string, cause error) error {
	return fmt.Errorf("passwordtokens: %s: %w", operation, databaseCause{cause: cause})
}
