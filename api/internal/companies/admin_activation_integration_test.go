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

	"github.com/joho/godotenv"
)

func TestCompanyActivationPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load environment")
	}
	ctx := context.Background()
	temporaryDB := testdb.Create(t, "companies", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(ctx, testConfig)
	if err != nil {
		t.Fatal("connect database")
	}
	defer pool.Close()

	marker := fmt.Sprintf("company-activation-%d", time.Now().UnixNano())
	var mainAccountID, employeeID, companyID int64
	var originalUserUpdated time.Time
	if err = pool.QueryRow(ctx, `INSERT INTO users (email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,'fixture','Main','Account','COMPANY','USER',TRUE) RETURNING id,updated_at;`, marker+"@example.invalid").
		Scan(&mainAccountID, &originalUserUpdated); err != nil {
		t.Fatal("insert main account")
	}
	if err = pool.QueryRow(ctx, `INSERT INTO users (email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,'fixture','Employee','Account','INDIVIDUAL','EMPLOYEE',TRUE) RETURNING id;`, marker+"-employee@example.invalid").Scan(&employeeID); err != nil {
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, mainAccountID)
		t.Fatal("insert employee")
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, mainAccountID)
		_, _ = pool.Exec(ctx, `DELETE FROM company_employee_permissions WHERE company_id=$1`, companyID)
		_, _ = pool.Exec(ctx, `DELETE FROM companies WHERE id=$1`, companyID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=ANY($1)`, []int64{mainAccountID, employeeID})
	}()
	if err = pool.QueryRow(ctx, `INSERT INTO companies (company_name,address,postal_code,locality,country,active,main_account_user_id)
VALUES ('Company','Rue','1000','Lausanne','Suisse',TRUE,$1) RETURNING id;`, mainAccountID).Scan(&companyID); err != nil {
		t.Fatal("insert company")
	}
	if _, err = pool.Exec(ctx, `INSERT INTO company_employee_permissions (company_id,employee_user_id,active) VALUES ($1,$2,TRUE);`, companyID, employeeID); err != nil {
		t.Fatal("insert permission")
	}
	tokenDigest := sha256.Sum256([]byte(marker + "-session"))
	csrfDigest := sha256.Sum256([]byte(marker + "-csrf"))
	tokenHash, csrfHash := tokenDigest[:], csrfDigest[:]
	if _, err = pool.Exec(ctx, `INSERT INTO sessions (token_hash,user_id,csrf_token_hash,expires_at) VALUES ($1,$2,$3,NOW()+INTERVAL '1 hour');`, tokenHash, mainAccountID, csrfHash); err != nil {
		t.Fatal("insert session")
	}
	var originalUserRow, originalPermissionRow, originalSessionRow string
	if err = pool.QueryRow(ctx, `SELECT row_to_json(u)::text FROM users u WHERE id=$1`, mainAccountID).Scan(&originalUserRow); err != nil {
		t.Fatal("snapshot main account")
	}
	if err = pool.QueryRow(ctx, `SELECT row_to_json(p)::text FROM company_employee_permissions p WHERE company_id=$1 AND employee_user_id=$2`, companyID, employeeID).Scan(&originalPermissionRow); err != nil {
		t.Fatal("snapshot employee permission")
	}
	if err = pool.QueryRow(ctx, `SELECT row_to_json(s)::text FROM sessions s WHERE token_hash=$1`, tokenHash).Scan(&originalSessionRow); err != nil {
		t.Fatal("snapshot session")
	}

	repository := companies.NewRepository(pool)
	service := companies.NewActivationService(repository)
	detail := companies.NewDetailService(repository)
	actor := companies.AdminActor{UserID: 1, Role: "ADMIN"}
	current, err := detail.Get(ctx, actor, companyID)
	if err != nil || !current.Active {
		t.Fatal("load active company")
	}
	if err = service.Deactivate(ctx, actor, companyID, current.UpdatedAt); err != nil {
		t.Fatal("deactivate company")
	}
	inactive, err := detail.Get(ctx, actor, companyID)
	if err != nil || inactive.Active || !inactive.UpdatedAt.After(current.UpdatedAt) {
		t.Fatal("inactive state or monotone timestamp")
	}
	if err = service.Deactivate(ctx, actor, companyID, current.UpdatedAt); !errors.Is(err, companies.ErrCompanyStale) {
		t.Fatalf("stale transition: %v", err)
	}
	if err = service.Deactivate(ctx, actor, companyID, inactive.UpdatedAt); !errors.Is(err, companies.ErrCompanyAlreadyInactive) {
		t.Fatalf("already inactive: %v", err)
	}
	if err = service.Activate(ctx, actor, companyID, inactive.UpdatedAt); err != nil {
		t.Fatal("activate company")
	}
	active, err := detail.Get(ctx, actor, companyID)
	if err != nil || !active.Active || !active.UpdatedAt.After(inactive.UpdatedAt) {
		t.Fatal("active state or monotone timestamp")
	}
	if err = service.Activate(ctx, actor, companyID, active.UpdatedAt); !errors.Is(err, companies.ErrCompanyAlreadyActive) {
		t.Fatalf("already active: %v", err)
	}
	if err = service.Activate(ctx, actor, companyID+999999, active.UpdatedAt); !errors.Is(err, companies.ErrCompanyNotFound) {
		t.Fatalf("not found: %v", err)
	}

	errorsByCall := make([]error, 2)
	var wait sync.WaitGroup
	for i := range errorsByCall {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			errorsByCall[index] = service.Deactivate(ctx, actor, companyID, active.UpdatedAt)
		}(i)
	}
	wait.Wait()
	successes, stale := 0, 0
	for _, transitionErr := range errorsByCall {
		if transitionErr == nil {
			successes++
		} else if errors.Is(transitionErr, companies.ErrCompanyStale) {
			stale++
		}
	}
	if successes != 1 || stale != 1 {
		t.Fatalf("concurrent transitions: successes=%d stale=%d", successes, stale)
	}

	var linkedUserID int64
	var userActive, permissionActive bool
	var userUpdated time.Time
	var sessionRevoked bool
	var finalUserRow, finalPermissionRow, finalSessionRow string
	if err = pool.QueryRow(ctx, `SELECT main_account_user_id FROM companies WHERE id=$1`, companyID).Scan(&linkedUserID); err != nil {
		t.Fatal("read company link")
	}
	if err = pool.QueryRow(ctx, `SELECT active,updated_at FROM users WHERE id=$1`, mainAccountID).Scan(&userActive, &userUpdated); err != nil {
		t.Fatal("read main account")
	}
	if err = pool.QueryRow(ctx, `SELECT active FROM company_employee_permissions WHERE company_id=$1 AND employee_user_id=$2`, companyID, employeeID).Scan(&permissionActive); err != nil {
		t.Fatal("read employee permission")
	}
	if err = pool.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM sessions WHERE token_hash=$1`, tokenHash).Scan(&sessionRevoked); err != nil {
		t.Fatal("read session")
	}
	if err = pool.QueryRow(ctx, `SELECT row_to_json(u)::text FROM users u WHERE id=$1`, mainAccountID).Scan(&finalUserRow); err != nil {
		t.Fatal("read final main account")
	}
	if err = pool.QueryRow(ctx, `SELECT row_to_json(p)::text FROM company_employee_permissions p WHERE company_id=$1 AND employee_user_id=$2`, companyID, employeeID).Scan(&finalPermissionRow); err != nil {
		t.Fatal("read final employee permission")
	}
	if err = pool.QueryRow(ctx, `SELECT row_to_json(s)::text FROM sessions s WHERE token_hash=$1`, tokenHash).Scan(&finalSessionRow); err != nil {
		t.Fatal("read final session")
	}
	if linkedUserID != mainAccountID || !userActive || !userUpdated.Equal(originalUserUpdated) || !permissionActive || sessionRevoked ||
		finalUserRow != originalUserRow || finalPermissionRow != originalPermissionRow || finalSessionRow != originalSessionRow {
		t.Fatal("company transition altered related state")
	}

	if _, err = pool.Exec(ctx, `UPDATE users SET active=FALSE WHERE id=$1`, mainAccountID); err != nil {
		t.Fatal("make main account inactive")
	}
	companyBeforeActivation, err := detail.Get(ctx, actor, companyID)
	if err != nil || companyBeforeActivation.Active {
		t.Fatal("load company before inactive-account activation")
	}
	var inactiveAccountBefore, inactiveAccountAfter string
	if err = pool.QueryRow(ctx, `SELECT row_to_json(u)::text FROM users u WHERE id=$1`, mainAccountID).Scan(&inactiveAccountBefore); err != nil {
		t.Fatal("snapshot inactive main account")
	}
	if err = service.Activate(ctx, actor, companyID, companyBeforeActivation.UpdatedAt); err != nil {
		t.Fatal("activate company with inactive main account")
	}
	if err = pool.QueryRow(ctx, `SELECT row_to_json(u)::text FROM users u WHERE id=$1`, mainAccountID).Scan(&inactiveAccountAfter); err != nil {
		t.Fatal("read inactive main account after activation")
	}
	if inactiveAccountAfter != inactiveAccountBefore {
		t.Fatal("inactive main account changed during company activation")
	}
}
