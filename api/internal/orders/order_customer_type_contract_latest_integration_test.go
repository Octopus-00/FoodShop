package orders

import (
	"context"
	"fmt"
	"testing"
	"time"

	"foodshop/api/internal/dashboard"
)

func TestOrderCustomerTypeContractCheckoutAndAdminPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	individualID := fixture.createUser(t, "contract-individual", "INDIVIDUAL", "USER")
	mainID := fixture.createUser(t, "contract-main", "COMPANY", "USER")
	employeeID := fixture.createUser(t, "contract-employee", "INDIVIDUAL", "EMPLOYEE")
	companyID := fixture.createCompany(t, mainID, "Contract")
	if _, err := fixture.pool.Exec(ctx, `UPDATE users SET customer_number=$2,address='Street 1',postal_code='1000',locality='Lausanne',country='CH' WHERE id=$1`, individualID, fmt.Sprintf("CON-%d", stamp)); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES($1,$2,TRUE)`, companyID, employeeID); err != nil {
		t.Fatal(err)
	}
	var individualCategory, individualSubcategory, companyCategory, companySubcategory, taxID, productID int64
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO categories(name) VALUES($1) RETURNING id`, fmt.Sprintf("Contract %d", stamp)).Scan(&individualCategory); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name) VALUES($1,$2) RETURNING id`, individualCategory, fmt.Sprintf("Contract %d", stamp)).Scan(&individualSubcategory); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO categories(customer_type,name) VALUES('COMPANY',$1) RETURNING id`, fmt.Sprintf("Contract Company %d", stamp)).Scan(&companyCategory); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO subcategories(customer_type,category_id,name) VALUES('COMPANY',$1,$2) RETURNING id`, companyCategory, fmt.Sprintf("Contract Company %d", stamp)).Scan(&companySubcategory); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, fmt.Sprintf("Contract %d", stamp)).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO products(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
		VALUES($1,'Contract Product',$2,$3,5000,'PIECE',$4,0,TRUE) RETURNING id`, fmt.Sprintf("CON-%d", stamp), individualCategory, individualSubcategory, taxID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active)
		VALUES($1,'COMPANY',$2,$3,5000,TRUE)`, productID, companyCategory, companySubcategory); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,100)`, productID); err != nil {
		t.Fatal(err)
	}
	service := NewCheckoutServiceWithClock(NewTransactor(fixture.pool), &integrationCheckoutNumbers{},
		func() time.Time { return time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation()) })
	tests := []struct {
		name, want string
		identity   CheckoutIdentity
		companyID  *int64
	}{
		{"individual", "INDIVIDUAL", CheckoutIdentity{UserID: individualID, Role: "USER", CustomerType: "INDIVIDUAL"}, nil},
		{"company main", "COMPANY", CheckoutIdentity{UserID: mainID, Role: "USER", CustomerType: "COMPANY"}, nil},
		{"employee", "COMPANY", CheckoutIdentity{UserID: employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &companyID},
	}
	var companyOrderID int64
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := CheckoutRequest{IdempotencyKey: fmt.Sprintf("contract-%d-%s", stamp, test.name), CompanyID: test.companyID,
				Items: []CheckoutItemRequest{{ProductID: productID, Quantity: "1"}}}
			first, err := service.Checkout(ctx, test.identity, request)
			if err != nil {
				t.Fatal(err)
			}
			replayed, err := service.Checkout(ctx, test.identity, request)
			if err != nil || replayed.Order.ID != first.Order.ID {
				t.Fatalf("replay=%d first=%d err=%v", replayed.Order.ID, first.Order.ID, err)
			}
			var actual string
			var count int
			if err := fixture.pool.QueryRow(ctx, `SELECT customer_type::text FROM orders WHERE id=$1`, first.Order.ID).Scan(&actual); err != nil || actual != test.want {
				t.Fatalf("persisted type=%q want=%q err=%v", actual, test.want, err)
			}
			if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE customer_user_id=$1 AND idempotency_key=$2`, first.Order.CustomerUserID, request.IdempotencyKey).Scan(&count); err != nil || count != 1 {
				t.Fatalf("replay inserted another order: %d %v", count, err)
			}
			admin := NewAdminOrderRepository(fixture.pool)
			list, err := admin.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, item := range list.Items {
				if item.ID == first.Order.ID {
					found = item.CustomerType == test.want
				}
			}
			if !found {
				t.Fatalf("Admin list missing historical type for %d", first.Order.ID)
			}
			pending := OrderStatusPending
			filtered, err := admin.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40, Status: &pending, Query: first.Order.OrderNumber})
			if err != nil || filtered.Total != 1 || filtered.Items[0].ID != first.Order.ID || filtered.Items[0].CustomerType != test.want {
				t.Fatalf("Admin status/q type: %+v %v", filtered, err)
			}
			cursor, err := admin.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 40, Direction: AdminOrderCursorNext})
			if err != nil || len(cursor.Items) == 0 {
				t.Fatalf("Admin cursor: %+v %v", cursor, err)
			}
			detail, err := admin.FindAdminOrderDetail(ctx, first.Order.ID)
			if err != nil || detail.Order.CustomerType == nil || string(*detail.Order.CustomerType) != test.want {
				t.Fatalf("Admin detail type=%v err=%v", detail.Order.CustomerType, err)
			}
			if test.name == "company main" {
				companyOrderID = first.Order.ID
			}
		})
	}
	view, err := dashboard.NewRepository(fixture.pool).Load(ctx, time.Now())
	if err != nil || len(view.RecentOrders) == 0 {
		t.Fatalf("Dashboard: %+v %v", view, err)
	}
	if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET created_at=NOW() WHERE id=$1`, companyOrderID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `DELETE FROM companies WHERE id=$1`, companyID); err != nil {
		t.Fatal(err)
	}
	admin := NewAdminOrderRepository(fixture.pool)
	detail, err := admin.FindAdminOrderDetail(ctx, companyOrderID)
	if err != nil || detail.Order.CompanyID != nil || detail.Order.CustomerType == nil || *detail.Order.CustomerType != OrderCustomerTypeCompany {
		t.Fatalf("deleted Company detail=%+v err=%v", detail.Order, err)
	}
	list, err := admin.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range list.Items {
		if item.ID == companyOrderID {
			found = item.CustomerType == "COMPANY" && item.CompanyName != nil
		}
	}
	if !found {
		t.Fatal("deleted Company lost the historical list snapshot")
	}
	view, err = dashboard.NewRepository(fixture.pool).Load(ctx, time.Now())
	if err != nil || len(view.RecentOrders) == 0 || view.RecentOrders[0].ID != companyOrderID || view.RecentOrders[0].CustomerType != "COMPANY" {
		t.Fatalf("deleted Company Dashboard: %+v %v", view.RecentOrders, err)
	}
	if _, err := NewClientOrderRepository(fixture.pool).FindClientOrder(ctx,
		clientOrderOwnership{Scope: clientOrdersByCompanyMainAccount, UserID: mainID}, companyOrderID); err != ErrOrderNotFound {
		t.Fatalf("deleted Company restored client access: %v", err)
	}
}
