package orders

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type checkoutPostgreSQLFixture struct {
	customers customerIntegrationFixture
	catalog   catalogIntegrationFixture
	stamp     int64
}

func newCheckoutPostgreSQLFixture(t *testing.T) checkoutPostgreSQLFixture {
	t.Helper()
	fixture := checkoutPostgreSQLFixture{
		customers: newCustomerIntegrationFixture(t),
		catalog:   newCatalogIntegrationFixture(t),
		stamp:     time.Now().UnixNano(),
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = fixture.customers.pool.Exec(ctx, `DELETE FROM orders WHERE customer_user_id=ANY($1)`, []int64{
			fixture.customers.individualID,
			fixture.customers.mainID,
		})
	})
	return fixture
}

func (fixture checkoutPostgreSQLFixture) checkout(
	ctx context.Context,
	identity CheckoutIdentity,
	companyID *int64,
	productID int64,
	quantity string,
	key string,
	logicalNow time.Time,
	numbers CheckoutOrderNumberGenerator,
) (OrderDetail, error) {
	service := newCheckoutService(
		checkoutTransactorAdapter{transactor: NewTransactor(fixture.customers.pool)},
		numbers,
		func() time.Time { return logicalNow },
	)
	return service.Checkout(ctx, identity, CheckoutRequest{
		IdempotencyKey: key,
		CompanyID:      companyID,
		Items: []CheckoutItemRequest{{
			ProductID: productID,
			Quantity:  quantity,
		}},
	})
}

func (fixture checkoutPostgreSQLFixture) companyIdentity() CheckoutIdentity {
	return CheckoutIdentity{UserID: fixture.customers.mainID, Role: "USER", CustomerType: "COMPANY"}
}

func (fixture checkoutPostgreSQLFixture) employeeIdentity() CheckoutIdentity {
	return CheckoutIdentity{UserID: fixture.customers.employeeID, Role: "EMPLOYEE"}
}

func (fixture checkoutPostgreSQLFixture) individualIdentity() CheckoutIdentity {
	return CheckoutIdentity{UserID: fixture.customers.individualID, Role: "USER", CustomerType: "INDIVIDUAL"}
}

func (fixture checkoutPostgreSQLFixture) key(label string) string {
	return fmt.Sprintf("47e9-%d-%s", fixture.stamp, label)
}

