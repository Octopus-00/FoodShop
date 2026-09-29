package users_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/mailer"
	"foodshop/api/internal/passwordtokens"
	"foodshop/api/internal/testdb"
	"foodshop/api/internal/users"
)

type bootstrapIntegrationMailer struct{ err error }

func (m bootstrapIntegrationMailer) SendPasswordInvitation(context.Context, mailer.PasswordLinkMail) error {
	return m.err
}
func (m bootstrapIntegrationMailer) SendPasswordReset(context.Context, mailer.PasswordLinkMail) error {
	return errors.New("unexpected reset")
}

func bootstrapIntegrationService(repository *users.Repository, sender bootstrapIntegrationMailer) *users.BootstrapAdminService {
	return users.NewBootstrapAdminService(repository, passwordtokens.GenerateSecret, passwordtokens.InvitationLifetime, sender, "https://foodshop.example")
}

func TestBootstrapAdminPostgreSQLLifecycle(t *testing.T) {
	database := testdb.Create(t, "bootlife", "../../migrations")
	ctx := context.Background()
	repository := users.NewRepository(database.Pool)
	service := bootstrapIntegrationService(repository, bootstrapIntegrationMailer{})

	if _, err := database.Pool.Exec(ctx, `INSERT INTO users(email,password_hash,first_name,last_name,customer_type,role,active)
VALUES('occupied@example.invalid','hash','Existing','User','INDIVIDUAL','USER',TRUE);`); err != nil {
		t.Fatal("insert occupied email")
	}
	if _, err := service.Create(ctx, users.BootstrapAdminCreateInput{Email: "occupied@example.invalid", FirstName: "First", LastName: "Admin"}); !errors.Is(err, users.ErrEmailAlreadyExists) {
		t.Fatalf("duplicate email error=%v", err)
	}

	created, err := service.Create(ctx, users.BootstrapAdminCreateInput{Email: "Wrong@Example.INVALID", FirstName: " First ", LastName: " Admin "})
	if err != nil {
		t.Fatal("create first administrator", err)
	}
	var role, customerType, email string
	var active bool
	var passwordHash *string
	var passwordSetAt *time.Time
	if err := database.Pool.QueryRow(ctx, `SELECT role::text,customer_type::text,active,password_hash,password_set_at,email FROM users WHERE id=$1`, created.ID).
		Scan(&role, &customerType, &active, &passwordHash, &passwordSetAt, &email); err != nil {
		t.Fatal("read created administrator")
	}
	if role != users.RoleAdmin || customerType != users.CustomerIndividual || !active || passwordHash != nil || passwordSetAt != nil || email != "wrong@example.invalid" {
		t.Fatalf("unexpected administrator state role=%s type=%s active=%t hash=%v set=%v email=%s", role, customerType, active, passwordHash, passwordSetAt, email)
	}
	var hashLength int
	var purpose, tokenEmail string
	var actor *int64
	var createdAt, expiresAt time.Time
	if err := database.Pool.QueryRow(ctx, `SELECT purpose::text,octet_length(token_hash),email_at_issue,initiated_by_user_id,created_at,expires_at
FROM user_password_tokens WHERE id=$1`, created.InvitationTokenID).Scan(&purpose, &hashLength, &tokenEmail, &actor, &createdAt, &expiresAt); err != nil {
		t.Fatal("read invitation")
	}
	if purpose != "INVITATION" || hashLength != 32 || tokenEmail != email || actor != nil || expiresAt.Sub(createdAt) != passwordtokens.InvitationLifetime {
		t.Fatalf("unexpected invitation purpose=%s hash=%d email=%s actor=%v lifetime=%s", purpose, hashLength, tokenEmail, actor, expiresAt.Sub(createdAt))
	}
	var nullActorEvents int
	if err := database.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM security_events
WHERE target_user_id=$1 AND event_type IN ('USER_CREATED','PASSWORD_INVITATION_CREATED') AND actor_user_id IS NULL`, created.ID).Scan(&nullActorEvents); err != nil || nullActorEvents != 2 {
		t.Fatalf("security events=%d err=%v", nullActorEvents, err)
	}
	if _, err := service.Create(ctx, users.BootstrapAdminCreateInput{Email: "second@example.invalid", FirstName: "Second", LastName: "Admin"}); !errors.Is(err, users.ErrBootstrapRefused) {
		t.Fatalf("second create error=%v", err)
	}

	if _, err := database.Pool.Exec(ctx, `UPDATE user_password_tokens SET expires_at=created_at+INTERVAL '1 second' WHERE id=$1`, created.InvitationTokenID); err != nil {
		t.Fatal("expire invitation")
	}
	reissued, err := service.Recover(ctx, users.BootstrapAdminRecoverInput{AdminID: created.ID, ExpectedEmail: email})
	if err != nil || reissued.ID != created.ID {
		t.Fatalf("reissue=%+v err=%v", reissued, err)
	}
	corrected, err := service.Recover(ctx, users.BootstrapAdminRecoverInput{AdminID: created.ID, ExpectedEmail: email, NewEmail: "correct@example.invalid"})
	if err != nil || corrected.ID != created.ID || corrected.Email != "correct@example.invalid" || !corrected.EmailChanged {
		t.Fatalf("corrected=%+v err=%v", corrected, err)
	}
	var oldOpen, mismatchedOpen, currentOpen int
	if err := database.Pool.QueryRow(ctx, `SELECT
COUNT(*) FILTER (WHERE id<>$2 AND consumed_at IS NULL AND revoked_at IS NULL),
COUNT(*) FILTER (WHERE consumed_at IS NULL AND revoked_at IS NULL AND email_at_issue<>$3),
COUNT(*) FILTER (WHERE consumed_at IS NULL AND revoked_at IS NULL AND email_at_issue=$3)
FROM user_password_tokens WHERE user_id=$1`, created.ID, corrected.InvitationTokenID, corrected.Email).Scan(&oldOpen, &mismatchedOpen, &currentOpen); err != nil || oldOpen != 0 || mismatchedOpen != 0 || currentOpen != 1 {
		t.Fatalf("token state old=%d mismatch=%d current=%d err=%v", oldOpen, mismatchedOpen, currentOpen, err)
	}

	failing := bootstrapIntegrationService(repository, bootstrapIntegrationMailer{err: errors.New("smtp unavailable")})
	failed, err := failing.Recover(ctx, users.BootstrapAdminRecoverInput{AdminID: created.ID, ExpectedEmail: corrected.Email})
	if !errors.Is(err, users.ErrBootstrapDelivery) {
		t.Fatalf("delivery failure result=%+v err=%v", failed, err)
	}
	var revokedAt *time.Time
	if err := database.Pool.QueryRow(ctx, `SELECT revoked_at FROM user_password_tokens WHERE id=$1`, failed.InvitationTokenID).Scan(&revokedAt); err != nil || revokedAt == nil {
		t.Fatalf("failed invitation not revoked err=%v", err)
	}
	if _, err := service.Recover(ctx, users.BootstrapAdminRecoverInput{AdminID: created.ID, ExpectedEmail: corrected.Email}); err != nil {
		t.Fatal("recover after delivery failure", err)
	}

	if _, err := database.Pool.Exec(ctx, `UPDATE users SET active=FALSE WHERE id=$1`, created.ID); err != nil {
		t.Fatal("deactivate administrator")
	}
	if _, err := service.Recover(ctx, users.BootstrapAdminRecoverInput{AdminID: created.ID, ExpectedEmail: corrected.Email}); !errors.Is(err, users.ErrBootstrapRefused) {
		t.Fatalf("inactive recover error=%v", err)
	}
	if _, err := database.Pool.Exec(ctx, `UPDATE users SET active=TRUE,password_hash='set',password_set_at=NOW() WHERE id=$1`, created.ID); err != nil {
		t.Fatal("activate administrator password")
	}
	if _, err := service.Recover(ctx, users.BootstrapAdminRecoverInput{AdminID: created.ID, ExpectedEmail: corrected.Email}); !errors.Is(err, users.ErrBootstrapRefused) {
		t.Fatalf("password-set recover error=%v", err)
	}
	if _, err := database.Pool.Exec(ctx, `INSERT INTO users(email,password_hash,first_name,last_name,customer_type,role,active)
VALUES('other-admin@example.invalid','set','Other','Admin','INDIVIDUAL','ADMIN',TRUE);`); err != nil {
		t.Fatal("insert second administrator")
	}
	if _, err := service.Recover(ctx, users.BootstrapAdminRecoverInput{AdminID: created.ID, ExpectedEmail: corrected.Email}); !errors.Is(err, users.ErrBootstrapRefused) {
		t.Fatalf("multiple-admin recover error=%v", err)
	}
}

func TestBootstrapAdminConcurrentCreateCreatesOneAdmin(t *testing.T) {
	database := testdb.Create(t, "bootrace", "../../migrations")
	repository := users.NewRepository(database.Pool)
	service := bootstrapIntegrationService(repository, bootstrapIntegrationMailer{})
	inputs := []users.BootstrapAdminCreateInput{
		{Email: "first@example.invalid", FirstName: "First", LastName: "Admin"},
		{Email: "second@example.invalid", FirstName: "Second", LastName: "Admin"},
	}
	start := make(chan struct{})
	errorsFound := make([]error, 2)
	var wait sync.WaitGroup
	for index := range inputs {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			_, errorsFound[index] = service.Create(context.Background(), inputs[index])
		}(index)
	}
	close(start)
	wait.Wait()
	successes, refusals := 0, 0
	for _, err := range errorsFound {
		if err == nil {
			successes++
		} else if errors.Is(err, users.ErrBootstrapRefused) {
			refusals++
		} else {
			t.Fatalf("unexpected create error=%v", err)
		}
	}
	var admins, invitations int
	if err := database.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE role='ADMIN'`).Scan(&admins); err != nil {
		t.Fatal(err)
	}
	if err := database.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM user_password_tokens t JOIN users u ON u.id=t.user_id WHERE u.role='ADMIN'`).Scan(&invitations); err != nil {
		t.Fatal(err)
	}
	if successes != 1 || refusals != 1 || admins != 1 || invitations != 1 {
		t.Fatalf("success=%d refusals=%d admins=%d invitations=%d", successes, refusals, admins, invitations)
	}
}

func TestBootstrapAdminRecoveryRollsBackEmailWhenTokenInsertFails(t *testing.T) {
	database := testdb.Create(t, "bootroll", "../../migrations")
	repository := users.NewRepository(database.Pool)
	raw, digest, err := passwordtokens.GenerateSecret()
	if err != nil || raw == "" {
		t.Fatal("generate fixture secret")
	}
	generator := func() (string, []byte, error) { return raw, digest, nil }
	service := users.NewBootstrapAdminService(repository, generator, passwordtokens.InvitationLifetime, bootstrapIntegrationMailer{}, "https://foodshop.example")
	if _, err := database.Pool.Exec(context.Background(), `CREATE FUNCTION fail_bootstrap_security_event() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'test event failure'; END; $$;
