package orders

import (
	"context"
	"errors"
	"testing"
	"time"

	"foodshop/api/internal/sessions"
)

func TestCompanyShopAccessPostgreSQLCompanyAndEmployee(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	tx, err := fixture.customers.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	replaceShopRangesInTransaction(t, tx, []storedShopRange{{day: 1, start: "08:00", end: "17:00"}})
	location := mustDeliveryLocation(t, "Europe/Zurich")
	now := time.Date(2026, 9, 7, 9, 0, 0, 0, location)
	service := NewCompanyShopAccessService(tx, func() time.Time { return now })

	company, err := service.Status(ctx, sessions.Identity{UserID: fixture.customers.mainID, Role: "USER", CustomerType: "COMPANY"}, nil)
	if err != nil || !company.Open || company.Timezone != "Europe/Zurich" {
		t.Fatalf("Company status=%+v err=%v", company, err)
	}
	if _, err = service.Status(ctx, sessions.Identity{UserID: fixture.customers.employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &fixture.customers.companyID); !errors.Is(err, ErrCompanyContextNotAllowed) {
		t.Fatalf("Employee status temporel err=%v", err)
	}
	replaceShopRangesInTransaction(t, tx, nil)
	if err = service.AuthorizeCatalog(ctx, sessions.Identity{UserID: fixture.customers.employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &fixture.customers.companyID); err != nil {
		t.Fatalf("Catalogue Employee fermé hebdomadairement: %v", err)
	}
	if err = service.AuthorizeCatalog(ctx, sessions.Identity{UserID: fixture.customers.mainID, Role: "USER", CustomerType: "COMPANY"}, nil); !errors.Is(err, ErrCompanyShopClosed) {
		t.Fatalf("Catalogue Company fermé hebdomadairement: %v", err)
	}
	date := now.Format("2006-01-02")
	replaceShopDateExceptionInTransaction(t, tx, date, true, nil)
	if err = service.AuthorizeCatalog(ctx, sessions.Identity{UserID: fixture.customers.employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &fixture.customers.companyID); err != nil {
		t.Fatalf("Catalogue Employee sous fermeture exceptionnelle: %v", err)
	}
	replaceShopDateExceptionInTransaction(t, tx, date, true, []storedShopRange{{start: "10:00", end: "12:00"}})
	if err = service.AuthorizeCatalog(ctx, sessions.Identity{UserID: fixture.customers.employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &fixture.customers.companyID); err != nil {
		t.Fatalf("Catalogue Employee hors plage exceptionnelle: %v", err)
	}

	if _, err = tx.Exec(ctx, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, fixture.customers.companyID, fixture.customers.employeeID); err != nil {
		t.Fatal(err)
	}
	if err = service.AuthorizeCatalog(ctx, sessions.Identity{UserID: fixture.customers.employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &fixture.customers.companyID); !errors.Is(err, ErrCompanyShopAccessDenied) {
		t.Fatalf("permission inactive err=%v", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE company_employee_permissions SET active=TRUE WHERE company_id=$1 AND employee_user_id=$2`, fixture.customers.companyID, fixture.customers.employeeID); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, disable, restore string
	}{
		{"employee inactive", `UPDATE users SET active=FALSE WHERE id=$1`, `UPDATE users SET active=TRUE WHERE id=$1`},
		{"company inactive", `UPDATE companies SET active=FALSE WHERE id=$1`, `UPDATE companies SET active=TRUE WHERE id=$1`},
		{"main account inactive", `UPDATE users SET active=FALSE WHERE id=$1`, `UPDATE users SET active=TRUE WHERE id=$1`},
	} {
		id := fixture.customers.employeeID
		if test.name == "company inactive" {
			id = fixture.customers.companyID
		} else if test.name == "main account inactive" {
			id = fixture.customers.mainID
		}
		if _, err = tx.Exec(ctx, test.disable, id); err != nil {
			t.Fatal(err)
		}
		if err = service.AuthorizeCatalog(ctx, sessions.Identity{UserID: fixture.customers.employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &fixture.customers.companyID); !errors.Is(err, ErrCompanyShopAccessDenied) {
			t.Fatalf("%s err=%v", test.name, err)
		}
		if _, err = tx.Exec(ctx, test.restore, id); err != nil {
			t.Fatal(err)
		}
	}
	forgedCompanyID := fixture.customers.companyID + 1_000_000
	if err = service.AuthorizeCatalog(ctx, sessions.Identity{UserID: fixture.customers.employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &forgedCompanyID); !errors.Is(err, ErrCompanyShopAccessDenied) {
		t.Fatalf("Company forgée err=%v", err)
	}
}
