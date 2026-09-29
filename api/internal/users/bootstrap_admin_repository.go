package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// bootstrapAdminAdvisoryLock is reserved for first-Admin creation and recovery.
// 49002003 is already used by Admin activation transitions.
const bootstrapAdminAdvisoryLock int64 = 49002004

func (r *Repository) CreateFirstAdmin(ctx context.Context, params BootstrapAdminParams) (result BootstrapAdminResult, returned error) {
	tx, err := r.beginBootstrapAdmin(ctx)
	if err != nil {
		return result, err
	}
	defer rollbackBootstrapAdmin(tx, &returned)
	if err = lockBootstrapAdmin(ctx, tx); err != nil {
		return result, err
	}
	var adminCount int
	if err = tx.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role='ADMIN';`).Scan(&adminCount); err != nil {
		return result, bootstrapRepositoryError("count administrators", err)
	}
	if adminCount != 0 {
		return result, ErrBootstrapRefused
	}
	var emailExists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE LOWER(email)=LOWER($1));`, params.Email).Scan(&emailExists); err != nil {
		return result, bootstrapRepositoryError("check email", err)
	}
	if emailExists {
		return result, ErrEmailAlreadyExists
	}
	result.Email, result.FirstName, result.LastName, result.Created = params.Email, params.FirstName, params.LastName, true
	err = tx.QueryRow(ctx, `INSERT INTO users
(email,password_hash,password_set_at,first_name,last_name,customer_type,role,active)
VALUES($1,NULL,NULL,$2,$3,'INDIVIDUAL','ADMIN',TRUE) RETURNING id;`, params.Email, params.FirstName, params.LastName).Scan(&result.ID)
	if err != nil {
		return result, mapBootstrapConstraint("insert administrator", err)
	}
	if err = insertBootstrapInvitation(ctx, tx, &result, params); err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO security_events(event_type,target_user_id,actor_user_id,created_at)
VALUES ('USER_CREATED',$1,NULL,$2),('PASSWORD_INVITATION_CREATED',$1,NULL,$2);`, result.ID, result.InvitationExpiresAt.Add(-params.InvitationLifetime)); err != nil {
		return result, bootstrapRepositoryError("insert security events", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return result, bootstrapRepositoryError("commit creation", err)
	}
	return result, nil
}

func (r *Repository) RecoverFirstAdmin(ctx context.Context, params BootstrapAdminParams) (result BootstrapAdminResult, returned error) {
	tx, err := r.beginBootstrapAdmin(ctx)
	if err != nil {
		return result, err
	}
	defer rollbackBootstrapAdmin(tx, &returned)
	if err = lockBootstrapAdmin(ctx, tx); err != nil {
		return result, err
	}
	var adminCount int
	if err = tx.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role='ADMIN';`).Scan(&adminCount); err != nil {
		return result, bootstrapRepositoryError("count administrators", err)
	}
	if adminCount != 1 {
		return result, ErrBootstrapRefused
	}
	var active, passwordSet bool
	err = tx.QueryRow(ctx, `SELECT id,email,first_name,last_name,active,password_hash IS NOT NULL
FROM users WHERE role='ADMIN' FOR UPDATE;`).Scan(&result.ID, &result.Email, &result.FirstName, &result.LastName, &active, &passwordSet)
	if err != nil {
		return result, bootstrapRepositoryError("lock administrator", err)
	}
	if result.ID != params.AdminID || result.Email != params.ExpectedEmail || !active || passwordSet {
		return result, ErrBootstrapRefused
	}
	var now time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp();`).Scan(&now); err != nil {
		return result, bootstrapRepositoryError("read recovery time", err)
	}
	if params.NewEmail != "" {
		var emailExists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE LOWER(email)=LOWER($1) AND id<>$2);`, params.NewEmail, result.ID).Scan(&emailExists); err != nil {
			return result, bootstrapRepositoryError("check recovery email", err)
		}
		if emailExists {
			return result, ErrEmailAlreadyExists
		}
		if _, err = tx.Exec(ctx, `UPDATE users SET email=$2,updated_at=GREATEST($3,updated_at+INTERVAL '1 microsecond') WHERE id=$1;`, result.ID, params.NewEmail, now); err != nil {
			return result, mapBootstrapConstraint("update administrator email", err)
		}
		if _, err = tx.Exec(ctx, revokeOpenPasswordTokensSQL, result.ID, now); err != nil {
			return result, bootstrapRepositoryError("revoke password tokens", err)
		}
		result.Email, result.EmailChanged = params.NewEmail, true
	} else if _, err = tx.Exec(ctx, `UPDATE user_password_tokens SET revoked_at=$2
WHERE user_id=$1 AND purpose='INVITATION' AND consumed_at IS NULL AND revoked_at IS NULL;`, result.ID, now); err != nil {
		return result, bootstrapRepositoryError("revoke invitations", err)
	}
	if err = insertBootstrapInvitationAt(ctx, tx, &result, params, now); err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO security_events(event_type,target_user_id,actor_user_id,created_at)