CREATE TRIGGER fail_bootstrap_security_event BEFORE INSERT ON security_events
FOR EACH ROW EXECUTE FUNCTION fail_bootstrap_security_event();`); err != nil {
		t.Fatal("install event failure trigger", err)
	}
	if _, err := service.Create(context.Background(), users.BootstrapAdminCreateInput{Email: "old@example.invalid", FirstName: "First", LastName: "Admin"}); err == nil {
		t.Fatal("security event failure accepted")
	}
	var administrators, invitations int
	if err := database.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE role='ADMIN'`).Scan(&administrators); err != nil {
		t.Fatal(err)
	}
	if err := database.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM user_password_tokens`).Scan(&invitations); err != nil {
		t.Fatal(err)
	}
	if administrators != 0 || invitations != 0 {
		t.Fatalf("event failure left administrators=%d invitations=%d", administrators, invitations)
	}
	if _, err := database.Pool.Exec(context.Background(), `DROP TRIGGER fail_bootstrap_security_event ON security_events;
DROP FUNCTION fail_bootstrap_security_event();`); err != nil {
		t.Fatal("remove event failure trigger", err)
	}
	created, err := service.Create(context.Background(), users.BootstrapAdminCreateInput{Email: "old@example.invalid", FirstName: "First", LastName: "Admin"})
	if err != nil {
		t.Fatal(err)
	}
	// token_hash is globally unique even after revocation, so reusing the digest
	// fails after the email UPDATE and proves the complete recovery transaction rolls back.
	if _, err := service.Recover(context.Background(), users.BootstrapAdminRecoverInput{AdminID: created.ID, ExpectedEmail: created.Email, NewEmail: "new@example.invalid"}); err == nil {
		t.Fatal("duplicate token hash accepted")
	}
	var email string
	if err := database.Pool.QueryRow(context.Background(), `SELECT email FROM users WHERE id=$1`, created.ID).Scan(&email); err != nil || email != created.Email {
		t.Fatalf("email=%s err=%v", email, err)
	}
}
