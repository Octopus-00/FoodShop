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

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestCompanyEmployeeAssociationsPostgreSQL(t *testing.T) {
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
	ctx := context.Background()
	marker := fmt.Sprintf("company-employees-%d", time.Now().UnixNano())
	pattern := marker + "%@example.invalid"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM companies WHERE main_account_user_id IN (SELECT id FROM users WHERE email LIKE $1)`, pattern)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE email LIKE $1`, pattern)
	}
	cleanup()
	defer cleanup()

	mainA := insertAssociationUser(t, pool, marker+"-main-a@example.invalid", "USER", "COMPANY", true, "Main", "Alpha")
	mainB := insertAssociationUser(t, pool, marker+"-main-b@example.invalid", "USER", "COMPANY", true, "Main", "Beta")
	companyA := insertAssociationCompany(t, pool, mainA, "Alpha Company", true)
	companyB := insertAssociationCompany(t, pool, mainB, "Beta Company", false)
	employee := insertAssociationUser(t, pool, marker+"-employee@example.invalid", "EMPLOYEE", "INDIVIDUAL", true, "Zoé", "Zulu")
	inactiveEmployee := insertAssociationUser(t, pool, marker+"-inactive@example.invalid", "EMPLOYEE", "INDIVIDUAL", false, "Alice", "Alpha")
	wrongRole := insertAssociationUser(t, pool, marker+"-user@example.invalid", "USER", "INDIVIDUAL", true, "Wrong", "Role")
	concurrentEmployee := insertAssociationUser(t, pool, marker+"-concurrent@example.invalid", "EMPLOYEE", "INDIVIDUAL", true, "Concurrent", "Employee")
	if _, err = pool.Exec(ctx, `UPDATE users SET active=FALSE WHERE id=$1`, mainB); err != nil {
		t.Fatal("deactivate main account fixture")
	}

	repository := companies.NewRepository(pool)
	service := companies.NewEmployeeAssociationService(repository)
	actor := companies.AdminActor{UserID: 1, Role: "ADMIN"}

	beforeEmployee := associationRowJSON(t, pool, "users", inactiveEmployee)
	beforeCompany := associationRowJSON(t, pool, "companies", companyB)
	created, err := service.Associate(ctx, actor, companyB, inactiveEmployee)
	if err != nil || !created.Active || created.Employee.ID != inactiveEmployee || created.Employee.Active {
		t.Fatalf("inactive states must not block administrative association: %+v err=%v", created, err)
	}
	if associationRowJSON(t, pool, "users", inactiveEmployee) != beforeEmployee || associationRowJSON(t, pool, "companies", companyB) != beforeCompany {
		t.Fatal("association mutated user or company")
	}

	if _, err = service.Associate(ctx, actor, companyA, employee); err != nil {
		t.Fatal("associate employee company A")
	}
	if _, err = service.Associate(ctx, actor, companyB, employee); err != nil {
		t.Fatal("same employee must support multiple companies")
	}
	if _, err = service.Associate(ctx, actor, companyA, employee); !errors.Is(err, companies.ErrAssociationAlreadyExists) {
		t.Fatalf("active duplicate=%v", err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES($1,$2,FALSE)`, companyA, inactiveEmployee); err != nil {
		t.Fatal("insert inactive association fixture")
	}
	if _, err = service.Associate(ctx, actor, companyA, inactiveEmployee); !errors.Is(err, companies.ErrAssociationAlreadyExists) {
		t.Fatalf("inactive duplicate=%v", err)
	}
	if _, err = service.Associate(ctx, actor, companyA, wrongRole); !errors.Is(err, companies.ErrEmployeeAssociationInvalid) {
		t.Fatalf("wrong role=%v", err)
	}
	if _, err = service.Associate(ctx, actor, companyA, 9223372036854775807); !errors.Is(err, companies.ErrEmployeeNotFound) {
		t.Fatalf("missing employee=%v", err)
	}
	if _, err = service.Associate(ctx, actor, 9223372036854775807, employee); !errors.Is(err, companies.ErrCompanyNotFound) {
		t.Fatalf("missing company=%v", err)
	}

	items, err := service.List(ctx, actor, companyA)
	if err != nil || len(items) != 2 || items[0].Employee.ID != inactiveEmployee || items[0].Active || items[1].Employee.ID != employee || !items[1].Active {
		t.Fatalf("list active/inactive=%+v err=%v", items, err)
	}
	emptyMain := insertAssociationUser(t, pool, marker+"-main-empty@example.invalid", "USER", "COMPANY", true, "Empty", "Main")
	emptyCompany := insertAssociationCompany(t, pool, emptyMain, "Empty Company", true)
	empty, err := service.List(ctx, actor, emptyCompany)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty company=%v err=%v", empty, err)
	}
	if _, err = service.List(ctx, actor, 9223372036854775807); !errors.Is(err, companies.ErrCompanyNotFound) {
		t.Fatalf("missing company list=%v", err)
	}

	results := make([]error, 2)
	var wait sync.WaitGroup
	for index := range results {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			_, results[index] = service.Associate(context.Background(), actor, companyA, concurrentEmployee)
		}(index)
	}
	wait.Wait()
	successes, conflicts := 0, 0
	for _, createErr := range results {
		if createErr == nil {
			successes++
		} else if errors.Is(createErr, companies.ErrAssociationAlreadyExists) {
			conflicts++
		}
	}
	var count int
	var active bool
	if err = pool.QueryRow(ctx, `SELECT COUNT(*),BOOL_AND(active) FROM company_employee_permissions WHERE company_id=$1 AND employee_user_id=$2`, companyA, concurrentEmployee).Scan(&count, &active); err != nil {
		t.Fatal("read concurrent association")
	}
	if successes != 1 || conflicts != 1 || count != 1 || !active {
		t.Fatalf("concurrency successes=%d conflicts=%d count=%d active=%t errors=%v", successes, conflicts, count, active, results)
	}

	cleanup()
	var remaining int
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE email LIKE $1`, pattern).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("employee association fixtures remain")
	}
}

func insertAssociationUser(t *testing.T, pool *pgxpool.Pool, email, role, customerType string, active bool, firstName, lastName string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO users(email,password_hash,first_name,last_name,role,customer_type,active) VALUES($1,'fixture-not-a-password',$2,$3,$4,$5,$6) RETURNING id`, email, firstName, lastName, role, customerType, active).Scan(&id); err != nil {
		t.Fatal("insert association user")
	}
	return id
}

func insertAssociationCompany(t *testing.T, pool *pgxpool.Pool, mainAccountID int64, name string, active bool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO companies(company_name,address,postal_code,locality,country,active,main_account_user_id) VALUES($1,'Rue','1000','Lausanne','Suisse',$2,$3) RETURNING id`, name, active, mainAccountID).Scan(&id); err != nil {
		t.Fatal("insert association company")
	}
	return id
}

func associationRowJSON(t *testing.T, pool *pgxpool.Pool, table string, id int64) string {
	t.Helper()
	if table != "users" && table != "companies" {
		t.Fatal("invalid fixture table")
	}
	var row string
	query := `SELECT row_to_json(x)::text FROM (SELECT * FROM ` + table + ` WHERE id=$1) x`
	if err := pool.QueryRow(context.Background(), query, id).Scan(&row); err != nil {
		t.Fatal("snapshot fixture row")
	}
	return row
}