VALUES ('PASSWORD_INVITATION_CREATED',$1,NULL,$2);`, result.ID, now); err != nil {
		return result, bootstrapRepositoryError("insert invitation event", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return result, bootstrapRepositoryError("commit recovery", err)
	}
	return result, nil
}

func (r *Repository) RevokeBootstrapInvitation(ctx context.Context, tokenID int64) error {
	executor, ok := r.db.(interface {
		Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	})
	if !ok || tokenID <= 0 {
		return bootstrapRepositoryError("revoke invitation", errors.New("execution unavailable"))
	}
	tag, err := executor.Exec(ctx, `UPDATE user_password_tokens SET revoked_at=clock_timestamp()
WHERE id=$1 AND purpose='INVITATION' AND consumed_at IS NULL AND revoked_at IS NULL;`, tokenID)
	if err != nil || tag.RowsAffected() != 1 {
		return bootstrapRepositoryError("revoke invitation", err)
	}
	return nil
}

func (r *Repository) beginBootstrapAdmin(ctx context.Context) (pgx.Tx, error) {
	beginner, ok := r.db.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return nil, bootstrapRepositoryError("begin", errors.New("transactions unavailable"))
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, bootstrapRepositoryError("begin", err)
	}
	return tx, nil
}

func rollbackBootstrapAdmin(tx pgx.Tx, returned *error) {
	if err := tx.Rollback(context.Background()); *returned == nil && err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		*returned = bootstrapRepositoryError("rollback", err)
	}
}

func lockBootstrapAdmin(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1);`, bootstrapAdminAdvisoryLock); err != nil {
		return bootstrapRepositoryError("lock", err)
	}
	return nil
}

func insertBootstrapInvitation(ctx context.Context, tx pgx.Tx, result *BootstrapAdminResult, params BootstrapAdminParams) error {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp();`).Scan(&now); err != nil {
		return bootstrapRepositoryError("read invitation time", err)
	}
	return insertBootstrapInvitationAt(ctx, tx, result, params, now)
}

func insertBootstrapInvitationAt(ctx context.Context, tx pgx.Tx, result *BootstrapAdminResult, params BootstrapAdminParams, now time.Time) error {
	result.InvitationExpiresAt = now.Add(params.InvitationLifetime)
	err := tx.QueryRow(ctx, `INSERT INTO user_password_tokens
(user_id,purpose,token_hash,email_at_issue,created_at,expires_at,initiated_by_user_id)
VALUES($1,'INVITATION',$2,$3,$4,$5,NULL) RETURNING id;`, result.ID, params.InvitationTokenHash, result.Email, now, result.InvitationExpiresAt).Scan(&result.InvitationTokenID)
	if err != nil {
		return bootstrapRepositoryError("insert invitation", err)
	}
	return nil
}

func mapBootstrapConstraint(operation string, err error) error {
	if isUserConstraint(err, "23505", "uq_users_email_lower") {
		return ErrEmailAlreadyExists
	}
	return bootstrapRepositoryError(operation, err)
}

func bootstrapRepositoryError(operation string, err error) error {
	return fmt.Errorf("users: bootstrap %s: %w", operation, technicalError{cause: err})
}
