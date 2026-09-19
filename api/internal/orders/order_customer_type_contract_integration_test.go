package orders

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/dashboard"
	"foodshop/api/internal/database"

	"github.com/joho/godotenv"
)

type customerTypeCloneNumbers struct{ base, next uint64 }

func (numbers *customerTypeCloneNumbers) Generate(time.Time) (string, error) {
	numbers.next++
	return fmt.Sprintf("FS-20260907-%06X", (numbers.base+numbers.next)%0x1000000), nil
}

// This test can only attach to a disposable B2 clone after its simulated
// backfill and NOT NULL contract. It refuses the active foodshop database.
func TestOrderCustomerTypeContractOnClonePostgreSQL(t *testing.T) {
	clone := os.Getenv("FOODSHOP_CUSTOMER_TYPE_CLONE_DB")
	if clone == "" {
		t.Skip("set FOODSHOP_CUSTOMER_TYPE_CLONE_DB to the disposable B2 clone")
	}
	if !regexp.MustCompile(`^foodshop_customer_type_b2_\d{8}_\d{6}_\d+$`).MatchString(clone) {
		t.Fatal("refusing non-B2 database")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("load PostgreSQL configuration")
	}
	cfg := config.Load()
	if cfg.DBName != clone {
		t.Fatal("database target differs from approved temporary clone")
	}
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var notNull string
	if err := pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns WHERE table_schema='public' AND table_name='orders' AND column_name='customer_type'`).Scan(&notNull); err != nil || notNull != "NO" {
		t.Fatalf("clone is not contracted: nullable=%q err=%v", notNull, err)
	}
	stamp := time.Now().UnixNano()
	fixture := &creditSettlementIntegrationFixture{pool: pool, stamp: stamp}
	individualID := fixture.createUser(t, "contract-individual", "INDIVIDUAL", "USER")
	mainID := fixture.createUser(t, "contract-main", "COMPANY", "USER")
	employeeID := fixture.createUser(t, "contract-employee", "INDIVIDUAL", "EMPLOYEE")
	companyID := fixture.createCompany(t, mainID, "Contract")
	if _, err := pool.Exec(ctx, `UPDATE users SET customer_number=$2,address='Street 1',postal_code='1000',locality='Lausanne',country='CH' WHERE id=$1`, individualID, fmt.Sprintf("B2-%d", stamp)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES($1,$2,TRUE)`, companyID, employeeID); err != nil {
		t.Fatal(err)
	}
	var individualCategory, individualSubcategory, companyCategory, companySubcategory, taxID, productID int64
	if err := pool.QueryRow(ctx, `INSERT INTO categories(name) VALUES($1) RETURNING id`, fmt.Sprintf("B2 Individual %d", stamp)).Scan(&individualCategory); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name) VALUES($1,$2) RETURNING id`, individualCategory, fmt.Sprintf("B2 Individual %d", stamp)).Scan(&individualSubcategory); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO categories(customer_type,name) VALUES('COMPANY',$1) RETURNING id`, fmt.Sprintf("B2 Company %d", stamp)).Scan(&companyCategory); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO subcategories(customer_type,category_id,name) VALUES('COMPANY',$1,$2) RETURNING id`, companyCategory, fmt.Sprintf("B2 Company %d", stamp)).Scan(&companySubcategory); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, fmt.Sprintf("B2 Tax %d", stamp)).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO products(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
		VALUES($1,'B2 Contract Product',$2,$3,5000,'PIECE',$4,0,TRUE) RETURNING id`, fmt.Sprintf("B2-%d", stamp), individualCategory, individualSubcategory, taxID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active)
		VALUES($1,'COMPANY',$2,$3,5000,TRUE)`, productID, companyCategory, companySubcategory); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,100.000)`, productID); err != nil {
		t.Fatal(err)
	}
	instant := time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation())
	service := NewCheckoutServiceWithClock(NewTransactor(pool), &customerTypeCloneNumbers{base: uint64(stamp) % 0x1000000}, func() time.Time { return instant })
	for _, test := range []struct {
		name      string
		identity  CheckoutIdentity
		companyID *int64
		wantType  string
	}{
		{"Individual", CheckoutIdentity{UserID: individualID, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, "INDIVIDUAL"},
		{"Company", CheckoutIdentity{UserID: mainID, Role: "USER", CustomerType: "COMPANY"}, nil, "COMPANY"},
		{"Employee", CheckoutIdentity{UserID: employeeID, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &companyID, "COMPANY"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := CheckoutRequest{IdempotencyKey: fmt.Sprintf("b2-contract-%d-%s", stamp, test.name), CompanyID: test.companyID,
				Items: []CheckoutItemRequest{{ProductID: productID, Quantity: "1"}}}
			detail, err := service.Checkout(ctx, test.identity, request)
			if err != nil {
				t.Fatal(err)
			}
			var kind string
			if err := pool.QueryRow(ctx, `SELECT customer_type::text FROM orders WHERE id=$1`, detail.Order.ID).Scan(&kind); err != nil || kind != test.wantType {
				t.Fatalf("persisted type=%s err=%v", kind, err)
			}
			replayed, err := service.Checkout(ctx, test.identity, request)
			if err != nil || replayed.Order.ID != detail.Order.ID {
				t.Fatalf("replay id=%d err=%v", replayed.Order.ID, err)
			}
			admin := NewAdminOrderRepository(pool)
			if _, err := admin.FindAdminOrderDetail(ctx, detail.Order.ID); err != nil {
				t.Fatalf("Admin detail: %v", err)
			}
			if _, err := (&TransactionStore{db: pool}).GetOrderDetail(ctx, detail.Order.ID); err != nil {
				t.Fatalf("client detail reader: %v", err)
			}
			reader := &TransactionStore{db: pool}
			var clientOrders []Order
			if test.companyID != nil {
				clientOrders, err = reader.ListByCreator(ctx, test.identity.UserID, OrderPage{Limit: 40})
			} else if test.wantType == "COMPANY" {
				clientOrders, err = reader.ListByCompany(ctx, companyID, OrderPage{Limit: 40})
			} else {
				clientOrders, err = reader.ListByCustomer(ctx, test.identity.UserID, OrderPage{Limit: 40})
			}
			found := false
			for _, order := range clientOrders {
				found = found || order.ID == detail.Order.ID
			}
			if err != nil || !found {
				t.Fatalf("client list id=%d found=%v err=%v", detail.Order.ID, found, err)
			}
		})
	}
	admin := NewAdminOrderRepository(pool)
	if page, err := admin.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40}); err != nil || page.Total < 14 {
		t.Fatalf("Admin mixed list=%+v err=%v", page, err)
	}
	if page, err := admin.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 5, Direction: AdminOrderCursorNext}); err != nil || len(page.Items) != 5 {
		t.Fatalf("Admin mixed cursor=%+v err=%v", page, err)
	}
	if _, err := dashboard.NewRepository(pool).Load(ctx, instant); err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM companies WHERE id=$1`, companyID); err != nil {
		t.Fatalf("delete Company in clone: %v", err)
	}
	var preserved int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE customer_type='COMPANY' AND company_id IS NULL AND customer_user_id=$1`, mainID).Scan(&preserved); err != nil || preserved != 2 {
		t.Fatalf("Company snapshot after deletion=%d err=%v", preserved, err)
	}
}
