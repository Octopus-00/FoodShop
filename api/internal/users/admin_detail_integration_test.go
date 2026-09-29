package users_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/passwordtokens"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/testdb"
	"foodshop/api/internal/users"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestAdminUserEmailChangeRevokesOpenPasswordTokensPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load test environment")
	}
	temporaryDB := testdb.Create(t, "users", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), testConfig)
	if err != nil {
		t.Fatal("connect test database")
	}
	defer pool.Close()

	ctx := context.Background()
	marker := fmt.Sprintf("admin-email-token-%d", time.Now().UnixNano())
	repository := users.NewRepository(pool)
	userService := users.NewAdminDetailService(repository)
	actor := users.AdminCreateActor{UserID: 1, Role: users.RoleAdmin}
	tokenService := passwordtokens.NewService(passwordtokens.NewPostgreSQLStore(pool), auth.HashPassword)

	// Une invitation liée à l'ancienne adresse est révoquée atomiquement. Le
	// renvoi explicite produit ensuite un token lié à la nouvelle adresse.
	invited := insertAdminDetailUserWithPassword(t, pool, marker+"-invited@example.invalid", users.RoleUser, users.CustomerIndividual, true, nil)
	issued, err := tokenService.IssueInvitation(ctx, passwordtokens.Actor{UserID: 1, Role: users.RoleAdmin}, invited.ID)
	if err != nil {
		t.Fatal("issue invitation before email update")
	}
	changedEmail := marker + "-invited-new@example.invalid"
	updated, err := userService.Update(ctx, actor, invited.ID, validAdminDetailInput(invited.UpdatedAt, changedEmail))
	if err != nil || updated.Email != changedEmail || updated.InvitationStatus != "EXPIRED" {
		t.Fatal("email update did not return expired invitation state")
	}
	assertTokenRevoked(t, pool, issued.Token.ID, true)
	if err := tokenService.SetInvitedPassword(ctx, issued.RawToken, "Valid replacement password 1!"); !errors.Is(err, passwordtokens.ErrInvalidToken) {
		t.Fatal("invitation bound to previous email remained consumable")
	}
	reissued, err := tokenService.IssueInvitation(ctx, passwordtokens.Actor{UserID: 1, Role: users.RoleAdmin}, invited.ID)
	if err != nil || reissued.Token.EmailAtIssue != changedEmail {
		t.Fatal("resend did not bind invitation to current email")
	}
	if err := tokenService.SetInvitedPassword(ctx, reissued.RawToken, "Valid replacement password 2!"); err != nil {
		t.Fatal("resent invitation was not consumable")
	}

	// La comparaison utilise les formes canoniques : changer seulement la casse
	// ou un autre champ ne révoque pas le token ouvert.
	admin := insertAdminDetailUserWithPassword(t, pool, marker+"-admin@example.invalid", users.RoleAdmin, users.CustomerIndividual, true, nil)
	adminToken := insertOpenPasswordToken(t, pool, admin.ID, "INVITATION", admin.Email, time.Now().Add(time.Hour), marker+"-admin-token")
	adminInput := validAdminDetailInput(admin.UpdatedAt, strings.ToUpper(admin.Email))
	adminInput.Address, adminInput.PostalCode, adminInput.Locality, adminInput.Country = nil, nil, nil, nil
	adminInput.FirstName = "Changed"
	if _, err := userService.Update(ctx, actor, admin.ID, adminInput); err != nil {
		t.Fatal("canonical-equivalent email update")
	}
	assertTokenRevoked(t, pool, adminToken, false)

	// Un token expiré mais encore ouvert est terminalisé lors du changement.
	expired := insertAdminDetailUserWithPassword(t, pool, marker+"-expired@example.invalid", users.RoleUser, users.CustomerIndividual, true, nil)
	expiredToken := insertOpenPasswordToken(t, pool, expired.ID, "INVITATION", expired.Email, time.Now().Add(-time.Hour), marker+"-expired-token")
	expiredUpdated, err := userService.Update(ctx, actor, expired.ID, validAdminDetailInput(expired.UpdatedAt, marker+"-expired-new@example.invalid"))
	if err != nil || expiredUpdated.InvitationStatus != "EXPIRED" {
		t.Fatal("expired invitation state changed unexpectedly")
	}
	assertTokenRevoked(t, pool, expiredToken, true)

	// Sans historique d'invitation, l'état reste NONE.
	none := insertAdminDetailUserWithPassword(t, pool, marker+"-none@example.invalid", users.RoleUser, users.CustomerIndividual, true, nil)
	noneUpdated, err := userService.Update(ctx, actor, none.ID, validAdminDetailInput(none.UpdatedAt, marker+"-none-new@example.invalid"))
	if err != nil || noneUpdated.InvitationStatus != "NONE" {
		t.Fatal("email update invented invitation history")
	}

	// RESET est révoqué, tandis que la session existante reste valide et relit
	// l'identité courante depuis users.
	passwordUser := insertAdminDetailUser(t, pool, marker+"-password@example.invalid", users.RoleUser, users.CustomerIndividual, true)
	reset, err := tokenService.IssueReset(ctx, nil, passwordUser.ID)
	if err != nil {
		t.Fatal("issue reset before email update")
	}
	sessionService := sessions.NewService(sessions.NewRepository(pool), nil, nil)
	createdSession, err := sessionService.Create(ctx, passwordUser.ID)
	if err != nil {
		t.Fatal("create session before email update")
	}
	passwordEmail := marker + "-password-new@example.invalid"
	if _, err := userService.Update(ctx, actor, passwordUser.ID, validAdminDetailInput(passwordUser.UpdatedAt, passwordEmail)); err != nil {
		t.Fatal("update password-set user email")
	}
	assertTokenRevoked(t, pool, reset.Token.ID, true)
	identity, err := sessionService.Validate(ctx, createdSession.Token)
	if err != nil || identity.UserID != passwordUser.ID || identity.Email != passwordEmail {
		t.Fatal("existing session did not retain user identity with current email")
	}

	// Un Employee inactif suit la même politique, sans création automatique.
	inactive := insertAdminDetailUserWithPassword(t, pool, marker+"-inactive@example.invalid", users.RoleEmployee, users.CustomerIndividual, false, nil)
	inactiveToken := insertOpenPasswordToken(t, pool, inactive.ID, "INVITATION", inactive.Email, time.Now().Add(time.Hour), marker+"-inactive-token")
	inactiveInput := validAdminDetailInput(inactive.UpdatedAt, marker+"-inactive-new@example.invalid")
	inactiveInput.Address, inactiveInput.PostalCode, inactiveInput.Locality, inactiveInput.Country = nil, nil, nil, nil
	if _, err := userService.Update(ctx, actor, inactive.ID, inactiveInput); err != nil {
		t.Fatal("update inactive employee email")
	}
	assertTokenRevoked(t, pool, inactiveToken, true)
	assertOpenPasswordTokenCount(t, pool, inactive.ID, 0)

	// Le Main Account Company est traité comme le User qu'il référence, sans
	// mutation de la Company ni de son adresse de contact.
	companyUser := insertAdminDetailUserWithPassword(t, pool, marker+"-company@example.invalid", users.RoleUser, users.CustomerCompany, true, nil)
	companyToken := insertOpenPasswordToken(t, pool, companyUser.ID, "INVITATION", companyUser.Email, time.Now().Add(time.Hour), marker+"-company-token")
	companyContact := marker + "-company-contact@example.invalid"
	var companyID int64
	if err := pool.QueryRow(ctx, `INSERT INTO companies(company_name,address,postal_code,locality,country,email,main_account_user_id)
VALUES('Fixture Company','Rue Entreprise 1','1000','Lausanne','Suisse',$1,$2) RETURNING id`, companyContact, companyUser.ID).Scan(&companyID); err != nil {
		t.Fatal("insert company for email-token policy")
	}
	companyInput := validAdminDetailInput(companyUser.UpdatedAt, marker+"-company-new@example.invalid")
	companyInput.Address, companyInput.PostalCode, companyInput.Locality, companyInput.Country = nil, nil, nil, nil
	if _, err := userService.Update(ctx, actor, companyUser.ID, companyInput); err != nil {
		t.Fatal("update company main account email")
	}
	assertTokenRevoked(t, pool, companyToken, true)
	var linkedUserID int64
	var persistedCompanyEmail string
	if err := pool.QueryRow(ctx, `SELECT main_account_user_id,email FROM companies WHERE id=$1`, companyID).Scan(&linkedUserID, &persistedCompanyEmail); err != nil || linkedUserID != companyUser.ID || persistedCompanyEmail != companyContact {
		t.Fatal("company changed with main account email")
	}

	// La projection refuse PENDING indépendamment de la révocation lorsque
	// email_at_issue ne correspond pas à users.email.
	mismatch := insertAdminDetailUserWithPassword(t, pool, marker+"-mismatch@example.invalid", users.RoleUser, users.CustomerIndividual, true, nil)
	insertOpenPasswordToken(t, pool, mismatch.ID, "INVITATION", marker+"-other@example.invalid", time.Now().Add(time.Hour), marker+"-mismatch-token")
	mismatchDetail, err := repository.GetAdminUserByID(ctx, mismatch.ID)
	if err != nil || mismatchDetail.InvitationStatus != "EXPIRED" {
		t.Fatal("email-mismatched invitation reported as pending")
	}

	// Une version stale et un conflit UNIQUE échouent avant toute révocation.
	stale := insertAdminDetailUserWithPassword(t, pool, marker+"-stale@example.invalid", users.RoleAdmin, users.CustomerIndividual, true, nil)
	staleToken := insertOpenPasswordToken(t, pool, stale.ID, "INVITATION", stale.Email, time.Now().Add(time.Hour), marker+"-stale-token")
	staleInput := validAdminDetailInput(stale.UpdatedAt.Add(-time.Microsecond), marker+"-stale-new@example.invalid")
	staleInput.Address, staleInput.PostalCode, staleInput.Locality, staleInput.Country = nil, nil, nil, nil
	if _, err := userService.Update(ctx, actor, stale.ID, staleInput); !errors.Is(err, users.ErrAdminUserStale) {
		t.Fatal("stale email update accepted")
	}
	assertTokenRevoked(t, pool, staleToken, false)
	assertUserEmail(t, pool, stale.ID, stale.Email)

	conflictOwner := insertAdminDetailUser(t, pool, marker+"-conflict-owner@example.invalid", users.RoleAdmin, users.CustomerIndividual, true)
	conflict := insertAdminDetailUserWithPassword(t, pool, marker+"-conflict@example.invalid", users.RoleAdmin, users.CustomerIndividual, true, nil)
	conflictToken := insertOpenPasswordToken(t, pool, conflict.ID, "INVITATION", conflict.Email, time.Now().Add(time.Hour), marker+"-conflict-token")
	conflictInput := validAdminDetailInput(conflict.UpdatedAt, conflictOwner.Email)
	conflictInput.Address, conflictInput.PostalCode, conflictInput.Locality, conflictInput.Country = nil, nil, nil, nil
	if _, err := userService.Update(ctx, actor, conflict.ID, conflictInput); !errors.Is(err, users.ErrEmailAlreadyExists) {
		t.Fatal("duplicate email update did not return controlled conflict")
	}
	assertTokenRevoked(t, pool, conflictToken, false)
	assertUserEmail(t, pool, conflict.ID, conflict.Email)

	// Une erreur SQL pendant la révocation annule aussi l'UPDATE du User. Le
	// trigger appartient uniquement à cette base temporaire de test.
	rollbackUser := insertAdminDetailUserWithPassword(t, pool, marker+"-rollback@example.invalid", users.RoleAdmin, users.CustomerIndividual, true, nil)
	rollbackToken := insertOpenPasswordToken(t, pool, rollbackUser.ID, "INVITATION", rollbackUser.Email, time.Now().Add(time.Hour), marker+"-rollback-token")
	if _, err := pool.Exec(ctx, `CREATE FUNCTION reject_test_password_token_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'injected token revocation failure'; END $$;`); err != nil {
		t.Fatal("create token revocation failure function")
	}
	triggerSQL := fmt.Sprintf(`CREATE TRIGGER reject_test_password_token_revocation
BEFORE UPDATE ON user_password_tokens FOR EACH ROW WHEN (OLD.user_id=%d)
EXECUTE FUNCTION reject_test_password_token_revocation();`, rollbackUser.ID)
	if _, err := pool.Exec(ctx, triggerSQL); err != nil {
		t.Fatal("create token revocation failure trigger")
	}
	rollbackInput := validAdminDetailInput(rollbackUser.UpdatedAt, marker+"-rollback-new@example.invalid")
	rollbackInput.Address, rollbackInput.PostalCode, rollbackInput.Locality, rollbackInput.Country = nil, nil, nil, nil
	if _, err := userService.Update(ctx, actor, rollbackUser.ID, rollbackInput); err == nil {
		t.Fatal("injected token revocation failure was ignored")
	}
	assertUserEmail(t, pool, rollbackUser.ID, rollbackUser.Email)
	assertTokenRevoked(t, pool, rollbackToken, false)
	if _, err := pool.Exec(ctx, `DROP TRIGGER reject_test_password_token_revocation ON user_password_tokens;
DROP FUNCTION reject_test_password_token_revocation();`); err != nil {
		t.Fatal("drop token revocation failure trigger")
	}

	// Issue et Update partagent le verrou User. Après sérialisation, tout token
	// encore ouvert est nécessairement lié à l'adresse finale.
	concurrent := insertAdminDetailUserWithPassword(t, pool, marker+"-concurrent@example.invalid", users.RoleUser, users.CustomerIndividual, true, nil)
	start := make(chan struct{})
	errorsByOperation := make(chan error, 2)
	go func() {
		<-start
		_, issueErr := tokenService.IssueInvitation(ctx, passwordtokens.Actor{UserID: 1, Role: users.RoleAdmin}, concurrent.ID)
		errorsByOperation <- issueErr
	}()
	go func() {
		<-start
		_, updateErr := userService.Update(ctx, actor, concurrent.ID, validAdminDetailInput(concurrent.UpdatedAt, marker+"-concurrent-new@example.invalid"))
		errorsByOperation <- updateErr
	}()
	close(start)
	for range 2 {
		if operationErr := <-errorsByOperation; operationErr != nil {
			t.Fatalf("concurrent issue/update failed: %v", operationErr)
		}
	}
	var mismatchedOpen int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM user_password_tokens t JOIN users u ON u.id=t.user_id
