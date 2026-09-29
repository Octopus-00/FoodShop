package passwordtokens_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/passwordtokens"
	"foodshop/api/internal/testdb"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// La base isolée vérifie consommation unique, expiration et contraintes réelles des tokens. Le
// dernier scénario garantit aussi qu'une cible DB externe ne peut pas être utilisée par la fixture.
func TestPasswordTokenLifecyclePostgreSQL(t *testing.T) {
	ctx := context.Background()
	pool := passwordTokenTestDatabase(t)
	var err error

	var adminID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE role='ADMIN' AND active=TRUE ORDER BY id LIMIT 1;`).Scan(&adminID); err != nil {
		t.Fatal("read fixture admin")
	}
	marker := fmt.Sprintf("password-token-%d", time.Now().UnixNano())
	var invitedID int64
	if err = pool.QueryRow(ctx, `INSERT INTO users
    (email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,NULL,'Invitation','Fixture','INDIVIDUAL','USER',TRUE) RETURNING id;`, marker+"-invite@example.invalid").Scan(&invitedID); err != nil {
		t.Fatal("create invited user")
	}
	if _, err = pool.Exec(ctx, `INSERT INTO sessions
    (token_hash,user_id,csrf_token_hash,created_at,last_seen_at,expires_at)
VALUES ($1,$2,$3,NOW(),NOW(),NOW()+INTERVAL '1 hour');`, digest(marker+"-session"), invitedID, digest(marker+"-csrf")); err != nil {
		t.Fatal("create invited session")
	}

	service := passwordtokens.NewService(passwordtokens.NewPostgreSQLStore(pool), auth.HashPassword)
	issued, err := service.IssueInvitation(ctx, passwordtokens.Actor{UserID: adminID, Role: "ADMIN"}, invitedID)
	if err != nil || issued.RawToken == "" || len(issued.Token.TokenHash) != 32 || issued.Token.ExpiresAt.Sub(issued.Token.CreatedAt) != 48*time.Hour {
		t.Fatal("issue invitation")
	}
	results := make([]error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	for index := range results {
		go func() {
			defer wait.Done()
			results[index] = service.SetInvitedPassword(ctx, issued.RawToken, "exact password ")
		}()
	}
	wait.Wait()
	successes, rejected := 0, 0
	for _, consumeErr := range results {
		if consumeErr == nil {
			successes++
		} else if errors.Is(consumeErr, passwordtokens.ErrInvalidToken) {
			rejected++
		}
	}
	if successes != 1 || rejected != 1 {
		t.Fatal("concurrent consumption was not single-winner")
	}
	var storedHash string
	var passwordSetAt time.Time
	var activeSessions int
	if err = pool.QueryRow(ctx, `SELECT password_hash,password_set_at FROM users WHERE id=$1;`, invitedID).Scan(&storedHash, &passwordSetAt); err != nil {
		t.Fatal("read invited password state")
	}
	matches, err := auth.VerifyPassword("exact password ", storedHash)
	if err != nil || !matches || passwordSetAt.IsZero() {
		t.Fatal("invited password not persisted exactly")
	}
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id=$1 AND revoked_at IS NULL;`, invitedID).Scan(&activeSessions); err != nil || activeSessions != 0 {
		t.Fatal("sessions were not revoked")
	}

	resetIssued, err := service.IssueReset(ctx, nil, invitedID)
	if err != nil || resetIssued.Token.ExpiresAt.Sub(resetIssued.Token.CreatedAt) != 30*time.Minute {
		t.Fatal("issue reset")
	}
	if err = service.ResetPassword(ctx, resetIssued.RawToken, "new password"); err != nil {
		t.Fatal("consume reset")
	}
	if err = service.ResetPassword(ctx, resetIssued.RawToken, "other password"); !errors.Is(err, passwordtokens.ErrInvalidToken) {
		t.Fatal("reset replay accepted")
	}

	issuedConcurrently := make([]passwordtokens.IssuedToken, 2)
	issueErrors := make([]error, 2)
	wait.Add(2)
	for index := range issueErrors {
		go func() {
			defer wait.Done()
			issuedConcurrently[index], issueErrors[index] = service.IssueReset(ctx, nil, invitedID)
		}()
	}
	wait.Wait()
	if issueErrors[0] != nil || issueErrors[1] != nil || issuedConcurrently[0].RawToken == issuedConcurrently[1].RawToken {
		t.Fatalf("concurrent reset issuance failed: first=%s second=%s same_secret=%t", databaseErrorClass(issueErrors[0]), databaseErrorClass(issueErrors[1]), issuedConcurrently[0].RawToken == issuedConcurrently[1].RawToken)
	}
	var activeTokens int
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM user_password_tokens
WHERE user_id=$1 AND purpose='RESET' AND consumed_at IS NULL AND revoked_at IS NULL;`, invitedID).Scan(&activeTokens); err != nil || activeTokens != 1 {
		t.Fatal("concurrent issuance left more than one active reset")
	}
	terminalIssued, err := service.IssueTerminalReset(ctx, invitedID)
	if err != nil || terminalIssued.Token.ExpiresAt.Sub(terminalIssued.Token.CreatedAt) != 15*time.Minute {
		t.Fatal("issue terminal reset")
	}

	var invitedAdminID int64
	if err = pool.QueryRow(ctx, `INSERT INTO users
    (email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,NULL,'Invited','Admin','INDIVIDUAL','ADMIN',TRUE) RETURNING id;`, marker+"-admin-invite@example.invalid").Scan(&invitedAdminID); err != nil {
		t.Fatal("create invited admin")
	}
	firstAdminInvitation, err := service.IssueInvitation(ctx, passwordtokens.Actor{UserID: adminID, Role: "ADMIN"}, invitedAdminID)
	if err != nil {
		t.Fatal("issue first admin invitation")
	}
	secondAdminInvitation, err := service.IssueInvitation(ctx, passwordtokens.Actor{UserID: adminID, Role: "ADMIN"}, invitedAdminID)
	if err != nil || secondAdminInvitation.Token.Purpose != passwordtokens.PurposeInvitation ||
		secondAdminInvitation.Token.ExpiresAt.Sub(secondAdminInvitation.Token.CreatedAt) != 48*time.Hour {
		t.Fatal("resend admin invitation")
	}
	var firstAdminInvitationRevokedAt *time.Time
	var activeAdminInvitations int
	if err = pool.QueryRow(ctx, `SELECT revoked_at FROM user_password_tokens WHERE id=$1;`, firstAdminInvitation.Token.ID).Scan(&firstAdminInvitationRevokedAt); err != nil || firstAdminInvitationRevokedAt == nil {
		t.Fatal("previous admin invitation was not revoked")
	}
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM user_password_tokens
WHERE user_id=$1 AND purpose='INVITATION' AND consumed_at IS NULL AND revoked_at IS NULL;`, invitedAdminID).Scan(&activeAdminInvitations); err != nil || activeAdminInvitations != 1 {
		t.Fatal("admin invitation resend did not leave exactly one active token")
	}

	var inactiveAdminID int64
	if err = pool.QueryRow(ctx, `INSERT INTO users
    (email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,NULL,'Inactive','Admin','INDIVIDUAL','ADMIN',FALSE) RETURNING id;`, marker+"-inactive-admin@example.invalid").Scan(&inactiveAdminID); err != nil {
		t.Fatal("create inactive admin")
	}
	if _, err = service.IssueInvitation(ctx, passwordtokens.Actor{UserID: adminID, Role: "ADMIN"}, inactiveAdminID); !errors.Is(err, passwordtokens.ErrTargetInactive) {
		t.Fatal("inactive admin invitation accepted")
	}

	var employeeID int64
	if err = pool.QueryRow(ctx, `INSERT INTO users
    (email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,NULL,'Invitation','Employee','INDIVIDUAL','EMPLOYEE',TRUE) RETURNING id;`, marker+"-employee-invite@example.invalid").Scan(&employeeID); err != nil {
		t.Fatal("create invited employee")
	}
	if _, err = service.IssueInvitation(ctx, passwordtokens.Actor{UserID: adminID, Role: "ADMIN"}, employeeID); err != nil {
		t.Fatal("employee invitation regressed")
	}

	var adminResetID int64
	if err = pool.QueryRow(ctx, `SELECT id FROM users WHERE role='ADMIN' ORDER BY id LIMIT 1;`).Scan(&adminResetID); err != nil {
		t.Fatal("read admin target")
	}
	if _, err = service.IssueInvitation(ctx, passwordtokens.Actor{UserID: adminID, Role: "ADMIN"}, adminResetID); !errors.Is(err, passwordtokens.ErrPasswordAlreadySet) {
		t.Fatal("invitation accepted for password-set admin")
	}
	if _, err = service.IssueReset(ctx, &passwordtokens.Actor{UserID: adminID, Role: "ADMIN"}, adminResetID); !errors.Is(err, passwordtokens.ErrTargetForbidden) {
		t.Fatal("admin-assisted admin reset accepted")
	}
	if _, err = service.IssueTerminalReset(ctx, adminResetID); !errors.Is(err, passwordtokens.ErrTargetForbidden) {
		t.Fatal("terminal admin reset accepted")
	}

	var createdEvents, consumedEvents int
	if err = pool.QueryRow(ctx, `SELECT
    COUNT(*) FILTER (WHERE event_type IN ('PASSWORD_INVITATION_CREATED','PASSWORD_RESET_REQUESTED')),
    COUNT(*) FILTER (WHERE event_type IN ('PASSWORD_INVITATION_CONSUMED','PASSWORD_RESET_COMPLETED'))
FROM security_events WHERE target_user_id=$1;`, invitedID).Scan(&createdEvents, &consumedEvents); err != nil || createdEvents != 4 || consumedEvents != 2 {
		t.Fatal("security event history mismatch")
	}
}

