package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/deliveryexceptions"
	apihttp "foodshop/api/internal/http"
	"foodshop/api/internal/invoices"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/storage"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type checkoutE2EFixture struct {
	pool                       *pgxpool.Pool
	router                     http.Handler
	individual, main, employee int64
	admin                      int64
	company, product           int64
	sessions                   map[int64]sessions.CreatedSession
	stamp                      int64
	validation                 *orders.AdminOrderValidationService
	pdfs                       *invoices.PDFService
	logicalNow                 time.Time
}

type checkoutE2EResponse struct {
	Order struct {
		ID              string  `json:"id"`
		CustomerUserID  string  `json:"customer_user_id"`
		CreatedByUserID string  `json:"created_by_user_id"`
		CompanyID       *string `json:"company_id"`
		PaymentMode     string  `json:"payment_mode"`
		PaymentStatus   string  `json:"payment_status"`
		Customer        struct{ Name, Email *string }
		Totals          struct {
			HTExact string `json:"total_ht_exact_cents"`
			HT      string `json:"total_ht_cents"`
			VAT     string `json:"total_vat_cents"`
			TTC     string `json:"total_ttc_cents"`
		}
	} `json:"order"`
	Items []struct {
		ProductID      *string `json:"product_id"`
		Quantity       string
		UnitPriceCents int32  `json:"unit_price_cents"`
		VATRate        string `json:"vat_rate"`
		LineExact      string `json:"line_ht_exact_cents"`
		LineTotal      string `json:"line_total_cents"`
	} `json:"items"`
	Events []struct {
		EventType string `json:"event_type"`
	} `json:"events"`
}

