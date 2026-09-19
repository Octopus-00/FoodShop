package companies_test

import (
	"context"
	"crypto/sha256"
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

func TestCompanyEmployeePermissionLifecyclePostgreSQL(t *testing.T) {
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
	marker := fmt.Sprintf("employee-lifecycle-%d", time.Now().UnixNano())
	pattern := marker + "%@example.invalid"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM companies WHERE main_account_user_id IN (SELECT id FROM users WHERE email LIKE $1)`, pattern)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE email LIKE $1`, pattern)
	}
	cleanup()
	defer cleanup()

	mainA := insertAssociationUser(t, pool, marker+"-main-a@example.invalid", "USER", "COMPANY", true, "Main", "Alpha")
	mainB := insertAssociationUser(t, pool, marker+"-main-b@example.invalid", "USER", "COMPANY", true, "Main", "Beta")
	employee := insertAssociationUser(t, pool, marker+"-employee@example.invalid", "EMPLOYEE", "INDIVIDUAL", true, "Alice", "Employee")
	companyA := insertAssociationCompany(t, pool, mainA, "Lifecycle Alpha", true)
	companyB := insertAssociationCompany(t, pool, mainB, "Lifecycle Beta", true)
	if _, err = pool.Exec(ctx, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES($1,$3,TRUE),($2,$3,TRUE)`, companyA, companyB, employee); err != nil {
		t.Fatal("insert permissions")
	}
	insertLifecycleSession(t, pool, marker+"-employee", employee)
	insertLifecycleSession(t, pool, marker+"-main", mainA)

	userBefore := associationRowJSON(t, pool, "users", employee)
	companyBefore := associationRowJSON(t, pool, "companies", companyA)
	mainBefore := associationRowJSON(t, pool, "users", mainA)
	sessionsBefore := lifecycleRowsJSON(t, pool, `SELECT row_to_json(s)::text FROM sessions s WHERE user_id=ANY($1) ORDER BY user_id`, []int64{employee, mainA})
	otherPermissionBefore := lifecyclePermissionJSON(t, pool, companyB, employee)

	repository := companies.NewRepository(pool)
	service := companies.NewEmployeeAssociationService(repository)
	actor := companies.AdminActor{UserID: 1, Role: "ADMIN"}
	active, version := lifecyclePermission(t, pool, companyA, employee)
	if !active {
		t.Fatal("permission fixture inactive")
	}
	if err = service.Deactivate(ctx, actor, companyA, employee, version); err != nil {
		t.Fatal("deactivate permission")
	}
	inactive, inactiveVersion := lifecyclePermission(t, pool, companyA, employee)
	if inactive || !inactiveVersion.After(version) {
		t.Fatal("deactivation state or timestamp")
	}
	if err = service.Deactivate(ctx, actor, companyA, employee, version); !errors.Is(err, companies.ErrEmployeePermissionStale) {
		t.Fatalf("stale precedence=%v", err)
	}
	if err = service.Deactivate(ctx, actor, companyA, employee, inactiveVersion); !errors.Is(err, companies.ErrEmployeePermissionInactive) {
		t.Fatalf("already inactive=%v", err)
	}
	_, unchangedInactiveVersion := lifecyclePermission(t, pool, companyA, employee)
	if !unchangedInactiveVersion.Equal(inactiveVersion) {
		t.Fatal("already inactive changed timestamp")
	}
	if err = service.Activate(ctx, actor, companyA, employee, inactiveVersion); err != nil {
		t.Fatal("activate permission")
	}
	active, activeVersion := lifecyclePermission(t, pool, companyA, employee)
	if !active || !activeVersion.After(inactiveVersion) {
		t.Fatal("activation state or timestamp")
	}
	if err = service.Activate(ctx, actor, companyA, employee, activeVersion); !errors.Is(err, companies.ErrEmployeePermissionActive) {
		t.Fatalf("already active=%v", err)
	}
	_, unchangedActiveVersion := lifecyclePermission(t, pool, companyA, employee)
	if !unchangedActiveVersion.Equal(activeVersion) {
		t.Fatal("already active changed timestamp")
	}
	if err = service.Activate(ctx, actor, companyA, employee+999999, activeVersion); !errors.Is(err, companies.ErrEmployeeAssociationNotFound) {
		t.Fatalf("missing association=%v", err)
	}
	if err = service.Activate(ctx, actor, companyA+999999, employee, activeVersion); !errors.Is(err, companies.ErrEmployeeAssociationNotFound) {
		t.Fatalf("missing company association=%v", err)
	}

	results := make([]error, 2)
	var wait sync.WaitGroup
	for index := range results {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			results[index] = service.Deactivate(context.Background(), actor, companyA, employee, activeVersion)
		}(index)
	}
	wait.Wait()
	successes, stale := 0, 0
	for _, transitionErr := range results {
		if transitionErr == nil {
			successes++
		} else if errors.Is(transitionErr, companies.ErrEmployeePermissionStale) {
			stale++
		}
	}
	active, concurrentVersion := lifecyclePermission(t, pool, companyA, employee)
	if successes != 1 || stale != 1 || active || !concurrentVersion.After(activeVersion) {
		t.Fatalf("concurrency successes=%d stale=%d active=%t errors=%v", successes, stale, active, results)
	}

	if associationRowJSON(t, pool, "users", employee) != userBefore || associationRowJSON(t, pool, "companies", companyA) != companyBefore ||
		associationRowJSON(t, pool, "users", mainA) != mainBefore ||
		lifecycleRowsJSON(t, pool, `SELECT row_to_json(s)::text FROM sessions s WHERE user_id=ANY($1) ORDER BY user_id`, []int64{employee, mainA}) != sessionsBefore ||
		lifecyclePermissionJSON(t, pool, companyB, employee) != otherPermissionBefore {
		t.Fatal("permission transition altered user, company, sessions, or another company association")
	}

	if _, err = pool.Exec(ctx, `UPDATE users SET active=FALSE WHERE id=ANY($1)`, []int64{employee, mainA}); err != nil {
		t.Fatal("deactivate user fixtures")
	}
	if _, err = pool.Exec(ctx, `UPDATE companies SET active=FALSE WHERE id=$1`, companyA); err != nil {
		t.Fatal("deactivate company fixture")
	}
	if err = service.Activate(ctx, actor, companyA, employee, concurrentVersion); err != nil {
		t.Fatalf("reactivate permission with inactive surrounding states: %v", err)
	}
	var employeeActive, mainActive, companyActive bool
	if err = pool.QueryRow(ctx, `SELECT e.active,m.active,c.active
FROM users e CROSS JOIN users m CROSS JOIN companies c
WHERE e.id=$1 AND m.id=$2 AND c.id=$3`, employee, mainA, companyA).Scan(&employeeActive, &mainActive, &companyActive); err != nil || employeeActive || mainActive || companyActive {
		t.Fatal("permission activation changed surrounding inactive states")
	}
}

func insertLifecycleSession(t *testing.T, pool *pgxpool.Pool, marker string, userID int64) {
	t.Helper()
	token := sha256.Sum256([]byte(marker + "-token"))
	csrf := sha256.Sum256([]byte(marker + "-csrf"))
	if _, err := pool.Exec(context.Background(), `INSERT INTO sessions(token_hash,user_id,csrf_token_hash,expires_at) VALUES($1,$2,$3,NOW()+INTERVAL '1 hour')`, token[:], userID, csrf[:]); err != nil {
		t.Fatal("insert lifecycle session")
	}
}

func lifecyclePermission(t *testing.T, pool *pgxpool.Pool, companyID, employeeID int64) (bool, time.Time) {
	t.Helper()
	var active bool
	var updatedAt time.Time
	if err := pool.QueryRow(context.Background(), `SELECT active,updated_at FROM company_employee_permissions WHERE company_id=$1 AND employee_user_id=$2`, companyID, employeeID).Scan(&active, &updatedAt); err != nil {
		t.Fatal("read lifecycle permission")
	}
	return active, updatedAt
}

func lifecyclePermissionJSON(t *testing.T, pool *pgxpool.Pool, companyID, employeeID int64) string {
	t.Helper()
	var row string
	if err := pool.QueryRow(context.Background(), `SELECT row_to_json(p)::text FROM company_employee_permissions p WHERE company_id=$1 AND employee_user_id=$2`, companyID, employeeID).Scan(&row); err != nil {
		t.Fatal("snapshot lifecycle permission")
	}
	return row
}

func lifecycleRowsJSON(t *testing.T, pool *pgxpool.Pool, query string, arguments ...any) string {
	t.Helper()
	rows, err := pool.Query(context.Background(), query, arguments...)
	if err != nil {
		t.Fatal("query lifecycle rows")
	}
	defer rows.Close()
	result := ""
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal("scan lifecycle row")
		}
		result += row
	}
	if rows.Err() != nil {
		t.Fatal("lifecycle rows error")
	}
	return result
}
