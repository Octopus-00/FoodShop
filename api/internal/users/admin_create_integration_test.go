package users_test

import (
	"context"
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
	"foodshop/api/internal/testdb"
	"foodshop/api/internal/users"

	"github.com/joho/godotenv"
)

func TestAdminUserCreationPostgreSQL(t *testing.T) {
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

	marker := fmt.Sprintf("admin-create-%d", time.Now().UnixNano())
	pattern := marker + "-%@example.invalid"
	cleanup := func() {
		if _, cleanupErr := pool.Exec(context.Background(), `DELETE FROM users WHERE email LIKE $1`, pattern); cleanupErr != nil {
			t.Fatal("cleanup admin user fixtures")
		}
	}
	defer cleanup()

	repository := users.NewRepository(pool)
	service := users.NewAdminCreateService(repository, auth.HashPassword)
	actor := users.AdminCreateActor{UserID: 1, Role: users.RoleAdmin}
	password := strings.Repeat("fictitious ", 2)
	address, postalCode, locality, country := "Rue Exemple 1", "1000", "Lausanne", "Suisse"

	var employeeID int64
	for _, role := range []string{users.RoleUser, users.RoleEmployee, users.RoleAdmin} {
		input := users.AdminCreateInput{
			Role: role, CustomerType: users.CustomerIndividual,
			Email:    strings.ToUpper(marker + "-" + strings.ToLower(role) + "@example.invalid"),
			Password: password, FirstName: "Fixture", LastName: role,
		}
		if role == users.RoleUser {
			input.Address, input.PostalCode, input.Locality, input.Country = &address, &postalCode, &locality, &country
		}
		created, createErr := service.Create(context.Background(), actor, input)
		if createErr != nil || !created.Active || created.Email != strings.ToLower(input.Email) || created.Role != role {
			t.Fatalf("create valid %s user", role)
		}
		var storedHash string
		if err := pool.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE id=$1`, created.ID).Scan(&storedHash); err != nil {
			t.Fatal("read stored password hash")
		}
		matches, verifyErr := auth.VerifyPassword(password, storedHash)
		if verifyErr != nil || !matches || !strings.HasPrefix(storedHash, "$argon2id$") {
			t.Fatal("stored password hash is not valid Argon2id")
		}
		if role == users.RoleEmployee {
			employeeID = created.ID
		}
	}

	var associations int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM company_employee_permissions WHERE employee_user_id=$1`, employeeID).Scan(&associations); err != nil || associations != 0 {
		t.Fatal("employee association created implicitly")
	}

	authService, err := auth.NewService(repository, auth.VerifyPassword)
	if err != nil {
		t.Fatal("create authentication service")
	}
	loginEmail := strings.ToUpper(marker + "-user@example.invalid")
	if _, err := authService.Authenticate(context.Background(), loginEmail, password); err != nil {
		t.Fatal("mixed-case login failed after admin creation")
	}

	duplicateInput := users.AdminCreateInput{Role: users.RoleAdmin, CustomerType: users.CustomerIndividual, Email: loginEmail, Password: password, FirstName: "Duplicate", LastName: "Email"}
	if _, err := service.Create(context.Background(), actor, duplicateInput); !errors.Is(err, users.ErrEmailAlreadyExists) {
		t.Fatal("case-insensitive duplicate email not mapped")
	}

	customerNumber := marker
	for index := 0; index < 2; index++ {
		input := users.AdminCreateInput{Role: users.RoleAdmin, CustomerType: users.CustomerIndividual, CustomerNumber: &customerNumber, Email: fmt.Sprintf("%s-customer-%d@example.invalid", marker, index), Password: password, FirstName: "Customer", LastName: "Number"}
		_, createErr := service.Create(context.Background(), actor, input)
		if index == 0 && createErr != nil {
			t.Fatal("first customer number rejected")
		}
		if index == 1 && !errors.Is(createErr, users.ErrCustomerNumberAlreadyExists) {
			t.Fatal("duplicate customer number not mapped")
		}
	}

	concurrent := users.AdminCreateInput{Role: users.RoleAdmin, CustomerType: users.CustomerIndividual, Email: marker + "-concurrent@example.invalid", Password: password, FirstName: "Concurrent", LastName: "User"}
	errorsByCall := make([]error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	for index := range errorsByCall {
		go func() {
			defer wait.Done()
			_, errorsByCall[index] = service.Create(context.Background(), actor, concurrent)
		}()
	}
	wait.Wait()
	successes, conflicts := 0, 0
	for _, createErr := range errorsByCall {
		if createErr == nil {
			successes++
		} else if errors.Is(createErr, users.ErrEmailAlreadyExists) {
			conflicts++
		}
	}
	var concurrentRows int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email=$1`, concurrent.Email).Scan(&concurrentRows); err != nil || successes != 1 || conflicts != 1 || concurrentRows != 1 {
		t.Fatal("concurrent email uniqueness failed")
	}

	cleanup()
	var remaining int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email LIKE $1`, pattern).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("admin user fixtures remain")
	}
}