// Ces parcours bout en bout relient cookies, CSRF, ownership, idempotence et snapshots PostgreSQL ;
// ils vérifient le contrat public sans court-circuiter les middlewares.
func TestCheckoutHTTPPostgreSQLEndToEnd(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)

	t.Run("individual_replay_mismatch_and_persistence", func(t *testing.T) {
		key := fixture.key("individual")
		first := fixture.post(t, fixture.individual, key, fixture.body(nil, fixture.product, "1.000"))
		assertCheckoutE2ESuccess(t, first)
		if first.Order.CompanyID != nil || first.Order.CustomerUserID != idText(fixture.individual) || first.Order.CreatedByUserID != idText(fixture.individual) || first.Order.PaymentMode != "DELIVERY" {
			t.Fatalf("Individual incorrect: %+v", first.Order)
		}
		fixture.assertPersistence(t, first.Order.ID, 1, 1, 1)
		fixture.assertNoSaleInvoiceAndStock(t, first.Order.ID, "10.000")

		replay := fixture.post(t, fixture.individual, key, fixture.body(nil, fixture.product, "1.000"))
		if replay.Order.ID != first.Order.ID || replay.Order.Totals != first.Order.Totals {
			t.Fatalf("replay différent: first=%+v replay=%+v", first.Order, replay.Order)
		}
		fixture.assertPersistence(t, first.Order.ID, 1, 1, 1)

		response := fixture.rawPost(fixture.individual, key, fixture.body(nil, fixture.product, "1.001"), true, true)
		assertCheckoutE2EError(t, response, 409, "conflict")
		fixture.assertOrderCount(t, fixture.individual, key, 1)
	})

	t.Run("company", func(t *testing.T) {
		key := fixture.key("company")
		result := fixture.post(t, fixture.main, key, fixture.body(nil, fixture.product, "1.000"))
		assertCheckoutE2ESuccess(t, result)
		if result.Order.CompanyID == nil || *result.Order.CompanyID != idText(fixture.company) || result.Order.CustomerUserID != idText(fixture.main) || result.Order.CreatedByUserID != idText(fixture.main) || result.Order.PaymentMode != "INVOICE" {
			t.Fatalf("Company incorrect: %+v", result.Order)
		}
		fixture.assertDatePersisted(t, result.Order.ID, "2026-09-08")

		openInstant := fixture.logicalNow
		fixture.logicalNow = time.Date(2026, 9, 7, 17, 0, 0, 0, openInstant.Location())
		defer func() { fixture.logicalNow = openInstant }()
		assertCheckoutE2EError(t, fixture.rawPost(fixture.main, fixture.key("company-closed"), fixture.body(nil, fixture.product, "1.000"), true, true), 409, "company_shop_closed")
		replay := fixture.post(t, fixture.main, key, fixture.body(nil, fixture.product, "1.000"))
		if replay.Order.ID != result.Order.ID {
			t.Fatal("replay idempotent refusé après fermeture du Shop")
		}
		assertCheckoutE2EError(t, fixture.rawPost(fixture.main, key, fixture.body(nil, fixture.product, "2.000"), true, true), 409, "conflict")
	})

	t.Run("admin_delivery_exception_controls_new_company_checkout", func(t *testing.T) {
		originalNow := fixture.logicalNow
		location := originalNow.Location()
		monday := nextHTTPWeekday(time.Date(2196, 1, 1, 9, 0, 0, 0, location), time.Monday)
		for {
			var collisions int
			fixture.scan(t, `SELECT COUNT(*) FROM delivery_date_exceptions WHERE exception_date BETWEEN $1 AND $2`, &collisions, monday, monday.AddDate(0, 0, 2))
			if collisions == 0 {
				break
			}
			monday = monday.AddDate(0, 0, 7)
		}
		fixture.logicalNow = monday
		reason := fmt.Sprintf("49B5-B4-B2 HTTP %d", fixture.stamp)
		defer func() {
			fixture.logicalNow = originalNow
			fixture.exec(t, `DELETE FROM delivery_date_exceptions WHERE reason=$1`, reason)
		}()

		postException := func(date time.Time, available bool) {
			body := fmt.Sprintf(`{"exception_date":%q,"available":%t,"reason":%q}`, date.Format("2006-01-02"), available, reason)
			request := httptest.NewRequest(http.MethodPost, "/admin/settings/delivery-exceptions", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-CSRF-Token", fixture.sessions[fixture.admin].CSRFToken)
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: fixture.sessions[fixture.admin].Token})
			response := httptest.NewRecorder()
			fixture.router.ServeHTTP(response, request)
			if response.Code != http.StatusCreated {
				t.Fatalf("POST exception=%d %s", response.Code, response.Body.String())
			}
		}
		postException(monday.AddDate(0, 0, 1), false)
		postException(monday.AddDate(0, 0, 2), true)

		result := fixture.post(t, fixture.main, fixture.key("delivery-exception"), fixture.body(nil, fixture.product, "1.000"))
		fixture.assertDatePersisted(t, result.Order.ID, monday.AddDate(0, 0, 2).Format("2006-01-02"))
	})

	t.Run("employee_and_permission_lifecycle", func(t *testing.T) {
		key := fixture.key("employee")
		result := fixture.post(t, fixture.employee, key, fixture.body(&fixture.company, fixture.product, "1.000"))
		assertCheckoutE2ESuccess(t, result)
		if result.Order.CustomerUserID != idText(fixture.main) || result.Order.CreatedByUserID != idText(fixture.employee) || result.Order.CompanyID == nil || *result.Order.CompanyID != idText(fixture.company) || result.Order.PaymentMode != "INVOICE" {
			t.Fatalf("Employee incorrect: %+v", result.Order)
		}
		if result.Order.Customer.Name == nil || strings.Contains(*result.Order.Customer.Name, "Employee") {
			t.Fatal("snapshot commercial contaminé par Employee")
		}
		openInstant := fixture.logicalNow
		fixture.logicalNow = time.Date(2026, 9, 7, 17, 0, 0, 0, openInstant.Location())
		afterHours := fixture.post(t, fixture.employee, fixture.key("employee-closed"), fixture.body(&fixture.company, fixture.product, "1.000"))
		assertCheckoutE2ESuccess(t, afterHours)
		if afterHours.Order.CreatedByUserID != idText(fixture.employee) {
			t.Fatalf("Employee 24/7 incorrect: %+v", afterHours.Order)
		}
		fixture.assertDatePersisted(t, afterHours.Order.ID, "2026-09-10")
		fixture.logicalNow = openInstant
		fixture.exec(t, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, fixture.company, fixture.employee)
		fixture.logicalNow = time.Date(2026, 9, 7, 17, 0, 0, 0, openInstant.Location())
		defer func() { fixture.logicalNow = openInstant }()
		replay := fixture.post(t, fixture.employee, key, fixture.body(&fixture.company, fixture.product, "1.000"))
		if replay.Order.ID != result.Order.ID {
			t.Fatal("replay historique refusé après désactivation permission")
		}
		denied := fixture.rawPost(fixture.employee, fixture.key("employee-new"), fixture.body(&fixture.company, fixture.product, "1.000"), true, true)
		assertCheckoutE2EError(t, denied, 403, "forbidden")
		fixture.exec(t, `DELETE FROM company_employee_permissions WHERE company_id=$1 AND employee_user_id=$2`, fixture.company, fixture.employee)
		deleted := fixture.rawPost(fixture.employee, key, fixture.body(&fixture.company, fixture.product, "1.000"), true, true)
		assertCheckoutE2EError(t, deleted, 403, "forbidden")
	})

	t.Run("protocol_auth_csrf_and_admin_leave_no_order", func(t *testing.T) {
		before := fixture.totalOrders(t)
		cases := []struct {
			name, key, body, contentType string
			user                         int64
			cookie, csrf                 bool
			status                       int
			code                         string
		}{
			{"no_session", "key", `{`, "application/json", fixture.individual, false, false, 401, "unauthorized"},
			{"no_csrf", "key", fixture.body(nil, fixture.product, "1"), "application/json", fixture.individual, true, false, 403, "csrf_invalid"},
			{"admin", "key", fixture.body(nil, fixture.product, "1"), "application/json", fixture.admin, true, true, 403, "forbidden"},
			{"missing_key", "", fixture.body(nil, fixture.product, "1"), "application/json", fixture.individual, true, true, 400, "invalid_request"},
			{"key_with_outer_space", " key", fixture.body(nil, fixture.product, "1"), "application/json", fixture.individual, true, true, 400, "invalid_request"},
			{"key_too_long", strings.Repeat("k", 129), fixture.body(nil, fixture.product, "1"), "application/json", fixture.individual, true, true, 400, "invalid_request"},
			{"numeric_quantity", "key", `{"items":[{"product_id":"1","quantity":1.5}]}`, "application/json", fixture.individual, true, true, 400, "invalid_request"},
			{"duplicate", "key", `{"items":[],"items":[]}`, "application/json", fixture.individual, true, true, 400, "invalid_request"},
			{"case", "key", `{"Items":[]}`, "application/json", fixture.individual, true, true, 400, "invalid_request"},
			{"too_large", "key", `{}` + strings.Repeat(" ", 16*1024), "application/json", fixture.individual, true, true, 413, "payload_too_large"},
			{"media", "key", `{}`, "text/plain", fixture.individual, true, true, 415, "unsupported_media_type"},
		}
		for _, test := range cases {
			t.Run(test.name, func(t *testing.T) {
				response := fixture.rawPostWithType(test.user, test.key, test.body, test.contentType, test.cookie, test.csrf)
				assertCheckoutE2EError(t, response, test.status, test.code)
			})
		}
		request := httptest.NewRequest(http.MethodPost, "/orders/checkout", strings.NewReader(fixture.body(nil, fixture.product, "1")))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", "key")
		request.Header.Set("X-CSRF-Token", "jeton-csrf-fictif-invalide")
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: fixture.sessions[fixture.individual].Token})
		invalidCSRF := httptest.NewRecorder()
		fixture.router.ServeHTTP(invalidCSRF, request)
		assertCheckoutE2EError(t, invalidCSRF, 403, "csrf_invalid")

		request = httptest.NewRequest(http.MethodPost, "/orders/checkout", strings.NewReader(fixture.body(nil, fixture.product, "1")))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Add("Idempotency-Key", "first")
		request.Header.Add("Idempotency-Key", "second")
		request.Header.Set("X-CSRF-Token", fixture.sessions[fixture.individual].CSRFToken)
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: fixture.sessions[fixture.individual].Token})
		duplicateKey := httptest.NewRecorder()
		fixture.router.ServeHTTP(duplicateKey, request)
		assertCheckoutE2EError(t, duplicateKey, 400, "invalid_request")
		if fixture.totalOrders(t) != before {
			t.Fatal("un refus protocolaire a créé une commande")
		}
	})

	t.Run("minimum_stock_product_and_inactive_tax", func(t *testing.T) {
		fixture.exec(t, `UPDATE products SET price_cents=3997 WHERE id=$1`, fixture.product)
		assertCheckoutE2EError(t, fixture.rawPost(fixture.individual, fixture.key("below"), fixture.body(nil, fixture.product, "1"), true, true), 422, "unprocessable_order")
		fixture.exec(t, `UPDATE products SET price_cents=4000 WHERE id=$1`, fixture.product)
		assertCheckoutE2ESuccess(t, fixture.post(t, fixture.individual, fixture.key("threshold"), fixture.body(nil, fixture.product, "1")))
		assertCheckoutE2EError(t, fixture.rawPost(fixture.main, fixture.key("missing-product"), fixture.body(nil, 9223372036854775807, "1"), true, true), 404, "not_found")
		assertCheckoutE2EError(t, fixture.rawPost(fixture.main, fixture.key("stock"), fixture.body(nil, fixture.product, "11"), true, true), 409, "conflict")
		fixture.exec(t, `UPDATE products SET active=FALSE WHERE id=$1`, fixture.product)
		fixture.exec(t, `UPDATE catalog_product_publications SET active=FALSE WHERE product_id=$1 AND customer_type='COMPANY'`, fixture.product)
		assertCheckoutE2EError(t, fixture.rawPost(fixture.main, fixture.key("inactive"), fixture.body(nil, fixture.product, "1"), true, true), 409, "conflict")
		fixture.exec(t, `UPDATE products SET active=TRUE WHERE id=$1`, fixture.product)
		fixture.exec(t, `UPDATE catalog_product_publications SET active=TRUE WHERE product_id=$1 AND customer_type='COMPANY'`, fixture.product)
		fixture.exec(t, `UPDATE tax_categories SET active=FALSE WHERE id=(SELECT tax_category_id FROM products WHERE id=$1)`, fixture.product)
		assertCheckoutE2ESuccess(t, fixture.post(t, fixture.main, fixture.key("inactive-tax"), fixture.body(nil, fixture.product, "1")))
	})

	t.Run("concurrent_same_and_different_hash", func(t *testing.T) {
		run := func(key string, quantities [2]string) [2]*httptest.ResponseRecorder {
			var responses [2]*httptest.ResponseRecorder
			var wait sync.WaitGroup
			wait.Add(2)
			for index := range responses {
				index := index
				go func() {
					defer wait.Done()
					responses[index] = fixture.rawPost(fixture.main, key, fixture.body(nil, fixture.product, quantities[index]), true, true)
				}()
			}
			wait.Wait()
			return responses
		}
		sameKey := fixture.key("race-same")
		same := run(sameKey, [2]string{"1.000", "1.000"})
		first, second := decodeCheckoutE2ESuccess(t, same[0]), decodeCheckoutE2ESuccess(t, same[1])
		if first.Order.ID != second.Order.ID {
			t.Fatal("course même hash a créé deux résultats")
		}
		fixture.assertOrderCount(t, fixture.main, sameKey, 1)

		differentKey := fixture.key("race-different")
		different := run(differentKey, [2]string{"1.000", "2.000"})
		statuses := map[int]int{different[0].Code: 1, different[1].Code: 1}
		if statuses[200] != 1 || statuses[409] != 1 {
			t.Fatalf("statuts concurrence différente: %d/%d", different[0].Code, different[1].Code)
		}
		fixture.assertOrderCount(t, fixture.main, differentKey, 1)
	})
}