func (fixture checkoutPostgreSQLFixture) orderCount(t *testing.T, ownerID int64, key string) int {
	t.Helper()
	var count int
	if err := fixture.customers.pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM orders WHERE customer_user_id=$1 AND idempotency_key=$2`, ownerID, key,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

// Les failpoints et connexions concurrentes maintiennent chaque verrou métier jusqu'au commit. Ils
// rendent observables les rollbacks et les courses impossibles à reproduire avec un repository
// fake.
func TestCheckoutServicePostgreSQLMinimumAndIndividualCalendar(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	productID := fixture.catalog.productID
	mustCustomerExec(t, fixture.customers.pool, `UPDATE product_promotions SET active=FALSE WHERE product_id=$1`, productID)
	mustCustomerExec(t, fixture.customers.pool, `UPDATE products SET price_cents=3997 WHERE id=$1`, productID)

	belowKey := fixture.key("minimum-below")
	_, err := fixture.checkout(ctx, fixture.individualIdentity(), nil, productID, "1.000", belowKey,
		time.Date(2026, 9, 6, 12, 0, 0, 0, mustZurichLocation()), &integrationCheckoutNumbers{})
	if !errors.Is(err, ErrMinimumOrderAmount) || fixture.orderCount(t, fixture.customers.individualID, belowKey) != 0 {
		t.Fatalf("minimum 3997: err=%v orders=%d", err, fixture.orderCount(t, fixture.customers.individualID, belowKey))
	}

	mustCustomerExec(t, fixture.customers.pool, `UPDATE products SET price_cents=4000 WHERE id=$1`, productID)
	calendarCases := []struct {
		label string
		now   time.Time
		want  string
	}{
		{"threshold", time.Date(2026, 9, 6, 12, 0, 0, 0, mustZurichLocation()), "2026-09-07"},
		{"month_end", time.Date(2026, 9, 30, 23, 30, 0, 0, mustZurichLocation()), "2026-10-01"},
		{"year_end", time.Date(2026, 12, 31, 23, 30, 0, 0, mustZurichLocation()), "2027-01-01"},
		{"dst", time.Date(2026, 3, 29, 1, 30, 0, 0, mustZurichLocation()), "2026-03-30"},
	}
	for _, test := range calendarCases {
		t.Run(test.label, func(t *testing.T) {
			detail, err := fixture.checkout(ctx, fixture.individualIdentity(), nil, productID, "1.000",
				fixture.key("individual-"+test.label), test.now, &integrationCheckoutNumbers{})
			if err != nil || detail.Order.PlannedDeliveryDate.Format("2006-01-02") != test.want ||
				detail.Order.TotalHT.PostgreSQLString() != "4000" || detail.Order.PaymentMode != PaymentModeDelivery ||
				detail.Order.CompanyID != nil || detail.Order.CustomerUserID != fixture.customers.individualID ||
				detail.Order.CreatedByUserID != fixture.customers.individualID {
				t.Fatalf("Individual=%+v err=%v date attendue=%s", detail, err, test.want)
			}
			assertOrderPersistenceCounts(t, fixture.customers.pool, detail.Order.ID, 1, 1, 1)
			assertNoSaleOrInvoice(t, fixture.customers.pool, detail.Order.ID, detail.Items)
		})
	}
}

func TestCheckoutServicePostgreSQLCompanyFallbackAndEmployeeLifecycle(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	pool := fixture.customers.pool
	numbers := &integrationCheckoutNumbers{}
	mainPhone := "+41000000099"
	mustCustomerExec(t, pool, `UPDATE users SET phone=$1 WHERE id=$2`, mainPhone, fixture.customers.mainID)
	mustCustomerExec(t, pool, `UPDATE companies SET email='   ',phone=' ' WHERE id=$1`, fixture.customers.companyID)

	company, err := fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.productID, "1.000",
		fixture.key("company-fallback"), time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation()), numbers)
	if err != nil {
		t.Fatal(err)
	}
	if company.Order.CustomerEmail == nil || *company.Order.CustomerEmail != fixtureEmailForMain(t, pool, fixture.customers.mainID) ||
		company.Order.CustomerPhone == nil || *company.Order.CustomerPhone != mainPhone ||
		company.Order.CustomerName == nil || *company.Order.CustomerName != "Entreprise résolution" ||
		company.Order.CustomerNumber == nil || company.Order.CompanyID == nil || *company.Order.CompanyID != fixture.customers.companyID ||
		company.Order.CustomerUserID != fixture.customers.mainID || company.Order.CreatedByUserID != fixture.customers.mainID ||
		company.Order.PaymentMode != PaymentModeInvoice || company.Order.DeliveryAddress != "Rue entreprise 2" {
		t.Fatalf("fallback/snapshots Company incorrects: %+v", company.Order)
	}
	assertNoSaleOrInvoice(t, pool, company.Order.ID, company.Items)

	employeeKey := fixture.key("employee-history")
	employee, err := fixture.checkout(ctx, fixture.employeeIdentity(), &fixture.customers.companyID, fixture.catalog.productID, "1.000",
		employeeKey, time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation()), numbers)
	if err != nil || employee.Order.CustomerUserID != fixture.customers.mainID ||
		employee.Order.CreatedByUserID != fixture.customers.employeeID || employee.Order.CompanyID == nil ||
		*employee.Order.CompanyID != fixture.customers.companyID || employee.Order.PaymentMode != PaymentModeInvoice ||
		employee.Order.CustomerName == nil || *employee.Order.CustomerName != "Entreprise résolution" ||
		employee.Order.CustomerEmail == nil || *employee.Order.CustomerEmail != fixtureEmailForMain(t, pool, fixture.customers.mainID) {
		t.Fatalf("Employee initial=%+v err=%v", employee, err)
	}
	mustCustomerExec(t, pool, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, fixture.customers.companyID, fixture.customers.employeeID)
	generationCount := numbers.sequence.Load()
	repeated, err := fixture.checkout(ctx, fixture.employeeIdentity(), &fixture.customers.companyID, fixture.catalog.productID, "1.000",
		employeeKey, time.Now(), numbers)
	if err != nil || repeated.Order.ID != employee.Order.ID || fixture.orderCount(t, fixture.customers.mainID, employeeKey) != 1 ||
		numbers.sequence.Load() != generationCount {
		t.Fatalf("historique après permission inactive=%+v err=%v", repeated, err)
	}
	assertOrderPersistenceCounts(t, pool, employee.Order.ID, 1, 1, 1)
	inactiveKey := fixture.key("employee-inactive-new")
	_, err = fixture.checkout(ctx, fixture.employeeIdentity(), &fixture.customers.companyID, fixture.catalog.productID, "1.000",
		inactiveKey, time.Now(), numbers)
	if !errors.Is(err, ErrEmployeePermissionInactive) || fixture.orderCount(t, fixture.customers.mainID, inactiveKey) != 0 {
		t.Fatalf("nouvelle création permission inactive: err=%v", err)
	}

	mustCustomerExec(t, pool, `DELETE FROM company_employee_permissions WHERE company_id=$1 AND employee_user_id=$2`, fixture.customers.companyID, fixture.customers.employeeID)
	_, err = fixture.checkout(ctx, fixture.employeeIdentity(), &fixture.customers.companyID, fixture.catalog.productID, "1.000",
		employeeKey, time.Now(), numbers)
	if !errors.Is(err, ErrEmployeePermissionNotFound) || fixture.orderCount(t, fixture.customers.mainID, employeeKey) != 1 {
		t.Fatalf("permission supprimée: err=%v orders=%d", err, fixture.orderCount(t, fixture.customers.mainID, employeeKey))
	}
}

func fixtureEmailForMain(t *testing.T, pool *pgxpool.Pool, userID int64) string {
	t.Helper()
	var email string
	if err := pool.QueryRow(context.Background(), `SELECT email FROM users WHERE id=$1`, userID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	return email
}

func TestCheckoutServicePostgreSQLCatalogPromotionAndStockMatrix(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	pool := fixture.customers.pool
	now := time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation())
	numbers := &integrationCheckoutNumbers{}

	assertFailure := func(label string, productID int64, quantity string, want error) {
		t.Helper()
		key := fixture.key(label)
		_, err := fixture.checkout(ctx, fixture.companyIdentity(), nil, productID, quantity, key, now, numbers)
		if !errors.Is(err, want) || fixture.orderCount(t, fixture.customers.mainID, key) != 0 {
			t.Fatalf("%s: err=%v attendue=%v orders=%d", label, err, want, fixture.orderCount(t, fixture.customers.mainID, key))
		}
	}
	assertFailure("product-inactive", fixture.catalog.inactiveProductID, "1.000", ErrProductInactive)
	assertFailure("stock-missing", fixture.catalog.missingStockProduct, "1.000", ErrStockNotFound)
	assertFailure("stock-zero", fixture.catalog.zeroStockProduct, "1.000", ErrInsufficientStock)
	assertFailure("stock-insufficient", fixture.catalog.productID, "6.000", ErrInsufficientStock)

	inactiveTax, err := fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.inactiveTaxProduct, "1.000",
		fixture.key("inactive-tax"), now, numbers)
	if err != nil || len(inactiveTax.Items) != 1 || inactiveTax.Items[0].VATRate.PostgreSQLString() != "2.60" {
		t.Fatalf("Tax Category inactive=%+v err=%v", inactiveTax, err)
	}

	for _, test := range []struct {
		label    string
		startsAt *time.Time
		endsAt   *time.Time
		want     UnitPriceCents
	}{
		{"active", nil, nil, 900},
		{"future", timePointer(now.Add(time.Second)), nil, 1200},
		{"expired", nil, timePointer(now.Add(-time.Second)), 1200},
		{"starts-equal", timePointer(now), timePointer(now.Add(time.Hour)), 900},
		{"ends-equal", timePointer(now.Add(-time.Hour)), timePointer(now), 1200},
	} {
		t.Run(test.label, func(t *testing.T) {
			mustCustomerExec(t, pool, `UPDATE catalog_product_promotions AS promotion
                SET active=TRUE,starts_at=$1,ends_at=$2,promotional_price_cents=900
                FROM catalog_product_publications AS publication
                WHERE promotion.publication_id=publication.id AND publication.customer_type='COMPANY' AND publication.product_id=$3`, test.startsAt, test.endsAt, fixture.catalog.productID)
			detail, err := fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.productID, "1.000",
				fixture.key("promotion-"+test.label), now, numbers)
			if err != nil || len(detail.Items) != 1 || detail.Items[0].UnitPrice != test.want {
				t.Fatalf("promotion %s=%+v err=%v prix attendu=%d", test.label, detail, err, test.want)
			}
		})
	}

	mustCustomerExec(t, pool, `UPDATE catalog_product_promotions AS promotion SET active=FALSE
        FROM catalog_product_publications AS publication
        WHERE promotion.publication_id=publication.id AND publication.customer_type='COMPANY' AND publication.product_id=$1`, fixture.catalog.productID)
	for _, test := range []struct {
		label    string
		stock    string
		quantity string
	}{
		{"stock-exact", "1.000", "1.000"},
		{"stock-greater", "1.001", "1.000"},
	} {
		t.Run(test.label, func(t *testing.T) {
			mustCustomerExec(t, pool, `UPDATE stocks SET quantity=$1 WHERE product_id=$2`, test.stock, fixture.catalog.productID)
			detail, err := fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.productID, test.quantity,
				fixture.key(test.label), now, numbers)
			if err != nil {
				t.Fatal(err)
			}
			var after string
			if err := pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.catalog.productID).Scan(&after); err != nil || after != test.stock {
				t.Fatalf("Stock modifié: avant=%s après=%s err=%v", test.stock, after, err)
			}
			assertNoSaleOrInvoice(t, pool, detail.Order.ID, detail.Items)
		})
	}
}

func timePointer(value time.Time) *time.Time { return &value }

func TestCheckoutServicePostgreSQLGuardsSnapshotsAndHistoricalState(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	pool := fixture.customers.pool
	productIDs := []int64{fixture.catalog.productID, fixture.catalog.inactiveTaxProduct}
	key := fixture.key("snapshots")
	request := CheckoutRequest{IdempotencyKey: key, Items: []CheckoutItemRequest{
		{ProductID: productIDs[1], Quantity: "1.000"},
		{ProductID: productIDs[0], Quantity: "1.000"},
	}}
	service := newCheckoutService(checkoutTransactorAdapter{transactor: NewTransactor(pool)},
		&integrationCheckoutNumbers{}, func() time.Time {
			return time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation())
		})
	original, err := service.Checkout(ctx, fixture.companyIdentity(), request)
	if err != nil || len(original.Items) != 2 {
		t.Fatalf("création multi-Products=%+v err=%v", original, err)
	}
	assertOrderPersistenceCounts(t, pool, original.Order.ID, 2, 2, 1)
	assertNoSaleOrInvoice(t, pool, original.Order.ID, original.Items)
	originalName := *original.Order.CustomerName
	originalNumber := *original.Order.CustomerNumber
	productSnapshots := map[int64]OrderItem{}
	for _, item := range original.Items {
		productSnapshots[*item.ProductID] = item
	}

	mustCustomerExec(t, pool, `UPDATE companies SET company_name='Entreprise modifiée',active=FALSE WHERE id=$1`, fixture.customers.companyID)
	mustCustomerExec(t, pool, `UPDATE users SET customer_number=$1 WHERE id=$2`, fixture.key("number-modified"), fixture.customers.mainID)
	mustCustomerExec(t, pool, `UPDATE products SET name='Produit modifié',price_cents=7777 WHERE id=$1`, fixture.catalog.productID)
	mustCustomerExec(t, pool, `UPDATE product_promotions SET promotional_price_cents=1,active=FALSE WHERE product_id=$1`, fixture.catalog.productID)

	historical, err := service.Checkout(ctx, fixture.companyIdentity(), request)
	if err != nil || historical.Order.ID != original.Order.ID || *historical.Order.CustomerName != originalName ||
		*historical.Order.CustomerNumber != originalNumber || historical.Items[0].ProductName != productSnapshots[*historical.Items[0].ProductID].ProductName ||
		historical.Items[0].UnitPrice != productSnapshots[*historical.Items[0].ProductID].UnitPrice ||
		fixture.orderCount(t, fixture.customers.mainID, key) != 1 {
		t.Fatalf("historique muté/refusé=%+v err=%v", historical, err)
	}
	newKey := fixture.key("inactive-company-new")
	_, err = fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.inactiveTaxProduct, "1.000", newKey,
		time.Now(), &integrationCheckoutNumbers{})
	if !errors.Is(err, ErrCompanyInactive) || fixture.orderCount(t, fixture.customers.mainID, newKey) != 0 {
		t.Fatalf("nouvelle Order Company inactive: err=%v", err)
	}

	mustCustomerExec(t, pool, `UPDATE orders SET status='VALIDATED' WHERE id=$1`, original.Order.ID)
	assertOrderPersistenceCounts(t, pool, original.Order.ID, 2, 0, 1)
	mustCustomerExec(t, pool, `DELETE FROM products WHERE id=$1`, fixture.catalog.productID)
	detail := readCheckoutDetail(t, pool, original.Order.ID)
	foundDeleted := false
	for _, item := range detail.Items {
		if item.ProductID == nil {
			foundDeleted = true
			if item.ProductName != productSnapshots[fixture.catalog.productID].ProductName ||
				item.UnitPrice != productSnapshots[fixture.catalog.productID].UnitPrice {
				t.Fatalf("snapshot du Product supprimé altéré: %+v", item)
			}
		}
	}
	if !foundDeleted {
		t.Fatal("order_items.product_id n'est pas devenu NULL après suppression hors PENDING")
	}
}

func readCheckoutDetail(t *testing.T, pool *pgxpool.Pool, orderID int64) OrderDetail {
	t.Helper()
	var detail OrderDetail
	err := NewTransactor(pool).WithinTransaction(context.Background(), func(store *TransactionStore) error {
		var err error
		detail, err = store.GetOrderDetail(context.Background(), orderID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return detail
}

type fixedCheckoutNumbers struct {
	mu       sync.Mutex
	numbers  []string
	instants []time.Time
}

func (generator *fixedCheckoutNumbers) Generate(instant time.Time) (string, error) {
	generator.mu.Lock()
	defer generator.mu.Unlock()
	generator.instants = append(generator.instants, instant)
	if len(generator.numbers) == 0 {
		return "", errors.New("no checkout number configured")
	}
	number := generator.numbers[0]
	generator.numbers = generator.numbers[1:]
	return number, nil
}

func TestCheckoutServicePostgreSQLOrderNumberRetries(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation())
	collisions := []string{"FS-20260907-A00001", "FS-20260907-A00002", "FS-20260907-A00003"}
	for index, number := range collisions {
		_, err := fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.productID, "1.000",
			fixture.key(fmt.Sprintf("number-seed-%d", index)), now, &fixedCheckoutNumbers{numbers: []string{number}})
		if err != nil {
			t.Fatal(err)
		}
	}

	retryKey := fixture.key("number-retry")
	retryNumbers := &fixedCheckoutNumbers{numbers: []string{collisions[0], "FS-20260907-B00001"}}
	retried, err := fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.productID, "1.000", retryKey, now, retryNumbers)
	if err != nil || retried.Order.OrderNumber != "FS-20260907-B00001" || fixture.orderCount(t, fixture.customers.mainID, retryKey) != 1 ||
		len(retryNumbers.instants) != 2 || !retryNumbers.instants[0].Equal(now) || !retryNumbers.instants[1].Equal(now) {
		t.Fatalf("retry réel=%+v err=%v instants=%v", retried, err, retryNumbers.instants)
	}
	assertOrderPersistenceCounts(t, fixture.customers.pool, retried.Order.ID, 1, 1, 1)

	exhaustedKey := fixture.key("number-exhausted")
	_, err = fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.productID, "1.000", exhaustedKey, now,
		&fixedCheckoutNumbers{numbers: append([]string(nil), collisions...)})
	if !errors.Is(err, ErrOrderNumberRetriesExhausted) || fixture.orderCount(t, fixture.customers.mainID, exhaustedKey) != 0 {
		t.Fatalf("trois collisions: err=%v orders=%d", err, fixture.orderCount(t, fixture.customers.mainID, exhaustedKey))
	}
	for _, number := range collisions {
		var count int
		if err := fixture.customers.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE order_number=$1`, number).Scan(&count); err != nil || count != 1 {
			t.Fatalf("Order de collision %s altérée: count=%d err=%v", number, count, err)
		}
	}
}