WHERE t.user_id=$1 AND t.consumed_at IS NULL AND t.revoked_at IS NULL AND t.email_at_issue<>u.email`, concurrent.ID).Scan(&mismatchedOpen); err != nil || mismatchedOpen != 0 {
		t.Fatal("concurrent issue/update left token bound to previous email")
	}
}

func TestAdminUserDetailUpdatePostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load test environment")
	}
	temporaryDB := testdb.Create(t, "users", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), testConfig)
	if err != nil {
		t.Fatal("connect test database")
	}
	defer pool.Close()

	ctx := context.Background()
	marker := fmt.Sprintf("admin-detail-%d", time.Now().UnixNano())
	pattern := marker + "%@example.invalid"
	cleanup := func() {
		if _, cleanupErr := pool.Exec(ctx, `DELETE FROM companies WHERE email LIKE $1`, pattern); cleanupErr != nil {
			t.Fatal("cleanup company fixtures")
		}
		if _, cleanupErr := pool.Exec(ctx, `DELETE FROM users WHERE email LIKE $1`, pattern); cleanupErr != nil {
			t.Fatal("cleanup user fixtures")
		}
	}
	defer cleanup()

	repository := users.NewRepository(pool)
	service := users.NewAdminDetailService(repository)
	actor := users.AdminCreateActor{UserID: 1, Role: users.RoleAdmin}

	individual := insertAdminDetailUser(t, pool, marker+"-individual@example.invalid", users.RoleUser, users.CustomerIndividual, true)
	input := validAdminDetailInput(individual.UpdatedAt, " "+marker+"-UPDATED@EXAMPLE.INVALID ")
	if _, updateErr := service.Update(ctx, actor, individual.ID, input); !errors.Is(updateErr, users.ErrInvalidAdminUser) {
		t.Fatal("email outer whitespace accepted")
	}
	input.Email = marker + "-UPDATED@EXAMPLE.INVALID"
	input.FirstName = "  Alice  "
	blankPhone := "   "
	customerNumber := marker + "-customer"
	input.CustomerNumber = &customerNumber
	input.Phone = &blankPhone
	updated, updateErr := service.Update(ctx, actor, individual.ID, input)
	if updateErr != nil || updated.Email != marker+"-updated@example.invalid" || updated.FirstName != "Alice" || updated.Phone != nil || !updated.UpdatedAt.After(individual.UpdatedAt) || !updated.PasswordSet || updated.InvitationStatus != "NONE" {
		t.Fatal("normalization or monotonic timestamp failed")
	}
	keepOwnValues := validAdminDetailInput(updated.UpdatedAt, updated.Email)
	keepOwnValues.CustomerNumber = &customerNumber
	if _, updateErr := service.Update(ctx, actor, individual.ID, keepOwnValues); updateErr != nil {
		t.Fatal("user could not keep own unique email and customer number")
	}
	duplicateCustomerUser := insertAdminDetailUser(t, pool, marker+"-duplicate-customer@example.invalid", users.RoleAdmin, users.CustomerIndividual, true)
	duplicateCustomerInput := validAdminDetailInput(duplicateCustomerUser.UpdatedAt, duplicateCustomerUser.Email)
	duplicateCustomerInput.CustomerNumber = &customerNumber
	duplicateCustomerInput.Address, duplicateCustomerInput.PostalCode, duplicateCustomerInput.Locality, duplicateCustomerInput.Country = nil, nil, nil, nil
	if _, updateErr := service.Update(ctx, actor, duplicateCustomerUser.ID, duplicateCustomerInput); !errors.Is(updateErr, users.ErrCustomerNumberAlreadyExists) {
		t.Fatal("duplicate customer number was not mapped")
	}

	inactive := insertAdminDetailUser(t, pool, marker+"-inactive@example.invalid", users.RoleAdmin, users.CustomerIndividual, false)
	inactiveInput := validAdminDetailInput(inactive.UpdatedAt, inactive.Email)
	inactiveInput.Address, inactiveInput.PostalCode, inactiveInput.Locality, inactiveInput.Country = nil, nil, nil, nil
	inactiveUpdated, updateErr := service.Update(ctx, actor, inactive.ID, inactiveInput)
	if updateErr != nil || inactiveUpdated.Active {
		t.Fatal("inactive target update changed active state")
	}

	companyUser := insertAdminDetailUser(t, pool, marker+"-company@example.invalid", users.RoleUser, users.CustomerCompany, true)
	var companyID int64
	if err := pool.QueryRow(ctx, `INSERT INTO companies(company_name,address,postal_code,locality,country,email,main_account_user_id)
		VALUES('Fixture Company','Rue Entreprise 1','1000','Lausanne','Suisse',$1,$2) RETURNING id`, marker+"-company-row@example.invalid", companyUser.ID).Scan(&companyID); err != nil {
		t.Fatal("insert company fixture")
	}
	companyInput := validAdminDetailInput(companyUser.UpdatedAt, companyUser.Email)
	companyInput.Address, companyInput.PostalCode, companyInput.Locality, companyInput.Country = nil, nil, nil, nil
	companyUpdated, updateErr := service.Update(ctx, actor, companyUser.ID, companyInput)
	if updateErr != nil || companyUpdated.Role != users.RoleUser || companyUpdated.CustomerType != users.CustomerCompany {
		t.Fatal("company main account update")
	}
	var linkedUserID int64
	if err := pool.QueryRow(ctx, `SELECT main_account_user_id FROM companies WHERE id=$1`, companyID).Scan(&linkedUserID); err != nil || linkedUserID != companyUser.ID {
		t.Fatal("company main account relation changed")
	}

	sessionUser := insertAdminDetailUser(t, pool, marker+"-session@example.invalid", users.RoleAdmin, users.CustomerIndividual, true)
	if _, err := pool.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,csrf_token_hash,created_at,last_seen_at,expires_at)
		VALUES($1,$2,$3,NOW(),NOW(),NOW()+INTERVAL '1 hour')`, make([]byte, 32), sessionUser.ID, append([]byte{1}, make([]byte, 31)...)); err != nil {
		t.Fatal("insert session fixture")
	}
	sessionInput := validAdminDetailInput(sessionUser.UpdatedAt, marker+"-session-renamed@example.invalid")
	sessionInput.Address, sessionInput.PostalCode, sessionInput.Locality, sessionInput.Country = nil, nil, nil, nil
	if _, err := service.Update(ctx, actor, sessionUser.ID, sessionInput); err != nil {
		t.Fatal("update user with session")
	}
	var activeSessions int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id=$1 AND revoked_at IS NULL`, sessionUser.ID).Scan(&activeSessions); err != nil || activeSessions != 1 {
		t.Fatal("user update revoked or changed session")
	}

	staleUser := insertAdminDetailUser(t, pool, marker+"-stale@example.invalid", users.RoleAdmin, users.CustomerIndividual, true)
	results := concurrentAdminDetailUpdates(service, actor, staleUser, []string{marker + "-stale-a@example.invalid", marker + "-stale-b@example.invalid"})
	assertOneSuccessOneConflict(t, results, users.ErrAdminUserStale)

	first := insertAdminDetailUser(t, pool, marker+"-email-a@example.invalid", users.RoleAdmin, users.CustomerIndividual, true)
	second := insertAdminDetailUser(t, pool, marker+"-email-b@example.invalid", users.RoleAdmin, users.CustomerIndividual, true)
	target := marker + "-shared@example.invalid"
	emailResults := make([]error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	for index, user := range []users.AdminCreatedUser{first, second} {
		go func(index int, user users.AdminCreatedUser) {
			defer wait.Done()
			input := validAdminDetailInput(user.UpdatedAt, target)
			input.Address, input.PostalCode, input.Locality, input.Country = nil, nil, nil, nil
			_, emailResults[index] = service.Update(ctx, actor, user.ID, input)
		}(index, user)
	}
	wait.Wait()
	assertOneSuccessOneConflict(t, emailResults, users.ErrEmailAlreadyExists)

	cleanup()
	var remaining int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE email LIKE $1`, pattern).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("admin detail fixtures remain")
	}
}

