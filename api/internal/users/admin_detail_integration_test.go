package users_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"foodshop/api/internal/users"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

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
	var user users.AdminCreatedUser
	err := db.QueryRow(context.Background(), `INSERT INTO users(role,customer_type,email,password_hash,first_name,last_name,active,address,postal_code,locality,country)
		VALUES($1::user_role,$2::customer_type,$3,'fictitious-hash','Fixture','User',$4,
		CASE WHEN $2::text='INDIVIDUAL' AND $1::text='USER' THEN 'Rue Exemple 1' END,
		CASE WHEN $2::text='INDIVIDUAL' AND $1::text='USER' THEN '1000' END,
		CASE WHEN $2::text='INDIVIDUAL' AND $1::text='USER' THEN 'Lausanne' END,
		CASE WHEN $2::text='INDIVIDUAL' AND $1::text='USER' THEN 'Suisse' END)
		RETURNING id,customer_number,email,first_name,last_name,phone,customer_type::text,role::text,address,postal_code,locality,country,active,created_at,updated_at`,
		role, customerType, email, active).Scan(
		&user.ID, &user.CustomerNumber, &user.Email, &user.FirstName, &user.LastName, &user.Phone,
		&user.CustomerType, &user.Role, &user.Address, &user.PostalCode, &user.Locality, &user.Country,
		&user.Active, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		t.Fatalf("insert user fixture: %v", err)
	}
	return user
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