type afterFirstCheckoutAttemptRunner struct {
	base       checkoutTransactionRunner
	afterFirst func()
	calls      int
}

func (runner *afterFirstCheckoutAttemptRunner) WithinTransaction(
	ctx context.Context,
	fn func(checkoutRetryStore, checkoutCreationStore) error,
) error {
	runner.calls++
	err := runner.base.WithinTransaction(ctx, fn)
	if runner.calls == 1 {
		runner.afterFirst()
	}
	return err
}

func TestCheckoutServicePostgreSQLMatchAppearsBetweenNumberAttempts(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation())
	collision := "FS-20260907-C00001"
	if _, err := fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.productID, "1.000",
		fixture.key("match-retry-seed"), now, &fixedCheckoutNumbers{numbers: []string{collision}}); err != nil {
		t.Fatal(err)
	}
	key := fixture.key("match-retry-target")
	request := CheckoutRequest{IdempotencyKey: key, Items: []CheckoutItemRequest{{ProductID: fixture.catalog.productID, Quantity: "1.000"}}}
	var winner OrderDetail
	runner := &afterFirstCheckoutAttemptRunner{base: checkoutTransactorAdapter{transactor: NewTransactor(fixture.customers.pool)}}
	runner.afterFirst = func() {
		var winnerErr error
		winner, winnerErr = fixture.checkout(ctx, fixture.companyIdentity(), nil, fixture.catalog.productID, "1.000", key, now,
			&fixedCheckoutNumbers{numbers: []string{"FS-20260907-C00002"}})
		if winnerErr != nil {
			t.Fatalf("création concurrente contrôlée: %v", winnerErr)
		}
	}
	originalNumbers := &fixedCheckoutNumbers{numbers: []string{collision}}
	service := newCheckoutService(runner, originalNumbers, func() time.Time { return now })
	detail, err := service.Checkout(ctx, fixture.companyIdentity(), request)
	if err != nil || detail.Order.ID != winner.Order.ID || runner.calls != 2 || len(originalNumbers.instants) != 1 ||
		fixture.orderCount(t, fixture.customers.mainID, key) != 1 {
		t.Fatalf("Match entre retries=%+v winner=%+v err=%v tx=%d generations=%d", detail, winner, err, runner.calls, len(originalNumbers.instants))
	}
}