func insertAdminDetailUser(t *testing.T, db *pgxpool.Pool, email, role, customerType string, active bool) users.AdminCreatedUser {
	t.Helper()
	passwordHash := "fictitious-hash"
	return insertAdminDetailUserWithPassword(t, db, email, role, customerType, active, &passwordHash)
}

func insertAdminDetailUserWithPassword(t *testing.T, db *pgxpool.Pool, email, role, customerType string, active bool, passwordHash *string) users.AdminCreatedUser {
	t.Helper()
	var user users.AdminCreatedUser
	err := db.QueryRow(context.Background(), `INSERT INTO users(role,customer_type,email,password_hash,first_name,last_name,active,address,postal_code,locality,country)
		VALUES($1::user_role,$2::customer_type,$3,$4,'Fixture','User',$5,
		CASE WHEN $2::text='INDIVIDUAL' AND $1::text='USER' THEN 'Rue Exemple 1' END,
		CASE WHEN $2::text='INDIVIDUAL' AND $1::text='USER' THEN '1000' END,
		CASE WHEN $2::text='INDIVIDUAL' AND $1::text='USER' THEN 'Lausanne' END,
		CASE WHEN $2::text='INDIVIDUAL' AND $1::text='USER' THEN 'Suisse' END)
		RETURNING id,customer_number,email,first_name,last_name,phone,customer_type::text,role::text,address,postal_code,locality,country,active,created_at,updated_at`,
		role, customerType, email, passwordHash, active).Scan(
		&user.ID, &user.CustomerNumber, &user.Email, &user.FirstName, &user.LastName, &user.Phone,
		&user.CustomerType, &user.Role, &user.Address, &user.PostalCode, &user.Locality, &user.Country,
		&user.Active, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		t.Fatalf("insert user fixture: %v", err)
	}
	return user
}

