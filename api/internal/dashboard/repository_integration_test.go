package dashboard

import (
	"context"
	"fmt"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/stock"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestRepositoryMatchesAdminDomainCountersPostgreSQL verrouille la cohérence
// entre les cartes Dashboard et les filtres des pages Admin. La base est créée
// par le test et ne peut jamais viser la base FoodShop locale ou de production.
func TestRepositoryMatchesAdminDomainCountersPostgreSQL(t *testing.T) {
	database := testdb.Create(t, "dashsummary", "../../migrations")
	ctx := context.Background()
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	fixture := seedDashboardSummaryFixture(t, ctx, database.Pool, now)

	result, err := NewRepository(database.Pool).Load(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	want := Summary{PendingOrders: 1, ActiveProducts: 6, CriticalStockProducts: 4, ActivePromotions: 3, ActiveUsers: 2}
	if result.Summary != want {
		t.Fatalf("summary=%+v want=%+v", result.Summary, want)
	}

	active := true
	productsCount, err := products.CountAdminProducts(ctx, database.Pool, products.AdminListInput{Audience: catalogaudience.Individual, Active: &active})
	if err != nil {
		t.Fatal(err)
	}
	stockCount, err := stock.Count(ctx, database.Pool, stock.Query{CriticalOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	promotionsCount, err := promotions.CountAdminPromotions(ctx, database.Pool, promotions.AdminListInput{
		Audience: catalogaudience.Individual, Status: promotions.PromotionStatusEffective, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if productsCount != result.Summary.ActiveProducts || stockCount != result.Summary.CriticalStockProducts || promotionsCount != result.Summary.ActivePromotions {
		t.Fatalf("domain counts products=%d stock=%d promotions=%d dashboard=%+v", productsCount, stockCount, promotionsCount, result.Summary)
	}
	productsPage, err := products.NewRepository(database.Pool).ListAdmin(ctx, products.AdminListInput{
		Audience: catalogaudience.Individual, Active: &active, Page: 1, Limit: 100,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	stockPage, err := stock.NewRepository(database.Pool).List(ctx, stock.Query{CriticalOnly: true, Page: 1, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	promotionsPage, err := promotions.NewRepository(database.Pool).ListAdminForAudience(ctx, promotions.AdminListInput{
		Audience: catalogaudience.Individual, Status: promotions.PromotionStatusEffective, Now: now, Page: 1, Limit: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if productsPage.Total != result.Summary.ActiveProducts || stockPage.Total != result.Summary.CriticalStockProducts || promotionsPage.Total != result.Summary.ActivePromotions {
		t.Fatalf("page totals products=%d stock=%d promotions=%d dashboard=%+v", productsPage.Total, stockPage.Total, promotionsPage.Total, result.Summary)
	}

	// products.active est volontairement faux : seule la publication active
	// compte pour Products et la visibilité réelle compte pour Stock.
	if !containsCriticalProduct(result.CriticalStock, fixture.legacyInactiveVisibleProductID) {
		t.Fatal("legacy-inactive Product with a visible publication is missing from critical stock")
	}
	if occurrences(result.CriticalStock, fixture.twoAudienceProductID) != 1 {
		t.Fatal("a Product visible to two audiences must occur once")
	}
	for _, hidden := range []int64{fixture.inactiveCategoryProductID, fixture.inactiveSubcategoryProductID} {
		if containsCriticalProduct(result.CriticalStock, hidden) {
			t.Fatalf("Product %d with an inactive classification is visible in critical stock", hidden)
		}
	}

	var sessions int64
	if err := database.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id=$1`, fixture.activeUserID).Scan(&sessions); err != nil || sessions != 2 {
		t.Fatalf("sessions=%d err=%v", sessions, err)
	}
	if result.Summary.ActiveUsers != 2 {
		t.Fatalf("active users=%d: the counter is for enabled accounts, not sessions", result.Summary.ActiveUsers)
	}
	if len(result.OrdersByStatus) != 6 || result.OrdersByStatus[0].Status != "PENDING" || result.OrdersByStatus[0].Count != 1 ||
		result.OrdersByStatus[1].Status != "VALIDATED" || result.OrdersByStatus[1].Count != 1 {
		t.Fatalf("orders by status=%+v", result.OrdersByStatus)
	}
}

type dashboardSummaryFixture struct {
	activeUserID, legacyInactiveVisibleProductID, twoAudienceProductID int64
	inactiveCategoryProductID, inactiveSubcategoryProductID            int64
}

func seedDashboardSummaryFixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool, now time.Time) dashboardSummaryFixture {
	t.Helper()
	fixture := dashboardSummaryFixture{}
	insertUser := func(email string, active bool) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO users(email,password_hash,first_name,last_name,customer_type,role,active)
VALUES($1,'not-a-credential','Dashboard','Fixture','INDIVIDUAL','USER',$2) RETURNING id`, email, active).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	fixture.activeUserID = insertUser("dashboard-active@example.invalid", true)
	secondActiveUserID := insertUser("dashboard-active-2@example.invalid", true)
	_ = insertUser("dashboard-inactive@example.invalid", false)
	for index := 1; index <= 2; index++ {
		if _, err := pool.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,csrf_token_hash,created_at,last_seen_at,expires_at)
VALUES(decode(repeat($1,32),'hex'),$2,decode(repeat($3,32),'hex'),$4::timestamptz,$4::timestamptz,$4::timestamptz+interval '1 hour')`,
			fmt.Sprintf("%02x", index), fixture.activeUserID, fmt.Sprintf("%02x", index+10), now); err != nil {
			t.Fatal(err)
		}
	}

	var category, subcategory, inactiveCategory, inactiveCategorySubcategory, inactiveSubcategory, companyCategory, companySubcategory, taxCategory int64
	mustDashboardScan(t, pool.QueryRow(ctx, `INSERT INTO categories(name,customer_type,active) VALUES('Dashboard Individual','INDIVIDUAL',TRUE) RETURNING id`), &category)
	mustDashboardScan(t, pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,customer_type,active) VALUES($1,'Dashboard Individual','INDIVIDUAL',TRUE) RETURNING id`, category), &subcategory)
	mustDashboardScan(t, pool.QueryRow(ctx, `INSERT INTO categories(name,customer_type,active) VALUES('Dashboard Inactive','INDIVIDUAL',FALSE) RETURNING id`), &inactiveCategory)
	mustDashboardScan(t, pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,customer_type,active) VALUES($1,'Dashboard Inactive Category','INDIVIDUAL',TRUE) RETURNING id`, inactiveCategory), &inactiveCategorySubcategory)
	mustDashboardScan(t, pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,customer_type,active) VALUES($1,'Dashboard Inactive Subcategory','INDIVIDUAL',FALSE) RETURNING id`, category), &inactiveSubcategory)
	mustDashboardScan(t, pool.QueryRow(ctx, `INSERT INTO categories(name,customer_type,active) VALUES('Dashboard Company','COMPANY',TRUE) RETURNING id`), &companyCategory)
	mustDashboardScan(t, pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,customer_type,active) VALUES($1,'Dashboard Company','COMPANY',TRUE) RETURNING id`, companyCategory), &companySubcategory)
	mustDashboardScan(t, pool.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active) VALUES('Dashboard Tax',2.60,TRUE) RETURNING id`), &taxCategory)

	type publication struct {
		audience                  string
		categoryID, subcategoryID int64
		active                    bool
	}
	createProduct := func(reference string, legacyActive bool, stockQuantity *string, publications ...publication) int64 {
		var productID int64
		if err := pool.QueryRow(ctx, `INSERT INTO products(reference,name,category_id,subcategory_id,price_cents,unit,
unit_quantity,tax_category_id,minimum_stock,active) VALUES($1,$1,$2,$3,1000,'PIECE',1,$4,10,$5) RETURNING id`,
			reference, category, subcategory, taxCategory, legacyActive).Scan(&productID); err != nil {
			t.Fatal(err)
		}
		if stockQuantity != nil {
			if _, err := pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,$2::numeric)`, productID, *stockQuantity); err != nil {
				t.Fatal(err)
			}
		}
		for _, item := range publications {
			if _, err := pool.Exec(ctx, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active)
VALUES($1,$2,$3,$4,1000,$5)
ON CONFLICT(product_id,customer_type) DO UPDATE SET category_id=EXCLUDED.category_id,
subcategory_id=EXCLUDED.subcategory_id,price_cents=EXCLUDED.price_cents,active=EXCLUDED.active`,
				productID, item.audience, item.categoryID, item.subcategoryID, item.active); err != nil {
				t.Fatal(err)
			}
		}
		return productID
	}
	individual := func(active bool) publication { return publication{"INDIVIDUAL", category, subcategory, active} }
	company := func(active bool) publication {
		return publication{"COMPANY", companyCategory, companySubcategory, active}
	}
	below, equal, above := "9", "10", "11"

	p1 := createProduct("DASH-P1", true, nil, individual(true), company(false))
	fixture.legacyInactiveVisibleProductID = createProduct("DASH-P2", false, &below, individual(true))
	p3 := createProduct("DASH-P3", true, &equal, individual(false), company(true))
	p4 := createProduct("DASH-P4", true, &above, individual(true))
	fixture.inactiveCategoryProductID = createProduct("DASH-P5", true, nil, publication{"INDIVIDUAL", inactiveCategory, inactiveCategorySubcategory, true})
	fixture.inactiveSubcategoryProductID = createProduct("DASH-P6", true, nil, publication{"INDIVIDUAL", category, inactiveSubcategory, true})
	fixture.twoAudienceProductID = createProduct("DASH-P7", true, &equal, individual(true), company(true))
	_ = createProduct("DASH-P8", true, nil, individual(false), company(false))

	insertPromotion := func(productID int64, audience string, active bool, startsAt, endsAt *time.Time) {
		if _, err := pool.Exec(ctx, `INSERT INTO catalog_product_promotions(publication_id,promotional_price_cents,active,starts_at,ends_at)
SELECT id,900,$3,$4,$5 FROM catalog_product_publications WHERE product_id=$1 AND customer_type=$2`, productID, audience, active, startsAt, endsAt); err != nil {
			t.Fatal(err)
		}
	}
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	insertPromotion(p1, "INDIVIDUAL", true, nil, nil)
	insertPromotion(fixture.legacyInactiveVisibleProductID, "INDIVIDUAL", true, &future, nil)
	insertPromotion(p3, "COMPANY", true, nil, nil)
	insertPromotion(p4, "INDIVIDUAL", true, nil, &past)
	insertPromotion(fixture.inactiveCategoryProductID, "INDIVIDUAL", false, nil, nil)
	insertPromotion(fixture.inactiveSubcategoryProductID, "INDIVIDUAL", true, &past, nil)
	insertPromotion(fixture.twoAudienceProductID, "INDIVIDUAL", true, nil, &future)

	insertOrder := func(number, status string) {
		if _, err := pool.Exec(ctx, `INSERT INTO orders(order_number,customer_user_id,created_by_user_id,status,payment_mode,
planned_delivery_date,delivery_address,delivery_postal_code,delivery_locality,delivery_country,
idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,cash_rounding_cents,
total_ttc_cents,total_ttc_rounding_policy,customer_type,customer_name)
VALUES($1,$2,$2,$3,'DELIVERY',CURRENT_DATE,'Test','1000','Lausanne','CH',$1,decode(repeat('ab',32),'hex'),0,0,0,0,0,'CENT','INDIVIDUAL','Dashboard Fixture')`,
			number, secondActiveUserID, status); err != nil {
			t.Fatal(err)
		}
	}
	insertOrder("FS-20261007-DASH01", "PENDING")
	insertOrder("FS-20261007-DASH02", "VALIDATED")
	return fixture
}

type dashboardScanner interface{ Scan(...any) error }

func mustDashboardScan(t *testing.T, row dashboardScanner, destination ...any) {
	t.Helper()
	if err := row.Scan(destination...); err != nil {
		t.Fatal(err)
	}
}

func containsCriticalProduct(items []CriticalStockProduct, productID int64) bool {
	return occurrences(items, productID) > 0
}

func occurrences(items []CriticalStockProduct, productID int64) int {
	count := 0
	for _, item := range items {
		if item.ID == productID {
			count++
		}
	}
	return count
}
