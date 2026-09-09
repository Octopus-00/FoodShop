package orders

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type storedShopRange struct {
	day        int16
	start, end string
}

func TestCheckoutServicePostgreSQLCompanyShopSchedule(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	tx, err := fixture.customers.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	store := &TransactionStore{db: tx}
	replaceShopRangesInTransaction(t, tx, targetCompanyShopRanges())

	location := mustDeliveryLocation(t, "Europe/Zurich")
	monday := time.Date(2026, 9, 7, 0, 0, 0, 0, location)
	numbers := &integrationCheckoutNumbers{}
	checkout := func(identity CheckoutIdentity, companyID *int64, quantity, key string, now time.Time) (OrderDetail, error) {
		service := newCheckoutService(fixedCheckoutTransactionRunner{store: store}, numbers, func() time.Time { return now })
		return service.Checkout(ctx, identity, CheckoutRequest{IdempotencyKey: key, CompanyID: companyID,
			Items: []CheckoutItemRequest{{ProductID: fixture.catalog.productID, Quantity: quantity}}})
	}
	orderCount := func(ownerID int64, key string) int {
		var count int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE customer_user_id=$1 AND idempotency_key=$2`, ownerID, key).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	companyKey := fixture.key("schedule-company-open")
	company, err := checkout(fixture.companyIdentity(), nil, "1.000", companyKey, monday.Add(9*time.Hour))
	if err != nil || company.Order.PlannedDeliveryDate.Format("2006-01-02") != "2026-09-08" {
		t.Fatalf("Company ouverte=%+v err=%v", company, err)
	}

	closedKey := fixture.key("schedule-company-closed")
	_, err = checkout(fixture.companyIdentity(), nil, "1.000", closedKey, monday.Add(11*time.Hour+30*time.Minute))
	if !errors.Is(err, ErrCompanyShopClosed) || orderCount(fixture.customers.mainID, closedKey) != 0 {
		t.Fatalf("Company fermée err=%v orders=%d", err, orderCount(fixture.customers.mainID, closedKey))
	}

	employee, err := checkout(fixture.employeeIdentity(), &fixture.customers.companyID, "1.000",
		fixture.key("schedule-employee-open"), monday.Add(18*time.Hour+30*time.Minute))
	if err != nil || employee.Order.CreatedByUserID != fixture.customers.employeeID {
		t.Fatalf("Employee ouvert=%+v err=%v", employee, err)
	}
	employeeClosedKey := fixture.key("schedule-employee-closed")
	_, err = checkout(fixture.employeeIdentity(), &fixture.customers.companyID, "1.000",
		employeeClosedKey, monday.Add(16*time.Hour))
	if !errors.Is(err, ErrCompanyShopClosed) || orderCount(fixture.customers.mainID, employeeClosedKey) != 0 {
		t.Fatalf("Employee fermé err=%v orders=%d", err, orderCount(fixture.customers.mainID, employeeClosedKey))
	}

	// Un replay et un conflit idempotent restent autoritaires après la fermeture.
	replayed, err := checkout(fixture.companyIdentity(), nil, "1.000", companyKey, monday.Add(16*time.Hour))
	if err != nil || replayed.Order.ID != company.Order.ID {
		t.Fatalf("replay hors horaires=%+v err=%v", replayed, err)
	}
	_, err = checkout(fixture.companyIdentity(), nil, "2.000", companyKey, monday.Add(16*time.Hour))
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflit hors horaires=%v", err)
	}
	assertOrderPersistenceCountsInTransaction(t, tx, company.Order.ID, 1, 1, 1)

	// Le calendrier Company est fermé à 11:30, mais Individual reste disponible.
	individual, err := checkout(fixture.individualIdentity(), nil, "5.000", fixture.key("schedule-individual"), monday.Add(11*time.Hour+30*time.Minute))
	if err != nil || individual.Order.CompanyID != nil || individual.Order.PlannedDeliveryDate.Format("2006-01-02") != "2026-09-08" {
		t.Fatalf("Individual pendant fermeture=%+v err=%v", individual, err)
	}

	// Une semaine vide est valide et ferme seulement les créations Company.
	replaceShopRangesInTransaction(t, tx, nil)
	for _, test := range []struct {
		name      string
		identity  CheckoutIdentity
		companyID *int64
		ownerID   int64
	}{
		{"company", fixture.companyIdentity(), nil, fixture.customers.mainID},
		{"employee", fixture.employeeIdentity(), &fixture.customers.companyID, fixture.customers.mainID},
	} {
		key := fixture.key("closed-week-" + test.name)
		_, err = checkout(test.identity, test.companyID, "1.000", key, monday.Add(9*time.Hour))
		if !errors.Is(err, ErrCompanyShopClosed) || orderCount(test.ownerID, key) != 0 {
			t.Fatalf("semaine fermée %s err=%v", test.name, err)
		}
	}
	if _, err = checkout(fixture.individualIdentity(), nil, "5.000", fixture.key("closed-week-individual"), monday.Add(9*time.Hour)); err != nil {
		t.Fatalf("Individual semaine Company fermée: %v", err)
	}
}

// B1 administre les exceptions datées sans les rendre encore autoritaires
// dans Checkout. Ce test empêche une bascule partielle avant l'étape B2.
func TestCheckoutIgnoresCompanyShopDateExceptionsUntilB2(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	tx, err := fixture.customers.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	store := &TransactionStore{db: tx}
	location := mustDeliveryLocation(t, "Europe/Zurich")
	monday := time.Date(2092, 12, 22, 9, 0, 0, 0, location)

	// Une exception fermée ne ferme pas encore une plage hebdomadaire ouverte.
	replaceShopRangesInTransaction(t, tx, []storedShopRange{{day: 1, start: "08:00", end: "17:00"}})
	if _, err = tx.Exec(ctx, `INSERT INTO company_shop_date_exceptions(exception_date,reason) VALUES($1,'49B5-B5-B1 no effect')`, monday.Format("2006-01-02")); err != nil {
		t.Fatal(err)
	}
	service := newCheckoutService(fixedCheckoutTransactionRunner{store: store}, &integrationCheckoutNumbers{}, func() time.Time { return monday })
	if _, err = service.Checkout(ctx, fixture.companyIdentity(), CheckoutRequest{IdempotencyKey: fixture.key("shop-exception-closed-no-effect"), Items: []CheckoutItemRequest{{ProductID: fixture.catalog.productID, Quantity: "1.000"}}}); err != nil {
		t.Fatalf("exception fermée appliquée prématurément: %v", err)
	}

	// Une plage exceptionnelle ne rouvre pas encore un planning hebdomadaire fermé.
	if _, err = tx.Exec(ctx, `DELETE FROM company_shop_date_exceptions WHERE exception_date=$1`, monday.Format("2006-01-02")); err != nil {
		t.Fatal(err)
	}
	var exceptionID int64
	if err = tx.QueryRow(ctx, `INSERT INTO company_shop_date_exceptions(exception_date,reason) VALUES($1,'49B5-B5-B1 no effect') RETURNING id`, monday.Format("2006-01-02")).Scan(&exceptionID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO company_shop_date_exception_ranges(exception_id,open_time,close_time) VALUES($1,'08:00','17:00')`, exceptionID); err != nil {
		t.Fatal(err)
	}
	replaceShopRangesInTransaction(t, tx, nil)
	_, err = service.Checkout(ctx, fixture.companyIdentity(), CheckoutRequest{IdempotencyKey: fixture.key("shop-exception-open-no-effect"), Items: []CheckoutItemRequest{{ProductID: fixture.catalog.productID, Quantity: "1.000"}}})
	if !errors.Is(err, ErrCompanyShopClosed) {
		t.Fatalf("exception ouverte appliquée prématurément: %v", err)
	}
}