type failingItemsCheckoutStore struct{ *TransactionStore }

func (*failingItemsCheckoutStore) InsertOrderItems(context.Context, int64, []CreateOrderItemRecord) ([]OrderItem, error) {
	return nil, errors.New("injected items failure")
}

type failingDetailCheckoutStore struct{ *TransactionStore }

func (*failingDetailCheckoutStore) GetOrderDetail(context.Context, int64) (OrderDetail, error) {
	return OrderDetail{}, errors.New("injected detail failure")
}

type wrappingCheckoutRunner struct {
	transactor Transactor
	wrap       func(*TransactionStore) checkoutCreationStore
}

func (runner wrappingCheckoutRunner) WithinTransaction(
	ctx context.Context,
	fn func(checkoutRetryStore, checkoutCreationStore) error,
) error {
	return runner.transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		return fn(store, runner.wrap(store))
	})
}

func TestCheckoutServicePostgreSQLRollsBackInjectedPipelineFailures(t *testing.T) {
	for _, test := range []struct {
		name string
		wrap func(*TransactionStore) checkoutCreationStore
	}{
		{"items", func(store *TransactionStore) checkoutCreationStore { return &failingItemsCheckoutStore{store} }},
		{"detail", func(store *TransactionStore) checkoutCreationStore { return &failingDetailCheckoutStore{store} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newCheckoutPostgreSQLFixture(t)
			key := fixture.key("rollback-" + test.name)
			service := newCheckoutService(wrappingCheckoutRunner{transactor: NewTransactor(fixture.customers.pool), wrap: test.wrap},
				&integrationCheckoutNumbers{}, time.Now)
			_, err := service.Checkout(context.Background(), fixture.individualIdentity(), CheckoutRequest{
				IdempotencyKey: key,
				Items:          []CheckoutItemRequest{{ProductID: fixture.catalog.productID, Quantity: "5.000"}},
			})
			if err == nil || fixture.orderCount(t, fixture.customers.individualID, key) != 0 {
				t.Fatalf("rollback %s: err=%v orders=%d", test.name, err, fixture.orderCount(t, fixture.customers.individualID, key))
			}
			var children int
			if err := fixture.customers.pool.QueryRow(context.Background(), `SELECT
				(SELECT COUNT(*) FROM order_items WHERE order_id IN (SELECT id FROM orders WHERE idempotency_key=$1)) +
				(SELECT COUNT(*) FROM order_events WHERE order_id IN (SELECT id FROM orders WHERE idempotency_key=$1)) +
				(SELECT COUNT(*) FROM pending_order_products WHERE order_id IN (SELECT id FROM orders WHERE idempotency_key=$1))`, key).Scan(&children); err != nil || children != 0 {
				t.Fatalf("écritures enfants après rollback=%d err=%v", children, err)
			}
		})
	}
}