func newCheckoutE2EFixture(t *testing.T) *checkoutE2EFixture {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement configuration test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "http", "../../migrations")
	cfg.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	location, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatal(err)
	}
	fixture := &checkoutE2EFixture{
		pool: pool, stamp: time.Now().UnixNano(), sessions: make(map[int64]sessions.CreatedSession),
		logicalNow: time.Date(2026, 9, 7, 9, 0, 0, 0, location),
	}
	insertUser := func(label, customerType, role, first, last string, address bool) int64 {
		var id int64
		var street, postal, locality, country *string
		if address {
			a, p, l, c := "Rue de l'été \"1\" </script>\n", "1000", "Lausanne", "CH"
			street, postal, locality, country = &a, &p, &l, &c
		}
		err := pool.QueryRow(context.Background(), `INSERT INTO users
(customer_number,email,password_hash,first_name,last_name,customer_type,role,address,postal_code,locality,country,active)
VALUES($1,$2,'fixture-not-a-password',$3,$4,$5,$6,$7,$8,$9,$10,TRUE) RETURNING id`,
			fmt.Sprintf("47F7-%d-%s", fixture.stamp, label), fmt.Sprintf("47f7-%d-%s@example.invalid", fixture.stamp, label),
			first, last, customerType, role, street, postal, locality, country).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	fixture.individual = insertUser("individual", "INDIVIDUAL", "USER", "Élodie", "d'Exemple", true)
	fixture.main = insertUser("main", "COMPANY", "USER", "Main", "Account", false)
	fixture.employee = insertUser("employee", "INDIVIDUAL", "EMPLOYEE", "Employee", "Secret", false)
	fixture.admin = insertUser("admin", "INDIVIDUAL", "ADMIN", "Admin", "Secret", false)
	if err := pool.QueryRow(context.Background(), `INSERT INTO companies(company_name,address,postal_code,locality,country,email,active,main_account_user_id)
VALUES($1,'Rue Société 2','2000','Neuchâtel','CH',$2,TRUE,$3) RETURNING id`,
		"Société d'\"été\" </script>", fmt.Sprintf("company-%d@example.invalid", fixture.stamp), fixture.main).Scan(&fixture.company); err != nil {
		t.Fatal(err)
	}
	fixture.exec(t, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES($1,$2,TRUE)`, fixture.company, fixture.employee)
	var category, subcategory, companyCategory, companySubcategory, tax int64
	fixture.scan(t, `INSERT INTO categories(name) VALUES($1) RETURNING id`, &category, fmt.Sprintf("47F7 category %d", fixture.stamp))
	fixture.scan(t, `INSERT INTO subcategories(category_id,name) VALUES($1,$2) RETURNING id`, &subcategory, category, fmt.Sprintf("47F7 subcategory %d", fixture.stamp))
	fixture.scan(t, `INSERT INTO categories(customer_type,name) VALUES('COMPANY',$1) RETURNING id`, &companyCategory, fmt.Sprintf("47F7 company category %d", fixture.stamp))
	fixture.scan(t, `INSERT INTO subcategories(customer_type,category_id,name) VALUES('COMPANY',$1,$2) RETURNING id`, &companySubcategory, companyCategory, fmt.Sprintf("47F7 company subcategory %d", fixture.stamp))
	fixture.scan(t, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, &tax, fmt.Sprintf("47F7 tax %d", fixture.stamp))
	fixture.scan(t, `INSERT INTO products(reference,name,detail,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active,origin)
VALUES($1,$2,$3,$4,$5,4000,'PIECE',$6,0,TRUE,'Suisse') RETURNING id`, &fixture.product,
		fmt.Sprintf("47F7-%d", fixture.stamp), "Produit été </script>", "Détail \"exact\"", category, subcategory, tax)
	fixture.exec(t, `INSERT INTO catalog_product_publications
        (product_id,customer_type,category_id,subcategory_id,price_cents,active)
        VALUES($1,'COMPANY',$2,$3,4000,TRUE)`, fixture.product, companyCategory, companySubcategory)
	fixture.exec(t, `INSERT INTO stocks(product_id,quantity) VALUES($1,10.000)`, fixture.product)
	sessionService := sessions.NewService(sessions.NewRepository(pool), nil, nil)
	for _, userID := range []int64{fixture.individual, fixture.main, fixture.employee, fixture.admin} {
		created, err := sessionService.Create(context.Background(), userID)
		if err != nil {
			t.Fatal(err)
		}
		fixture.sessions[userID] = created
	}
	generator, err := orders.NewOrderNumberGenerator()
	if err != nil {
		t.Fatal(err)
	}
	imageStore, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal("initialisation stockage logo impossible")
	}
	orderTransactor := orders.NewTransactor(pool)
	invoiceReader := invoices.NewReader(pool)
	documentStore, err := storage.NewLocalDocumentStore(t.TempDir())
	if err != nil {
		t.Fatal("initialisation stockage PDF impossible")
	}
	fixture.pdfs = invoices.NewPDFService(invoiceReader, invoices.NewPDFRepository(pool), invoices.NewPDFRenderer(imageStore), documentStore)
	fixture.validation = orders.NewAdminOrderValidationService(orderTransactor, invoices.NewIssuer(invoices.NewNumberGenerator(), imageStore))
	orderHandler := orders.NewAdminHandler(
		orders.NewCheckoutServiceWithClock(orderTransactor, generator, func() time.Time { return fixture.logicalNow }),
		orders.NewAdminOrderRepository(pool),
		fixture.validation,
	).WithAdminOrderEditor(orders.NewAdminOrderEditService(orderTransactor)).
		WithClientOrders(orders.NewClientOrderService(orders.NewClientOrderRepository(pool))).
		WithAdminOrderPayment(orders.NewAdminOrderPaymentService(orderTransactor)).
		WithAdminOrderPreparation(orders.NewAdminOrderPreparationService(orderTransactor)).
		WithAdminOrderDelivery(orders.NewAdminOrderDeliveryService(orderTransactor)).
		WithAdminOrderDelivered(orders.NewAdminOrderDeliveredService(orderTransactor)).
		WithAdminOrderCancellation(orders.NewAdminOrderCancellationService(orderTransactor))
	cookie := auth.CookieConfig{LocalHTTP: true}
	fixture.router = apihttp.NewRouter(auth.NewHandler(nil, sessionService, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		products.NewHandler(nil), promotions.NewHandler(nil), orderHandler,
		auth.RequireAuthentication(sessionService, cookie), auth.RequireMutationAuthentication(sessionService, cookie),
		apihttp.AdminHandlers{Invoices: invoices.NewHandler(invoiceReader, imageStore).WithPDFService(fixture.pdfs),
			ClientInvoices:     invoices.NewClientHandler(invoices.NewClientReader(pool), imageStore).WithPDFService(fixture.pdfs),
			DeliveryExceptions: deliveryexceptions.NewHandler(deliveryexceptions.NewService(deliveryexceptions.NewRepository(pool)))})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cleanup := func(query string, arguments ...any) {
			t.Helper()
			if _, err := pool.Exec(ctx, query, arguments...); err != nil {
				t.Errorf("checkout E2E cleanup: %v", err)
			}
		}
		cleanup(`DELETE FROM stock_movements WHERE order_item_id IN (SELECT oi.id FROM order_items oi JOIN orders o ON o.id=oi.order_id WHERE o.idempotency_key LIKE $1)`, fmt.Sprintf("47F7-%d-%%", fixture.stamp))
		cleanup(`DELETE FROM packaging_movements WHERE order_id IN (SELECT id FROM orders WHERE idempotency_key LIKE $1)`, fmt.Sprintf("47F7-%d-%%", fixture.stamp))
		cleanup(`DELETE FROM invoice_packaging_lines WHERE invoice_id IN (SELECT i.id FROM invoices i JOIN orders o ON o.id=i.order_id WHERE o.idempotency_key LIKE $1)`, fmt.Sprintf("47F7-%d-%%", fixture.stamp))
		cleanup(`DELETE FROM invoices WHERE order_id IN (SELECT id FROM orders WHERE idempotency_key LIKE $1)`, fmt.Sprintf("47F7-%d-%%", fixture.stamp))
		cleanup(`DELETE FROM orders WHERE idempotency_key LIKE $1`, fmt.Sprintf("47F7-%d-%%", fixture.stamp))
		cleanup(`DELETE FROM sessions WHERE user_id=ANY($1::bigint[])`, []int64{fixture.individual, fixture.main, fixture.employee, fixture.admin})
		cleanup(`DELETE FROM company_employee_permissions WHERE company_id=$1 AND employee_user_id=$2`, fixture.company, fixture.employee)
		cleanup(`DELETE FROM products WHERE id=$1`, fixture.product)
		cleanup(`DELETE FROM subcategories WHERE id=$1`, subcategory)
		cleanup(`DELETE FROM subcategories WHERE id=$1`, companySubcategory)
		cleanup(`DELETE FROM categories WHERE id=$1`, category)
		cleanup(`DELETE FROM categories WHERE id=$1`, companyCategory)
		cleanup(`DELETE FROM tax_categories WHERE id=$1`, tax)
		cleanup(`DELETE FROM companies WHERE id=$1`, fixture.company)
		cleanup(`DELETE FROM users WHERE id=ANY($1::bigint[])`, []int64{fixture.individual, fixture.main, fixture.employee, fixture.admin})
		pool.Close()
	})
	return fixture
}

func nextHTTPWeekday(value time.Time, weekday time.Weekday) time.Time {
	for value.Weekday() != weekday {
		value = value.AddDate(0, 0, 1)
	}
	return value
}

func TestClientOrdersHTTPPostgreSQLOwnershipEndToEnd(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	individual := fixture.post(t, fixture.individual, fixture.key("history-individual"), fixture.body(nil, fixture.product, "1.000"))
	main := fixture.post(t, fixture.main, fixture.key("history-main"), fixture.body(nil, fixture.product, "1.000"))
	fixture.exec(t, `UPDATE company_employee_permissions SET active=TRUE WHERE company_id=$1 AND employee_user_id=$2`, fixture.company, fixture.employee)
	employee := fixture.post(t, fixture.employee, fixture.key("history-employee"), fixture.body(&fixture.company, fixture.product, "1.000"))
	fixture.exec(t, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, fixture.company, fixture.employee)

	individualList := fixture.get(fixture.individual, "/orders?page=1&limit=40")
	assertPlannedDeliveryDateHidden(t, individualList)
	assertClientOrderListContains(t, individualList, individual.Order.ID, true)
	assertClientOrderListContains(t, individualList, main.Order.ID, false)
	if response := fixture.get(fixture.individual, "/orders/"+individual.Order.ID); response.Code != 200 {
		t.Fatalf("own individual=%d %s", response.Code, response.Body.String())
	} else {
		assertPlannedDeliveryDateHidden(t, response)
	}
	foreign := fixture.get(fixture.individual, "/orders/"+main.Order.ID)
	absent := fixture.get(fixture.individual, "/orders/9223372036854775807")
	if foreign.Code != 404 || absent.Code != 404 || foreign.Body.String() != absent.Body.String() {
		t.Fatalf("404 equivalence foreign=%d %q absent=%d %q", foreign.Code, foreign.Body.String(), absent.Code, absent.Body.String())
	}

	companyList := fixture.get(fixture.main, "/orders")
	assertClientOrderListContains(t, companyList, main.Order.ID, true)
	assertClientOrderListContains(t, companyList, employee.Order.ID, true)
	if response := fixture.get(fixture.main, "/orders/"+employee.Order.ID); response.Code != 200 {
		t.Fatalf("company employee order=%d", response.Code)
	}

	employeeList := fixture.get(fixture.employee, "/orders")
	assertClientOrderListContains(t, employeeList, employee.Order.ID, true)
	assertClientOrderListContains(t, employeeList, main.Order.ID, false)
	if response := fixture.get(fixture.employee, "/orders/"+employee.Order.ID); response.Code != 200 {
		t.Fatalf("employee history=%d %s", response.Code, response.Body.String())
	}
	if response := fixture.get(fixture.employee, "/orders/"+main.Order.ID); response.Code != 404 {
		t.Fatalf("employee main order=%d", response.Code)
	}
	assertCheckoutE2EError(t, fixture.rawPost(fixture.employee, fixture.key("history-denied"), fixture.body(&fixture.company, fixture.product, "1.000"), true, true), 403, "forbidden")

	if response := fixture.get(fixture.admin, "/orders"); response.Code != 403 {
		t.Fatalf("admin client orders=%d", response.Code)
	}
}

func TestClientInvoicesHTTPPostgreSQLOwnershipAndArtifacts(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	individual := fixture.post(t, fixture.individual, fixture.key("invoice-individual"), fixture.body(nil, fixture.product, "1.000"))
	main := fixture.post(t, fixture.main, fixture.key("invoice-main"), fixture.body(nil, fixture.product, "1.000"))
	employee := fixture.post(t, fixture.employee, fixture.key("invoice-employee"), fixture.body(&fixture.company, fixture.product, "1.000"))
	pending := fixture.post(t, fixture.individual, fixture.key("invoice-pending"), fixture.body(nil, fixture.product, "1.000"))

	validate := func(orderID string) {
		t.Helper()
		id, err := strconv.ParseInt(orderID, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if err = fixture.validation.ValidateOrder(t.Context(), fixture.admin, id); err != nil {
			t.Fatalf("validation %s: %v", orderID, err)
		}
	}
	validate(individual.Order.ID)
	validate(main.Order.ID)
	validate(employee.Order.ID)
	fixture.exec(t, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, fixture.company, fixture.employee)

	assertInvoice := func(user int64, orderID string) *httptest.ResponseRecorder {
		t.Helper()
		response := fixture.get(user, "/orders/"+orderID+"/invoice")
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" ||
			!strings.Contains(response.Body.String(), `"invoice_number":"INV-`) || strings.Contains(response.Body.String(), "pdf_path") {
			t.Fatalf("invoice user=%d order=%s status=%d body=%s", user, orderID, response.Code, response.Body.String())
		}
		return response
	}
	assertInvoice(fixture.individual, individual.Order.ID)
	assertInvoice(fixture.main, main.Order.ID)
	companyEmployeeInvoice := assertInvoice(fixture.main, employee.Order.ID)

	foreign := fixture.get(fixture.individual, "/orders/"+employee.Order.ID+"/invoice")
	absent := fixture.get(fixture.individual, "/orders/9223372036854775807/invoice")
	ownedWithoutInvoice := fixture.get(fixture.individual, "/orders/"+pending.Order.ID+"/invoice")
	if foreign.Code != 404 || absent.Code != 404 || ownedWithoutInvoice.Code != 404 ||
		foreign.Body.String() != absent.Body.String() || foreign.Body.String() != ownedWithoutInvoice.Body.String() {
		t.Fatalf("404 non neutres foreign=%d/%q absent=%d/%q owned=%d/%q", foreign.Code, foreign.Body.String(), absent.Code, absent.Body.String(), ownedWithoutInvoice.Code, ownedWithoutInvoice.Body.String())
	}
	employeeOwn := fixture.get(fixture.employee, "/orders/"+employee.Order.ID+"/invoice")
	if employeeOwn.Code != 404 || employeeOwn.Body.String() != absent.Body.String() {
		t.Fatalf("Employee own invoice=%d/%q absent=%d/%q", employeeOwn.Code, employeeOwn.Body.String(), absent.Code, absent.Body.String())
	}
	if response := fixture.get(fixture.employee, "/orders/"+main.Order.ID+"/invoice"); response.Code != 404 {
		t.Fatalf("Employee foreign=%d", response.Code)
	}
	if response := fixture.get(fixture.main, "/orders/"+individual.Order.ID+"/invoice"); response.Code != 404 {
		t.Fatalf("Company main foreign=%d", response.Code)
	}
	if response := fixture.get(fixture.admin, "/orders/"+employee.Order.ID+"/invoice"); response.Code != 404 {
		t.Fatalf("Admin shop invoice=%d", response.Code)
	}

	if response := fixture.get(fixture.employee, "/orders/"+employee.Order.ID+"/invoice/pdf"); response.Code != 404 {
		t.Fatalf("PDF absent=%d", response.Code)
	}
	individualID, _ := strconv.ParseInt(individual.Order.ID, 10, 64)
	if _, err := fixture.pdfs.Generate(t.Context(), individualID); err != nil {
		t.Fatal(err)
	}
	pdf := fixture.get(fixture.individual, "/orders/"+individual.Order.ID+"/invoice/pdf")
	if pdf.Code != 200 || pdf.Header().Get("Content-Type") != "application/pdf" || pdf.Header().Get("ETag") == "" {
		t.Fatalf("PDF présent=%d headers=%v", pdf.Code, pdf.Header())
	}
	if response := fixture.get(fixture.employee, "/orders/"+employee.Order.ID+"/invoice/pdf"); response.Code != 404 {
		t.Fatalf("PDF Company pré-livraison devenu disponible=%d", response.Code)
	}
	logo := fixture.get(fixture.employee, "/orders/"+employee.Order.ID+"/invoice/logo")
	if logo.Code != 404 || logo.Body.String() != absent.Body.String() {
		t.Fatalf("Employee logo=%d/%q absent=%d/%q", logo.Code, logo.Body.String(), absent.Code, absent.Body.String())
	}
	if !strings.Contains(companyEmployeeInvoice.Body.String(), `"invoice_number":"INV-`) {
		t.Fatal("Company main lost access to the Employee-created invoice")
	}
}

