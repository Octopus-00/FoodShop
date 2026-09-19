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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestAdminUserActivationPostgreSQL(t *testing.T) {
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
	marker := fmt.Sprintf("admin-active-%d", time.Now().UnixNano())
	pattern := marker + "%@example.invalid"
	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM companies WHERE email LIKE $1`, pattern)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email LIKE $1`, pattern)
	}
	defer cleanup()

	repository := users.NewPostgreSQLAdminActivationRepository(pool)
	service := users.NewAdminActivationService(repository)
	actorUser := insertAdminDetailUser(t, pool, marker+"-actor@example.invalid", users.RoleAdmin, users.CustomerIndividual, true)
	actor := users.AdminCreateActor{UserID: actorUser.ID, Role: users.RoleAdmin}
	target := insertAdminDetailUser(t, pool, marker+"-target@example.invalid", users.RoleUser, users.CustomerIndividual, true)
	tokenHash, csrfHash := make([]byte, 32), make([]byte, 32)
	tokenHash[0], csrfHash[0] = 1, 2
	if _, err := pool.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,csrf_token_hash,created_at,last_seen_at,expires_at)
		VALUES($1,$2,$3,NOW(),NOW(),NOW()+INTERVAL '1 hour')`, tokenHash, target.ID, csrfHash); err != nil {
		t.Fatal("insert session fixture")
	}
	if err := service.Deactivate(ctx, actor, target.ID, target.UpdatedAt); err != nil {
		t.Fatal("deactivate target")
	}
	var active bool
	var changedAt time.Time
	var revokedAt *time.Time
	if err := pool.QueryRow(ctx, `SELECT u.active,u.updated_at,s.revoked_at FROM users u JOIN sessions s ON s.user_id=u.id WHERE u.id=$1`, target.ID).Scan(&active, &changedAt, &revokedAt); err != nil || active || revokedAt == nil || !revokedAt.Equal(changedAt) || !changedAt.After(target.UpdatedAt) {
		t.Fatal("atomic user/session deactivation")
	}
	if err := service.Deactivate(ctx, actor, target.ID, changedAt); !errors.Is(err, users.ErrAdminUserAlreadyInactive) {
		t.Fatal("repeated deactivation")
	}
	if err := service.Activate(ctx, actor, target.ID, target.UpdatedAt); !errors.Is(err, users.ErrAdminUserStale) {
		t.Fatal("stale activation")
	}
	if err := service.Activate(ctx, actor, target.ID, changedAt); err != nil {
		t.Fatal("reactivate target")
	}
	var reactivatedAt time.Time
	var persistedRevocation *time.Time
	if err := pool.QueryRow(ctx, `SELECT u.active,u.updated_at,s.revoked_at FROM users u JOIN sessions s ON s.user_id=u.id WHERE u.id=$1`, target.ID).Scan(&active, &reactivatedAt, &persistedRevocation); err != nil || !active || persistedRevocation == nil || !persistedRevocation.Equal(*revokedAt) || !reactivatedAt.After(changedAt) {
		t.Fatal("reactivation changed revoked session")
	}
	if err := service.Activate(ctx, actor, target.ID, reactivatedAt); !errors.Is(err, users.ErrAdminUserAlreadyActive) {
		t.Fatal("repeated activation")
	}

	companyUser := insertAdminDetailUser(t, pool, marker+"-company@example.invalid", users.RoleUser, users.CustomerCompany, true)
	var companyID int64
	if err := pool.QueryRow(ctx, `INSERT INTO companies(company_name,address,postal_code,locality,country,email,main_account_user_id)
		VALUES('Activation Company','Rue 1','1000','Lausanne','Suisse',$1,$2) RETURNING id`, marker+"-company-row@example.invalid", companyUser.ID).Scan(&companyID); err != nil {
		t.Fatal("insert company fixture")
	}
	if err := service.Deactivate(ctx, actor, companyUser.ID, companyUser.UpdatedAt); err != nil {
		t.Fatal("deactivate company account")
	}
	var linkedID int64
	if err := pool.QueryRow(ctx, `SELECT main_account_user_id FROM companies WHERE id=$1`, companyID).Scan(&linkedID); err != nil || linkedID != companyUser.ID {
		t.Fatal("company link changed")
	}

	employee := insertAdminDetailUser(t, pool, marker+"-employee@example.invalid", users.RoleEmployee, users.CustomerIndividual, true)
	if _, err := pool.Exec(ctx, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES($1,$2,FALSE)`, companyID, employee.ID); err != nil {
		t.Fatal("insert employee permission")
	}
	if err := service.Deactivate(ctx, actor, employee.ID, employee.UpdatedAt); err != nil {
		t.Fatal("deactivate employee")
	}
	var permissionActive bool
	if err := pool.QueryRow(ctx, `SELECT active FROM company_employee_permissions WHERE company_id=$1 AND employee_user_id=$2`, companyID, employee.ID).Scan(&permissionActive); err != nil || permissionActive {
		t.Fatal("employee permission changed")
	}

	concurrent := insertAdminDetailUser(t, pool, marker+"-concurrent@example.invalid", users.RoleUser, users.CustomerIndividual, true)
	results := make([]error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	for index := range results {
		go func(index int) {
			defer wait.Done()
			results[index] = service.Deactivate(ctx, actor, concurrent.ID, concurrent.UpdatedAt)
		}(index)
	}
	wait.Wait()
	successes, stale := 0, 0
	for _, result := range results {
		if result == nil {
			successes++
		} else if errors.Is(result, users.ErrAdminUserStale) {
			stale++
		}
	}
	if successes != 1 || stale != 1 {
		t.Fatalf("concurrent transition successes=%d stale=%d", successes, stale)
	}

	cleanup()
	var remaining int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE email LIKE $1`, pattern).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("activation fixtures remain")
	}
}

func TestLastActiveAdminConcurrencyPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load test environment")
	}
	ctx := context.Background()
	temporaryDB := testdb.Create(t, "users", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	root, err := database.ConnectPool(ctx, testConfig)
	if err != nil {
		t.Fatal("connect test database")
	}
	defer root.Close()

	// Un schéma isolé permet de prouver la règle du dernier Admin sans lire ni
	// modifier les comptes de développement présents dans le schéma public.
	schema := fmt.Sprintf("admin_activation_%d", time.Now().UnixNano())
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err = root.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		t.Fatal("create isolated activation schema")
	}
	defer func() { _, _ = root.Exec(ctx, "DROP SCHEMA "+quotedSchema+" CASCADE") }()
	if _, err = root.Exec(ctx, "CREATE TABLE "+quotedSchema+`.users (
		id BIGINT PRIMARY KEY, role TEXT NOT NULL, active BOOLEAN NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL
	); CREATE TABLE `+quotedSchema+`.sessions (
		user_id BIGINT NOT NULL REFERENCES `+quotedSchema+`.users(id), revoked_at TIMESTAMPTZ
	)`); err != nil {
		t.Fatal("create isolated activation tables")
	}

	poolConfig := root.Config().Copy()
	poolConfig.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET search_path TO "+quotedSchema)
		return err
	}
	isolated, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("connect isolated activation pool")
	}
	defer isolated.Close()

	version := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	if _, err = isolated.Exec(ctx, `INSERT INTO users(id,role,active,updated_at) VALUES
		(1,'ADMIN',TRUE,$1),(2,'ADMIN',TRUE,$1)`, version); err != nil {
		t.Fatal("insert isolated admins")
	}
	service := users.NewAdminActivationService(users.NewPostgreSQLAdminActivationRepository(isolated))
	results := make([]error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		results[0] = service.Deactivate(ctx, users.AdminCreateActor{UserID: 2, Role: users.RoleAdmin}, 1, version)
	}()
	go func() {
		defer wait.Done()
		results[1] = service.Deactivate(ctx, users.AdminCreateActor{UserID: 1, Role: users.RoleAdmin}, 2, version)
	}()
	wait.Wait()
	successes, protected := 0, 0
	for _, result := range results {
		if result == nil {
			successes++
		} else if errors.Is(result, users.ErrLastActiveAdmin) {
			protected++
		}
	}
	var activeAdmins int
	if err = isolated.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role='ADMIN' AND active=TRUE`).Scan(&activeAdmins); err != nil {
		t.Fatal("count isolated active admins")
	}
	if successes != 1 || protected != 1 || activeAdmins != 1 {
		t.Fatalf("successes=%d protected=%d active_admins=%d", successes, protected, activeAdmins)
	}
}