func insertOpenPasswordToken(t *testing.T, db *pgxpool.Pool, userID int64, purpose, email string, expiresAt time.Time, marker string) int64 {
	t.Helper()
	hash := sha256.Sum256([]byte(marker))
	var id int64
	if err := db.QueryRow(context.Background(), `INSERT INTO user_password_tokens
(user_id,purpose,token_hash,email_at_issue,created_at,expires_at)
VALUES($1,$2,$3,$4,$5::timestamptz-INTERVAL '1 hour',$5) RETURNING id`,
		userID, purpose, hash[:], email, expiresAt).Scan(&id); err != nil {
		t.Fatalf("insert open password token: %v", err)
	}
	return id
}

func assertTokenRevoked(t *testing.T, db *pgxpool.Pool, tokenID int64, expected bool) {
	t.Helper()
	var revokedAt *time.Time
	if err := db.QueryRow(context.Background(), `SELECT revoked_at FROM user_password_tokens WHERE id=$1`, tokenID).Scan(&revokedAt); err != nil || (revokedAt != nil) != expected {
		t.Fatalf("token revoked=%t, expected=%t, err=%v", revokedAt != nil, expected, err)
	}
}

func assertOpenPasswordTokenCount(t *testing.T, db *pgxpool.Pool, userID int64, expected int) {
	t.Helper()
	var count int
	if err := db.QueryRow(context.Background(), `SELECT COUNT(*) FROM user_password_tokens
WHERE user_id=$1 AND consumed_at IS NULL AND revoked_at IS NULL`, userID).Scan(&count); err != nil || count != expected {
		t.Fatalf("open password tokens=%d, expected=%d, err=%v", count, expected, err)
	}
}

