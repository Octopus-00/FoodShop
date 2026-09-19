package orders

import (
	"context"
	"fmt"
	"testing"
	"time"

	"foodshop/api/internal/dashboard"
)

// The fixture migrates a disposable database through the current migrations.
func TestOrderCustomerTypeExpandPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t, 73)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	individualID := fixture.createUser(t, "customer-type-individual", "INDIVIDUAL", "USER")
	mainID := fixture.createUser(t, "customer-type-main", "COMPANY", "USER")
	employeeID := fixture.createUser(t, "customer-type-employee", "INDIVIDUAL", "EMPLOYEE")
	companyID := fixture.createCompany(t, mainID, "Customer Type")
	if _, err := fixture.pool.Exec(ctx, `UPDATE users SET customer_number=$2,address='Street 1',postal_code='1000',locality='Lausanne',country='CH' WHERE id=$1`, individualID, fmt.Sprintf("CT-%d", stamp)); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES($1,$2,TRUE)`, companyID, employeeID); err != nil {
		t.Fatal(err)
	}
	var categoryID, subcategoryID, companyCategoryID, companySubcategoryID, taxID, productID int64
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO categories(name) VALUES($1) RETURNING id`, fmt.Sprintf("Customer Type %d", stamp)).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name) VALUES($1,$2) RETURNING id`, categoryID, fmt.Sprintf("Customer Type %d", stamp)).Scan(&subcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO categories(customer_type,name) VALUES('COMPANY',$1) RETURNING id`, fmt.Sprintf("Company Customer Type %d", stamp)).Scan(&companyCategoryID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO subcategories(customer_type,category_id,name) VALUES('COMPANY',$1,$2) RETURNING id`, companyCategoryID, fmt.Sprintf("Company Customer Type %d", stamp)).Scan(&companySubcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, fmt.Sprintf("Customer Type %d", stamp)).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO products(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
		VALUES($1,'Customer Type Product',$2,$3,5000,'PIECE',$4,0,TRUE) RETURNING id`, fmt.Sprintf("CT-%d", stamp), categoryID, subcategoryID, taxID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active)
		VALUES($1,'COMPANY',$2,$3,5000,TRUE)`, productID, companyCategoryID, companySubcategoryID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,100.000)`, productID); err != nil {
		t.Fatal(err)
	}
	// Legacy SQL writes remain legal during expand and retain NULL.
	legacyID, _ := fixture.createInvoice(t, individualID, nil, individualID, "100")
	if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET customer_type=NULL WHERE id=$1`, legacyID); err != nil {
		t.Fatal(err)
	}
	instant := time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation())
	service := NewCheckoutServiceWithClock(NewTransactor(fixture.pool), &integrationCheckoutNumbers{}, func() time.Time { return instant })
	tests := []struct {
		name             string
		identity         CheckoutIdentity
		companyID        *int64
		ownerID, actorID int64
		wantType         string
		wantPayment      PaymentMode
	}{
		{"Individual", CheckoutIdentity{UserID: individualID, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, individualID, individualID, "INDIVIDUAL", PaymentModeDelivery},
		{"Company main", CheckoutIdentity{UserID: mainID, Role: "USER", CustomerType: "COMPANY"}, nil, mainID, mainID, "COMPANY", PaymentModeInvoice},
		{"Employee", CheckoutIdentity{UserID: employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &companyID, mainID, employeeID, "COMPANY", PaymentModeInvoice},
	}
	newIDs := make([]int64, 0, len(tests))
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := CheckoutRequest{IdempotencyKey: fmt.Sprintf("customer-type-%d-%s", stamp, test.name), CompanyID: test.companyID,
				Items: []CheckoutItemRequest{{ProductID: productID, Quantity: "1"}}}
			detail, err := service.Checkout(ctx, test.identity, request)
			if err != nil {
				t.Fatal(err)
			}
			var gotType, payment string
			var gotCompany *int64
			var owner, actor int64
			if err := fixture.pool.QueryRow(ctx, `SELECT customer_type::text, company_id, customer_user_id, created_by_user_id, payment_mode::text FROM orders WHERE id=$1`, detail.Order.ID).
				Scan(&gotType, &gotCompany, &owner, &actor, &payment); err != nil {
				t.Fatal(err)
			}
			if gotType != test.wantType || owner != test.ownerID || actor != test.actorID || payment != string(test.wantPayment) || (gotCompany != nil) != (test.wantType == "COMPANY") {
				t.Fatalf("persisted order type=%s company=%v owner=%d actor=%d payment=%s", gotType, gotCompany, owner, actor, payment)
			}
			newIDs = append(newIDs, detail.Order.ID)
			if test.name == "Individual" {
				// Model a pre-073 order with a valid historical idempotency key.
				if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET customer_type=NULL WHERE id=$1`, detail.Order.ID); err != nil {
					t.Fatal(err)
				}
				replayed, err := service.Checkout(ctx, test.identity, request)
				if err != nil || replayed.Order.ID != detail.Order.ID {
					t.Fatalf("legacy replay=%+v err=%v", replayed.Order, err)
				}
				var stillNull bool
				if err := fixture.pool.QueryRow(ctx, `SELECT customer_type IS NULL FROM orders WHERE id=$1`, detail.Order.ID).Scan(&stillNull); err != nil || !stillNull {
					t.Fatalf("legacy replay rewrote type: null=%v err=%v", stillNull, err)
				}
			}
		})
	}
	var legacyNull bool
	if err := fixture.pool.QueryRow(ctx, `SELECT customer_type IS NULL FROM orders WHERE id=$1`, legacyID).Scan(&legacyNull); err != nil || !legacyNull {
		t.Fatalf("legacy order type: null=%v err=%v", legacyNull, err)
	}
	admin := NewAdminOrderRepository(fixture.pool)
	if _, err := admin.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40}); err == nil {
		t.Fatal("Admin list must reject historical NULL customer_type")
	}
	if _, err := admin.FindAdminOrderDetail(ctx, legacyID); err == nil {
		t.Fatal("Admin detail must reject historical NULL customer_type")
	}
	if _, err := admin.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 40, Direction: AdminOrderCursorNext}); err == nil {
		t.Fatal("Admin cursor must reject historical NULL customer_type")
	}
	if _, err := dashboard.NewRepository(fixture.pool).Load(ctx, instant); err == nil {
		t.Fatal("Dashboard must reject historical NULL customer_type")
	}
	if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET customer_type='INDIVIDUAL' WHERE customer_type IS NULL`); err != nil {
		t.Fatal(err)
	}
	list, err := admin.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40})
	if err != nil || list.Total < 4 {
		t.Fatalf("mixed Admin list=%+v err=%v", list, err)
	}
	for index, id := range newIDs {
		want := "COMPANY"
		if index == 0 {
			want = "INDIVIDUAL"
		}
		found := false
		for _, summary := range list.Items {
			if summary.ID == id {
				found = summary.CustomerType == want
			}
		}
		if !found {
			t.Fatalf("Admin list id=%d want=%s items=%+v", id, want, list.Items)
		}
	}
	for _, id := range append([]int64{legacyID}, newIDs...) {
		if _, err := admin.FindAdminOrderDetail(ctx, id); err != nil {
			t.Fatalf("mixed Admin detail id=%d err=%v", id, err)
		}
	}
	cursor, err := admin.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 2, Direction: AdminOrderCursorNext})
	if err != nil || len(cursor.Items) != 2 || !cursor.HasNext {
		t.Fatalf("mixed Admin cursor=%+v err=%v", cursor, err)
	}
	initialDashboard, err := dashboard.NewRepository(fixture.pool).Load(ctx, instant)
	if err != nil {
		t.Fatalf("mixed Dashboard: %v", err)
	}
	for index, id := range newIDs {
		want := "COMPANY"
		if index == 0 {
			want = "INDIVIDUAL"
		}
		found := false
		for _, recent := range initialDashboard.RecentOrders {
			if recent.ID == id {
				found = recent.CustomerType == want
			}
		}
		if !found {
			t.Fatalf("Dashboard id=%d want=%s recent=%+v", id, want, initialDashboard.RecentOrders)
		}
	}
	if _, err := fixture.pool.Exec(ctx, `UPDATE companies SET active=FALSE WHERE id=$1`, companyID); err != nil {
		t.Fatal(err)
	}
	for _, id := range newIDs[1:] {
		var gotType string
		if err := fixture.pool.QueryRow(ctx, `SELECT customer_type::text FROM orders WHERE id=$1`, id).Scan(&gotType); err != nil || gotType != "COMPANY" {
			t.Fatalf("disabled Company order id=%d type=%s err=%v", id, gotType, err)
		}
	}
	if _, err := fixture.pool.Exec(ctx, `DELETE FROM companies WHERE id=$1`, companyID); err != nil {
		t.Fatalf("temporary Company deletion: %v", err)
	}
	for _, id := range newIDs[1:] {
		var gotType string
		var detachedCompany *int64
		if err := fixture.pool.QueryRow(ctx, `SELECT customer_type::text,company_id FROM orders WHERE id=$1`, id).Scan(&gotType, &detachedCompany); err != nil || gotType != "COMPANY" || detachedCompany != nil {
			t.Fatalf("deleted Company order id=%d type=%s company=%v err=%v", id, gotType, detachedCompany, err)
		}
	}
	list, err = admin.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40})
	if err != nil {
		t.Fatal(err)
	}
	cursor, err = admin.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 40, Direction: AdminOrderCursorNext})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range newIDs[1:] {
		for _, rows := range [][]AdminOrderSummary{list.Items, cursor.Items} {
			found := false
			for _, item := range rows {
				if item.ID == id {
					found = item.CustomerType == "COMPANY" && item.CompanyName != nil && *item.CompanyName == item.CustomerDisplayName
				}
			}
			if !found {
				t.Fatalf("deleted Company list/cursor snapshot id=%d rows=%+v", id, rows)
			}
		}
		detail, err := admin.FindAdminOrderDetail(ctx, id)
		if err != nil || detail.Order.CustomerType == nil || *detail.Order.CustomerType != OrderCustomerTypeCompany || detail.Order.CompanyID != nil {
			t.Fatalf("deleted Company Admin detail=%+v err=%v", detail.Order, err)
		}
	}
	view, err := dashboard.NewRepository(fixture.pool).Load(ctx, instant)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range newIDs[1:] {
		found := false
		for _, recent := range view.RecentOrders {
			if recent.ID == id {
				found = recent.CustomerType == "COMPANY"
			}
		}
		if !found {
			t.Fatalf("deleted Company Dashboard order id=%d recent=%+v", id, view.RecentOrders)
		}
	}
	client := NewClientOrderRepository(fixture.pool)
	if _, err := client.FindClientOrder(ctx, clientOrderOwnership{Scope: clientOrdersByCompanyMainAccount, UserID: mainID}, newIDs[1]); err != ErrOrderNotFound {
		t.Fatalf("deleted Company must not restore client access: %v", err)
	}
}