type fixedCheckoutTransactionRunner struct{ store *TransactionStore }

func (runner fixedCheckoutTransactionRunner) WithinTransaction(
	_ context.Context,
	fn func(checkoutRetryStore, checkoutCreationStore) error,
) error {
	return fn(runner.store, runner.store)
}

func replaceShopRangesInTransaction(t *testing.T, tx pgx.Tx, ranges []storedShopRange) {
	t.Helper()
	ctx := context.Background()
	if _, err := tx.Exec(ctx, `DELETE FROM store_hours`); err != nil {
		t.Fatal(err)
	}
	for _, value := range ranges {
		if _, err := tx.Exec(ctx, `INSERT INTO store_hours(day_of_week,open_time,close_time) VALUES($1,$2::time,$3::time)`, value.day, value.start, value.end); err != nil {
			t.Fatal(err)
		}
	}
}

func assertOrderPersistenceCountsInTransaction(t *testing.T, tx pgx.Tx, orderID int64, items, guards, events int) {
	t.Helper()
	for _, check := range []struct {
		table string
		want  int
	}{{"order_items", items}, {"pending_order_products", guards}, {"order_events", events}} {
		var count int
		if err := tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM `+check.table+` WHERE order_id=$1`, orderID).Scan(&count); err != nil || count != check.want {
			t.Fatalf("%s count=%d attendu=%d err=%v", check.table, count, check.want, err)
		}
	}
}

func targetCompanyShopRanges() []storedShopRange {
	result := make([]storedShopRange, 0, 19)
	for day := int16(1); day <= 5; day++ {
		result = append(result,
			storedShopRange{day, "00:00", "11:30"},
			storedShopRange{day, "12:30", "16:00"},
			storedShopRange{day, "18:30", "24:00"},
		)
	}
	result = append(result,
		storedShopRange{6, "00:00", "11:30"},
		storedShopRange{6, "12:30", "24:00"},
		storedShopRange{7, "00:00", "15:00"},
		storedShopRange{7, "17:30", "24:00"},
	)
	return result
}
