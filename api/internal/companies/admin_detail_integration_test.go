package companies_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/companies"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"

	"github.com/joho/godotenv"
)

func TestCompanyDetailUpdatePostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load environment")
	}
	temporaryDB := testdb.Create(t, "companies", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), testConfig)
	if err != nil {
		t.Fatal("connect database")
	}
	defer pool.Close()
	marker := fmt.Sprintf("company-detail-%d", time.Now().UnixNano())
	var userID, companyID int64
	var originalUserUpdated time.Time
	err = pool.QueryRow(context.Background(), `INSERT INTO users (email,password_hash,first_name,last_name,customer_type,role,active) VALUES ($1,'fixture','Alice','Example','COMPANY','USER',TRUE) RETURNING id,updated_at`, marker+"@example.invalid").Scan(&userID, &originalUserUpdated)
	if err != nil {
		t.Fatal("insert user")
	}
	defer pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
	err = pool.QueryRow(context.Background(), `INSERT INTO companies (company_name,address,postal_code,locality,country,active,main_account_user_id) VALUES ('Company','Rue','1000','Lausanne','Suisse',FALSE,$1) RETURNING id`, userID).Scan(&companyID)
	if err != nil {
		t.Fatal("insert company")
	}
	defer pool.Exec(context.Background(), `DELETE FROM companies WHERE id=$1`, companyID)

	repository := companies.NewRepository(pool)
	service := companies.NewDetailService(repository)
	actor := companies.AdminActor{UserID: 1, Role: "ADMIN"}
	current, err := service.Get(context.Background(), actor, companyID)
	if err != nil || current.MainAccount.ID != userID || current.Active {
		t.Fatal("get inactive company")
	}
	commercialEmail := "SALES@EXAMPLE.INVALID"
	updated, err := service.Update(context.Background(), actor, companyID, companies.UpdateInput{Name: " Updated ", Email: &commercialEmail, Address: " New Rue ", PostalCode: " 2000 ", Locality: " Genève ", Country: " Suisse ", ExpectedUpdatedAt: current.UpdatedAt})
	if err != nil || updated.Name != "Updated" || updated.Email == nil || *updated.Email != "sales@example.invalid" || !updated.UpdatedAt.After(current.UpdatedAt) || updated.Active || updated.MainAccount.ID != userID {
		t.Fatal("update company")
	}
	if _, err = service.Update(context.Background(), actor, companyID, companies.UpdateInput{Name: "Stale", Address: "Rue", PostalCode: "1", Locality: "L", Country: "C", ExpectedUpdatedAt: current.UpdatedAt}); !errors.Is(err, companies.ErrCompanyStale) {
		t.Fatal("stale update")
	}
	concurrentErrors := make([]error, 2)
	var wait sync.WaitGroup
	for i := range concurrentErrors {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, concurrentErrors[i] = service.Update(context.Background(), actor, companyID, companies.UpdateInput{Name: fmt.Sprintf("Concurrent %d", i), Address: "Rue", PostalCode: "1", Locality: "L", Country: "C", ExpectedUpdatedAt: updated.UpdatedAt})
		}()
	}
	wait.Wait()
	successes, stale := 0, 0
	for _, updateErr := range concurrentErrors {
		if updateErr == nil {
			successes++
		} else if errors.Is(updateErr, companies.ErrCompanyStale) {
			stale++
		}
	}
	if successes != 1 || stale != 1 {
		t.Fatalf("concurrent update: successes=%d stale=%d", successes, stale)
	}
	var accountID int64
	var userUpdated time.Time
	if err = pool.QueryRow(context.Background(), `SELECT main_account_user_id FROM companies WHERE id=$1`, companyID).Scan(&accountID); err != nil {
		t.Fatal("read company link")
	}
	if err = pool.QueryRow(context.Background(), `SELECT updated_at FROM users WHERE id=$1`, userID).Scan(&userUpdated); err != nil {
		t.Fatal("read user")
	}
	if accountID != userID || !userUpdated.Equal(originalUserUpdated) {
		t.Fatal("main account was modified")
	}

	var otherUserID, otherCompanyID int64
	if err = pool.QueryRow(context.Background(), `INSERT INTO users (email,password_hash,first_name,last_name,customer_type,role,active) VALUES ($1,'fixture','Other','Account','COMPANY','USER',TRUE) RETURNING id`, marker+"-other@example.invalid").Scan(&otherUserID); err != nil {
		t.Fatal("other user")
	}
	defer pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, otherUserID)
	if err = pool.QueryRow(context.Background(), `INSERT INTO companies (company_name,email,address,postal_code,locality,country,active,main_account_user_id) VALUES ('Other',$1,'Rue','1','L','C',TRUE,$2) RETURNING id`, updated.Email, otherUserID).Scan(&otherCompanyID); err != nil {
		t.Fatal("shared commercial email")
	}
	defer pool.Exec(context.Background(), `DELETE FROM companies WHERE id=$1`, otherCompanyID)
}
