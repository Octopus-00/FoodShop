package companies_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/companies"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"

	"github.com/joho/godotenv"
)

func TestEmployeeCompaniesRepositoryPostgreSQLFiltersCurrentAccess(t *testing.T) {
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
	marker := fmt.Sprintf("employee-self-%d", time.Now().UnixNano())
	pattern := marker + "%@example.invalid"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM companies WHERE main_account_user_id IN (SELECT id FROM users WHERE email LIKE $1)`, pattern)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE email LIKE $1`, pattern)
	}
	cleanup()
	defer cleanup()

	employee := insertAssociationUser(t, pool, marker+"-employee@example.invalid", "EMPLOYEE", "INDIVIDUAL", true, "Employé", "Actif")
	mainAlpha := insertAssociationUser(t, pool, marker+"-alpha@example.invalid", "USER", "COMPANY", true, "Main", "Alpha")
	mainZeta := insertAssociationUser(t, pool, marker+"-zeta@example.invalid", "USER", "COMPANY", true, "Main", "Zeta")
	mainInactiveCompany := insertAssociationUser(t, pool, marker+"-inactive-company@example.invalid", "USER", "COMPANY", true, "Main", "Inactive Company")
	mainInactivePermission := insertAssociationUser(t, pool, marker+"-inactive-permission@example.invalid", "USER", "COMPANY", true, "Main", "Inactive Permission")
	mainInactive := insertAssociationUser(t, pool, marker+"-inactive-main@example.invalid", "USER", "COMPANY", true, "Main", "Inactive")

	companyZeta := insertAssociationCompany(t, pool, mainZeta, "Zeta Self Service", true)
	companyAlpha := insertAssociationCompany(t, pool, mainAlpha, "Alpha Self Service", true)
	companyInactive := insertAssociationCompany(t, pool, mainInactiveCompany, "Inactive Company", false)
	companyInactivePermission := insertAssociationCompany(t, pool, mainInactivePermission, "Inactive Permission", true)
	companyInactiveMain := insertAssociationCompany(t, pool, mainInactive, "Inactive Main", true)
	if _, err = pool.Exec(ctx, `UPDATE users SET active=FALSE WHERE id=$1`, mainInactive); err != nil {
		t.Fatal("deactivate main account")
	}
	if _, err = pool.Exec(ctx, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES
        ($1,$6,TRUE),($2,$6,TRUE),($3,$6,TRUE),($4,$6,FALSE),($5,$6,TRUE)`,
		companyZeta, companyAlpha, companyInactive, companyInactivePermission, companyInactiveMain, employee); err != nil {
		t.Fatal("insert employee permissions")
	}

	repository := companies.NewRepository(pool)
	items, err := repository.ListAccessibleEmployeeCompanies(ctx, employee)
	if err != nil || len(items) != 2 || items[0].CompanyID != companyAlpha || items[0].Name != "Alpha Self Service" || items[1].CompanyID != companyZeta || items[1].Name != "Zeta Self Service" {
		t.Fatalf("items=%+v err=%v", items, err)
	}

	if _, err = pool.Exec(ctx, `UPDATE users SET active=FALSE WHERE id=$1`, employee); err != nil {
		t.Fatal("deactivate employee")
	}
	items, err = repository.ListAccessibleEmployeeCompanies(ctx, employee)
	if err != nil || items == nil || len(items) != 0 {
		t.Fatalf("inactive employee items=%+v err=%v", items, err)
	}
}