func assertClientOrderListContains(t *testing.T, response *httptest.ResponseRecorder, id string, want bool) {
	t.Helper()
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		Total string `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range body.Items {
		if item.ID == id {
			found = true
		}
	}
	if found != want {
		t.Fatalf("id=%s found=%v want=%v body=%s", id, found, want, response.Body.String())
	}
}

func (f *checkoutE2EFixture) key(label string) string {
	return fmt.Sprintf("47F7-%d-%s", f.stamp, label)
}
func idText(id int64) string { return strconv.FormatInt(id, 10) }
func (f *checkoutE2EFixture) body(company *int64, product int64, quantity string) string {
	prefix := ""
	if company != nil {
		prefix = `"company_id":"` + idText(*company) + `",`
	}
	return `{` + prefix + `"items":[{"product_id":"` + idText(product) + `","quantity":"` + quantity + `"}]}`
}
func (f *checkoutE2EFixture) rawPost(user int64, key, body string, cookie, csrf bool) *httptest.ResponseRecorder {
	return f.rawPostWithType(user, key, body, "application/json", cookie, csrf)
}
func (f *checkoutE2EFixture) get(user int64, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: f.sessions[user].Token})
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, req)
	return recorder
}
func (f *checkoutE2EFixture) rawPostWithType(user int64, key, body, contentType string, cookie, csrf bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/orders/checkout", strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	session := f.sessions[user]
	if cookie {
		req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: session.Token})
	}
	if csrf {
		req.Header.Set("X-CSRF-Token", session.CSRFToken)
	}
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, req)
	return recorder
}
func (f *checkoutE2EFixture) post(t *testing.T, user int64, key, body string) checkoutE2EResponse {
	t.Helper()
	recorder := f.rawPost(user, key, body, true, true)
	assertPlannedDeliveryDateHidden(t, recorder)
	return decodeCheckoutE2ESuccess(t, recorder)
}

func assertPlannedDeliveryDateHidden(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if strings.Contains(recorder.Body.String(), `"planned_delivery_date"`) {
		t.Fatalf("planned delivery date leaked in client response: %s", recorder.Body.String())
	}
}
func decodeCheckoutE2ESuccess(t *testing.T, recorder *httptest.ResponseRecorder) checkoutE2EResponse {
	t.Helper()
	if recorder.Code != 200 {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response checkoutE2EResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response
}
func assertCheckoutE2ESuccess(t *testing.T, response checkoutE2EResponse) {
	t.Helper()
	if response.Order.ID == "" || response.Order.PaymentStatus != "PENDING" || len(response.Items) != 1 || len(response.Events) != 1 || response.Events[0].EventType != "CREATED" || response.Items[0].Quantity == "" || response.Items[0].VATRate != "8.10" || response.Order.Totals.HT == "" {
		t.Fatalf("réponse=%+v", response)
	}
}
func assertCheckoutE2EError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status || recorder.Header().Get("Cache-Control") != "no-store" || recorder.Header().Get("Content-Type") != "application/json" || !strings.Contains(recorder.Body.String(), `"code":"`+code+`"`) {
		t.Fatalf("status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}
func (f *checkoutE2EFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}
func (f *checkoutE2EFixture) scan(t *testing.T, sql string, destination any, args ...any) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(destination); err != nil {
		t.Fatal(err)
	}
}
func (f *checkoutE2EFixture) assertOrderCount(t *testing.T, owner int64, key string, want int) {
	t.Helper()
	var got int
	f.scan(t, `SELECT COUNT(*) FROM orders WHERE customer_user_id=$1 AND idempotency_key=$2`, &got, owner, key)
	if got != want {
		t.Fatalf("orders=%d want=%d", got, want)
	}
}
func (f *checkoutE2EFixture) totalOrders(t *testing.T) int {
	t.Helper()
	var count int
	f.scan(t, `SELECT COUNT(*) FROM orders WHERE customer_user_id=ANY($1)`, &count, []int64{f.individual, f.main})
	return count
}
func (f *checkoutE2EFixture) assertPersistence(t *testing.T, orderID string, items, guards, events int) {
	t.Helper()
	var a, b, c int
	id, _ := strconv.ParseInt(orderID, 10, 64)
	f.scan(t, `SELECT COUNT(*) FROM order_items WHERE order_id=$1`, &a, id)
	f.scan(t, `SELECT COUNT(*) FROM pending_order_products WHERE order_id=$1`, &b, id)
	f.scan(t, `SELECT COUNT(*) FROM order_events WHERE order_id=$1`, &c, id)
	if a != items || b != guards || c != events {
		t.Fatalf("items/guards/events=%d/%d/%d", a, b, c)
	}
}
func (f *checkoutE2EFixture) assertNoSaleInvoiceAndStock(t *testing.T, orderID, stock string) {
	t.Helper()
	id, _ := strconv.ParseInt(orderID, 10, 64)
	var sales, invoices int
	var quantity string
	f.scan(t, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)`, &sales, id)
	f.scan(t, `SELECT COUNT(*) FROM invoices WHERE order_id=$1`, &invoices, id)
	f.scan(t, `SELECT quantity::text FROM stocks WHERE product_id=$1`, &quantity, f.product)
	if sales != 0 || invoices != 0 || quantity != stock {
		t.Fatalf("sales=%d invoices=%d stock=%s", sales, invoices, quantity)
	}
}
func (f *checkoutE2EFixture) assertDatePersisted(t *testing.T, orderID, date string) {
	t.Helper()
	id, _ := strconv.ParseInt(orderID, 10, 64)
	var persisted string
	f.scan(t, `SELECT planned_delivery_date::text FROM orders WHERE id=$1`, &persisted, id)
	if persisted != date {
		t.Fatalf("date DB=%s want=%s", persisted, date)
	}
}
