package companies_test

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
	"foodshop/api/internal/companies"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"

	"github.com/joho/godotenv"
)

func TestAtomicCompanyCreationPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load environment")
	}
	pool, err := database.ConnectPool(context.Background(), config.Load())
	if err != nil {
		t.Fatal("connect database")
	}
	defer pool.Close()
	marker := fmt.Sprintf("company-create-%d", time.Now().UnixNano())
	pattern := marker + "%@example.invalid"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM companies WHERE main_account_user_id IN (SELECT id FROM users WHERE email LIKE $1)`, pattern)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE email LIKE $1`, pattern)
	}
	defer cleanup()

	repository := companies.NewRepository(pool)
	service := companies.NewCreateService(repository, auth.HashPassword)
	actor := companies.AdminActor{UserID: 1, Role: "ADMIN"}
	number, commercialEmail := marker, strings.ToUpper(marker+"-sales@example.invalid")
	input := companies.CreateInput{
		MainAccount: companies.CreateMainAccountInput{CustomerNumber: &number, Email: strings.ToUpper(marker + "-login@example.invalid"), Password: "fictitious password", FirstName: "Alice", LastName: "Example"},
		Company:     companies.CreateCompanyInput{Name: "Fixture Company", Email: &commercialEmail, Address: "Rue 1", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse"},
	}
	created, err := service.Create(context.Background(), actor, input)
	if err != nil || !created.Active || !created.MainAccount.Active || created.MainAccount.Email != strings.ToLower(input.MainAccount.Email) || created.Email == nil || *created.Email != strings.ToLower(commercialEmail) {
		t.Fatal("valid atomic creation")
	}
	var role, customerType, hash string
	var address, postal, locality, country *string
	if err = pool.QueryRow(context.Background(), `SELECT role::text,customer_type::text,password_hash,address,postal_code,locality,country FROM users WHERE id=$1`, created.MainAccount.ID).Scan(&role, &customerType, &hash, &address, &postal, &locality, &country); err != nil {
		t.Fatal("read main account")
	}
	match, verifyErr := auth.VerifyPassword(input.MainAccount.Password, hash)
	if role != "USER" || customerType != "COMPANY" || !match || verifyErr != nil || address != nil || postal != nil || locality != nil || country != nil {
		t.Fatal("main account invariants")
	}

	rollbackEmail := marker + "-rollback@example.invalid"
	bad := companies.AtomicCreateParams{MainAccount: companies.CreateMainAccountParams{Email: rollbackEmail, PasswordHash: "fixture", FirstName: "Rollback", LastName: "Fixture"}, Company: companies.CreateCompanyParams{Name: strings.Repeat("x", 256), Address: "Rue", PostalCode: "1", Locality: "L", Country: "C"}}
	if _, err = repository.CreateCompanyWithMainAccount(context.Background(), bad); err == nil {
		t.Fatal("second insert failure expected")
	}
	var orphan int
	if err = pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email=$1`, rollbackEmail).Scan(&orphan); err != nil || orphan != 0 {
		t.Fatal("orphan user after rollback")
	}

	concurrentEmail := marker + "-concurrent@example.invalid"
	concurrent := companies.CreateInput{MainAccount: companies.CreateMainAccountInput{Email: concurrentEmail, Password: "fictitious password", FirstName: "A", LastName: "B"}, Company: companies.CreateCompanyInput{Name: "Concurrent", Address: "Rue", PostalCode: "1", Locality: "L", Country: "C"}}
	errorsByCall := make([]error, 2)
	var wait sync.WaitGroup
	for i := range errorsByCall {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errorsByCall[i] = companies.NewCreateService(repository, func(string) (string, error) { return "fixture-hash", nil }).Create(context.Background(), actor, concurrent)
		}()
	}
	wait.Wait()
	successes, conflicts := 0, 0
	for _, createErr := range errorsByCall {
		if createErr == nil {
			successes++
		} else if errors.Is(createErr, companies.ErrEmailAlreadyExists) {
			conflicts++
		}
	}
	var usersCount, companiesCount int
	_ = pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email=$1`, concurrentEmail).Scan(&usersCount)
	_ = pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM companies WHERE main_account_user_id IN (SELECT id FROM users WHERE email=$1)`, concurrentEmail).Scan(&companiesCount)
	if successes != 1 || conflicts != 1 || usersCount != 1 || companiesCount != 1 {
		t.Fatal("concurrent uniqueness")
	}

	concurrentNumber := fmt.Sprintf("CC-%d", time.Now().UnixNano())
	numberErrors := make([]error, 2)
	wait = sync.WaitGroup{}
	for i := range numberErrors {
		wait.Add(1)
		go func() {
			defer wait.Done()
			request := concurrent
			request.MainAccount.Email = fmt.Sprintf("%s-number-%d@example.invalid", marker, i)
			request.MainAccount.CustomerNumber = &concurrentNumber
			_, numberErrors[i] = companies.NewCreateService(repository, func(string) (string, error) { return "fixture-hash", nil }).Create(context.Background(), actor, request)
		}()
	}
	wait.Wait()
	successes, conflicts = 0, 0
	for _, createErr := range numberErrors {
		if createErr == nil {
			successes++
		} else if errors.Is(createErr, companies.ErrCustomerNumberAlreadyUsed) {
			conflicts++
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent customer number uniqueness: successes=%d conflicts=%d errors=%v", successes, conflicts, numberErrors)
	}

	cleanup()
	var remaining int
	_ = pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email LIKE $1`, pattern).Scan(&remaining)
	if remaining != 0 {
		t.Fatal("company fixtures remain")
	}
}
