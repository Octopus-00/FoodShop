package orders

import (
	"context"
	"errors"
	"testing"
)

func TestResolveCheckoutCustomerPostgreSQL(t *testing.T) {
	fixture := newCustomerIntegrationFixture(t)
	ctx := context.Background()
	transactor := NewTransactor(fixture.pool)

	resolve := func(identity CheckoutIdentity, companyID *int64) (ResolvedCustomer, error) {
		var customer ResolvedCustomer
		err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			customer, err = resolveCheckoutCustomer(ctx, store, identity, ParsedCheckoutRequest{CompanyID: companyID})
			return err
		})
		return customer, err
	}

	individual, err := resolve(CheckoutIdentity{UserID: fixture.individualID, Role: "USER", CustomerType: "INDIVIDUAL"}, nil)
	if err != nil || individual.CustomerUserID != fixture.individualID || individual.PaymentMode != PaymentModeDelivery {
		t.Fatalf("Individual réel incorrect: %+v err=%v", individual, err)
	}

	company, err := resolve(CheckoutIdentity{UserID: fixture.mainID, Role: "USER", CustomerType: "COMPANY"}, nil)
	if err != nil || company.CompanyID == nil || *company.CompanyID != fixture.companyID || company.PaymentMode != PaymentModeInvoice {
		t.Fatalf("Company réelle incorrecte: %+v err=%v", company, err)
	}

	employee, err := resolve(CheckoutIdentity{UserID: fixture.employeeID, Role: "EMPLOYEE"}, &fixture.companyID)
	if err != nil || employee.CustomerUserID != fixture.mainID || employee.CreatedByUserID != fixture.employeeID {
		t.Fatalf("Employee réel incorrect: %+v err=%v", employee, err)
	}

	mustCustomerExec(t, fixture.pool, `UPDATE companies SET email=NULL, phone=NULL WHERE id=$1`, fixture.companyID)
	fallback, err := resolve(CheckoutIdentity{UserID: fixture.mainID, Role: "USER", CustomerType: "COMPANY"}, nil)
	if err != nil || fallback.CustomerEmail == nil || fallback.CustomerPhone != nil {
		t.Fatalf("fallback réel incorrect: %+v err=%v", fallback, err)
	}

	mustCustomerExec(t, fixture.pool, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, fixture.companyID, fixture.employeeID)
	_, err = resolve(CheckoutIdentity{UserID: fixture.employeeID, Role: "EMPLOYEE"}, &fixture.companyID)
	if !errors.Is(err, ErrEmployeePermissionInactive) {
		t.Fatalf("permission inactive réelle=%v", err)
	}
}