func databaseErrorClass(err error) string {
	if err == nil {
		return "none"
	}
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) {
		return pgError.Code + ":" + pgError.ConstraintName
	}
	return err.Error()
}

func digest(value string) []byte {
	hash := sha256.Sum256([]byte(value))
	return hash[:]
}

func TestPasswordMigrationConstraintsPostgreSQL(t *testing.T) {
	ctx := context.Background()
	pool := passwordTokenTestDatabase(t)
	var err error

	assertRejected := func(name, statement string, arguments ...any) {
		t.Helper()
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			t.Fatal("begin constraint case")
		}
		defer tx.Rollback(ctx)
		if _, execErr := tx.Exec(ctx, statement, arguments...); execErr == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	marker := fmt.Sprintf("password-constraint-%d", time.Now().UnixNano())
	var userID int64
	if err = pool.QueryRow(ctx, `INSERT INTO users
    (email,password_hash,password_set_at,first_name,last_name,customer_type,role)
VALUES ($1,NULL,NULL,'Constraint','Fixture','INDIVIDUAL','USER') RETURNING id;`, marker+"@example.invalid").Scan(&userID); err != nil {
		t.Fatal("valid null password state rejected")
	}
	assertRejected("password timestamp without hash", `UPDATE users SET password_set_at=NOW() WHERE id=$1;`, userID)
	assertRejected("short token hash", `INSERT INTO user_password_tokens
    (user_id,purpose,token_hash,email_at_issue,expires_at) VALUES ($1,'INVITATION',$2,$3,NOW()+INTERVAL '1 hour');`, userID, []byte{1}, marker+"@example.invalid")
	assertRejected("invalid expiration", `INSERT INTO user_password_tokens
    (user_id,purpose,token_hash,email_at_issue,expires_at) VALUES ($1,'INVITATION',$2,$3,NOW());`, userID, make([]byte, 32), marker+"@example.invalid")
	assertRejected("consumed and revoked", `INSERT INTO user_password_tokens
    (user_id,purpose,token_hash,email_at_issue,expires_at,consumed_at,revoked_at)
VALUES ($1,'INVITATION',$2,$3,NOW()+INTERVAL '1 hour',NOW(),NOW());`, userID, make([]byte, 32), marker+"@example.invalid")

	firstHash := digest(marker + "-first-token")
	if _, err = pool.Exec(ctx, `INSERT INTO user_password_tokens
    (user_id,purpose,token_hash,email_at_issue,expires_at)
VALUES ($1,'INVITATION',$2,$3,NOW()+INTERVAL '1 hour');`, userID, firstHash, marker+"@example.invalid"); err != nil {
		t.Fatal("valid active token rejected")
	}
	secondHash := digest(marker + "-second-token")
	assertRejected("duplicate active purpose", `INSERT INTO user_password_tokens
    (user_id,purpose,token_hash,email_at_issue,expires_at)
VALUES ($1,'INVITATION',$2,$3,NOW()+INTERVAL '1 hour');`, userID, secondHash, marker+"@example.invalid")
	assertRejected("duplicate token hash", `INSERT INTO user_password_tokens
    (user_id,purpose,token_hash,email_at_issue,expires_at,revoked_at)
VALUES ($1,'RESET',$2,$3,NOW()+INTERVAL '1 hour',NOW());`, userID, firstHash, marker+"@example.invalid")

	var eventID int64
	if err = pool.QueryRow(ctx, `INSERT INTO security_events(event_type,target_user_id)
VALUES ('USER_CREATED',$1) RETURNING id;`, userID).Scan(&eventID); err != nil {
		t.Fatal("valid security event rejected")
	}
	assertRejected("security event update", `UPDATE security_events SET created_at=NOW() WHERE id=$1;`, eventID)
	assertRejected("security event delete", `DELETE FROM security_events WHERE id=$1;`, eventID)
}

func passwordTokenTestDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testdb.Create(t, "passwordtokens", passwordTokenMigrationsThrough065(t)).Pool
	var terminal string
	if err := pool.QueryRow(context.Background(), `SELECT max(version) FROM schema_migrations`).Scan(&terminal); err != nil || terminal != "065_add_password_invitation_and_reset" {
		t.Fatalf("password token schema=%q err=%v", terminal, err)
	}
	var adminID int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO users
		(email,password_hash,first_name,last_name,customer_type,role,active)
		VALUES ('password-token-admin@example.invalid','hash','Password','Admin','INDIVIDUAL','ADMIN',TRUE)
		RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal("create isolated fixture admin")
	}
	return pool
}

func passwordTokenMigrationsThrough065(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	entries, err := os.ReadDir("../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		version, err := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0])
		if err != nil || version > 65 {
			continue
		}
		contents, err := os.ReadFile(filepath.Join("../../migrations", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, entry.Name()), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func TestPasswordTokenDatabaseRejectsExternalTarget(t *testing.T) {
	t.Setenv("FOODSHOP_PASSWORD_TOKEN_TEST_DSN", "postgres://ignored@localhost/foodshop")
	pool := passwordTokenTestDatabase(t)
	var actual string
	if err := pool.QueryRow(context.Background(), `SELECT current_database()`).Scan(&actual); err != nil {
		t.Fatal(err)
	}
	if actual == "foodshop" {
		t.Fatal("external DSN selected the active database")
	}
}