func assertUserEmail(t *testing.T, db *pgxpool.Pool, userID int64, expected string) {
	t.Helper()
	var email string
	if err := db.QueryRow(context.Background(), `SELECT email FROM users WHERE id=$1`, userID).Scan(&email); err != nil || email != expected {
		t.Fatalf("user email=%q, expected=%q, err=%v", email, expected, err)
	}
}

func validAdminDetailInput(expected time.Time, email string) users.AdminUpdateInput {
	address, postal, locality, country := "Rue Exemple 2", "1001", "Lausanne", "Suisse"
	return users.AdminUpdateInput{Email: email, FirstName: "Fixture", LastName: "Updated", Address: &address, PostalCode: &postal, Locality: &locality, Country: &country, ExpectedUpdatedAt: expected}
}

func concurrentAdminDetailUpdates(service *users.AdminDetailService, actor users.AdminCreateActor, user users.AdminCreatedUser, emails []string) []error {
	results := make([]error, len(emails))
	var wait sync.WaitGroup
	wait.Add(len(emails))
	for index, email := range emails {
		go func(index int, email string) {
			defer wait.Done()
			input := validAdminDetailInput(user.UpdatedAt, email)
			input.Address, input.PostalCode, input.Locality, input.Country = nil, nil, nil, nil
			_, results[index] = service.Update(context.Background(), actor, user.ID, input)
		}(index, email)
	}
	wait.Wait()
	return results
}

func assertOneSuccessOneConflict(t *testing.T, results []error, conflict error) {
	t.Helper()
	successes, conflicts := 0, 0
	for _, err := range results {
		if err == nil {
			successes++
		} else if errors.Is(err, conflict) {
			conflicts++
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes=%d conflicts=%d", successes, conflicts)
	}
}