type pausingInsertCheckoutStore struct {
	*TransactionStore
	reached chan<- struct{}
	release <-chan struct{}
	once    *sync.Once
}

func (store *pausingInsertCheckoutStore) InsertOrder(ctx context.Context, record CreateOrderRecord) (Order, error) {
	store.once.Do(func() { close(store.reached) })
	select {
	case <-store.release:
	case <-ctx.Done():
		return Order{}, ctx.Err()
	}
	return store.TransactionStore.InsertOrder(ctx, record)
}

type pausingInsertCheckoutRunner struct {
	transactor Transactor
	reached    chan struct{}
	release    chan struct{}
	once       sync.Once
}

func (runner *pausingInsertCheckoutRunner) WithinTransaction(
	ctx context.Context,
	fn func(checkoutRetryStore, checkoutCreationStore) error,
) error {
	return runner.transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		wrapped := &pausingInsertCheckoutStore{
			TransactionStore: store,
			reached:          runner.reached,
			release:          runner.release,
			once:             &runner.once,
		}
		return fn(store, wrapped)
	})
}

func TestCheckoutServicePostgreSQLHoldsAllBusinessLocksUntilCommit(t *testing.T) {
	for _, test := range []struct {
		name       string
		employee   bool
		updateSQL  string
		updateArgs func(checkoutPostgreSQLFixture) []any
	}{
		{"product", false, `UPDATE products SET name='47E9 concurrent' WHERE id=$1`, func(f checkoutPostgreSQLFixture) []any { return []any{f.catalog.productID} }},
		{"promotion", false, `UPDATE catalog_product_promotions AS promotion SET active=FALSE
            FROM catalog_product_publications AS publication
            WHERE promotion.publication_id=publication.id AND publication.customer_type='COMPANY' AND publication.product_id=$1`, func(f checkoutPostgreSQLFixture) []any { return []any{f.catalog.productID} }},
		{"stock", false, `UPDATE stocks SET quantity=4.000 WHERE product_id=$1`, func(f checkoutPostgreSQLFixture) []any { return []any{f.catalog.productID} }},
		{"company", false, `UPDATE companies SET active=FALSE WHERE id=$1`, func(f checkoutPostgreSQLFixture) []any { return []any{f.customers.companyID} }},
		{"main_account", false, `UPDATE users SET active=FALSE WHERE id=$1`, func(f checkoutPostgreSQLFixture) []any { return []any{f.customers.mainID} }},
		{"employee_permission", true, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, func(f checkoutPostgreSQLFixture) []any {
			return []any{f.customers.companyID, f.customers.employeeID}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newCheckoutPostgreSQLFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			runner := &pausingInsertCheckoutRunner{
				transactor: NewTransactor(fixture.customers.pool),
				reached:    make(chan struct{}),
				release:    make(chan struct{}),
			}
			service := newCheckoutService(runner, &integrationCheckoutNumbers{}, func() time.Time {
				return time.Date(2026, 9, 7, 9, 0, 0, 0, mustZurichLocation())
			})
			identity := fixture.companyIdentity()
			var companyID *int64
			if test.employee {
				identity = fixture.employeeIdentity()
				companyID = &fixture.customers.companyID
			}
			checkoutDone := make(chan error, 1)
			go func() {
				_, err := service.Checkout(ctx, identity, CheckoutRequest{
					IdempotencyKey: fixture.key("lock-" + test.name),
					CompanyID:      companyID,
					Items: []CheckoutItemRequest{{
						ProductID: fixture.catalog.productID,
						Quantity:  "1.000",
					}},
				})
				checkoutDone <- err
			}()
			select {
			case <-runner.reached:
			case err := <-checkoutDone:
				t.Fatalf("Checkout terminé avant le point de contrôle: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}

			updateDone := make(chan error, 1)
			go func() {
				_, err := fixture.customers.pool.Exec(ctx, test.updateSQL, test.updateArgs(fixture)...)
				updateDone <- err
			}()
			select {
			case err := <-updateDone:
				close(runner.release)
				t.Fatalf("UPDATE %s non bloqué par Checkout: %v", test.name, err)
			case <-time.After(150 * time.Millisecond):
			}
			close(runner.release)
			if err := <-checkoutDone; err != nil {
				t.Fatal(err)
			}
			if err := <-updateDone; err != nil {
				t.Fatal(err)
			}
		})
	}
}
