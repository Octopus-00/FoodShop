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
	employeeClosed, err := checkout(fixture.employeeIdentity(), &fixture.customers.companyID, "1.000",
		employeeClosedKey, monday.Add(16*time.Hour))
	if err != nil || employeeClosed.Order.CreatedByUserID != fixture.customers.employeeID ||
		orderCount(fixture.customers.mainID, employeeClosedKey) != 1 {
		t.Fatalf("Employee 24/7=%+v err=%v orders=%d", employeeClosed, err, orderCount(fixture.customers.mainID, employeeClosedKey))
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
	companyClosedWeekKey := fixture.key("closed-week-company")
	if _, err = checkout(fixture.companyIdentity(), nil, "1.000", companyClosedWeekKey, monday.Add(9*time.Hour)); !errors.Is(err, ErrCompanyShopClosed) || orderCount(fixture.customers.mainID, companyClosedWeekKey) != 0 {
		t.Fatalf("Company semaine fermée err=%v", err)
	}
	employeeClosedWeekKey := fixture.key("closed-week-employee")
	employeeClosedWeek, err := checkout(fixture.employeeIdentity(), &fixture.customers.companyID, "1.000",
		employeeClosedWeekKey, monday.Add(9*time.Hour))
	if err != nil || employeeClosedWeek.Order.CreatedByUserID != fixture.customers.employeeID ||
		orderCount(fixture.customers.mainID, employeeClosedWeekKey) != 1 {
		t.Fatalf("Employee semaine fermée=%+v err=%v", employeeClosedWeek, err)
	}
	replayedEmployee, err := checkout(fixture.employeeIdentity(), &fixture.customers.companyID, "1.000",
		employeeClosedKey, monday.Add(9*time.Hour))
	if err != nil || replayedEmployee.Order.ID != employeeClosed.Order.ID {
		t.Fatalf("replay Employee après fermeture=%+v err=%v", replayedEmployee, err)
	}
	if _, err = checkout(fixture.individualIdentity(), nil, "5.000", fixture.key("closed-week-individual"), monday.Add(9*time.Hour)); err != nil {
		t.Fatalf("Individual semaine Company fermée: %v", err)
	}
}

func TestCheckoutAppliesCompanyShopDateExceptionPrecedence(t *testing.T) {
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
	date := monday.Format("2006-01-02")
	numbers := &integrationCheckoutNumbers{}
	checkout := func(identity CheckoutIdentity, companyID *int64, quantity, key string, now time.Time) (OrderDetail, error) {
		service := newCheckoutService(fixedCheckoutTransactionRunner{store: store}, numbers, func() time.Time { return now })
		return service.Checkout(ctx, identity, CheckoutRequest{IdempotencyKey: key, CompanyID: companyID,
			Items: []CheckoutItemRequest{{ProductID: fixture.catalog.productID, Quantity: quantity}}})
	}

	// A. Sans exception, la plage hebdomadaire ouverte reste autoritaire.
	replaceShopDateExceptionInTransaction(t, tx, date, false, nil)
	replaceShopRangesInTransaction(t, tx, []storedShopRange{{day: 1, start: "08:00", end: "17:00"}})
	if _, err = checkout(fixture.companyIdentity(), nil, "1.000", fixture.key("shop-exception-a"), monday); err != nil {
		t.Fatalf("A sans exception, semaine ouverte: %v", err)
	}

	// B. Sans exception, l'absence de plage hebdomadaire ferme le Shop.
	replaceShopRangesInTransaction(t, tx, nil)
	if _, err = checkout(fixture.companyIdentity(), nil, "1.000", fixture.key("shop-exception-b"), monday); !errors.Is(err, ErrCompanyShopClosed) {
		t.Fatalf("B sans exception, semaine fermée: %v", err)
	}

	// C. Un parent vide ferme la date et interdit tout fallback hebdomadaire.
	replaceShopRangesInTransaction(t, tx, []storedShopRange{{day: 1, start: "08:00", end: "17:00"}})
	replaceShopDateExceptionInTransaction(t, tx, date, true, nil)
	if _, err = checkout(fixture.companyIdentity(), nil, "1.000", fixture.key("shop-exception-c"), monday); !errors.Is(err, ErrCompanyShopClosed) {
		t.Fatalf("C exception fermée: %v", err)
	}
	if employee, employeeErr := checkout(fixture.employeeIdentity(), &fixture.customers.companyID, "1.000",
		fixture.key("shop-exception-c-employee"), monday); employeeErr != nil || employee.Order.CreatedByUserID != fixture.customers.employeeID {
		t.Fatalf("C exception fermée ignorée par Employee=%+v err=%v", employee, employeeErr)
	}

	// D. Une plage exceptionnelle ouvre la date même si la semaine est fermée.
	replaceShopRangesInTransaction(t, tx, nil)
	replaceShopDateExceptionInTransaction(t, tx, date, true, []storedShopRange{{start: "08:00", end: "17:00"}})
	employee, err := checkout(fixture.employeeIdentity(), &fixture.customers.companyID, "1.000", fixture.key("shop-exception-d"), monday)
	if err != nil || employee.Order.CreatedByUserID != fixture.customers.employeeID {
		t.Fatalf("D exception ouverte Employee=%+v err=%v", employee, err)
	}

	// E. Avec un parent, une plage hebdomadaire ne complète jamais l'exception.
	replaceShopRangesInTransaction(t, tx, []storedShopRange{{day: 1, start: "08:00", end: "17:00"}})
	replaceShopDateExceptionInTransaction(t, tx, date, true, []storedShopRange{{start: "12:00", end: "13:00"}})
	if _, err = checkout(fixture.companyIdentity(), nil, "1.000", fixture.key("shop-exception-e"), monday); !errors.Is(err, ErrCompanyShopClosed) {
		t.Fatalf("E hors plage exceptionnelle: %v", err)
	}
	if employee, employeeErr := checkout(fixture.employeeIdentity(), &fixture.customers.companyID, "1.000",
		fixture.key("shop-exception-e-employee"), monday); employeeErr != nil || employee.Order.CreatedByUserID != fixture.customers.employeeID {
		t.Fatalf("E hors plage ignoré par Employee=%+v err=%v", employee, employeeErr)
	}

	// Individual ne consulte aucun des deux calendriers Company.
	individual, err := checkout(fixture.individualIdentity(), nil, "5.000", fixture.key("shop-exception-individual"), monday)
	if err != nil || individual.Order.CompanyID != nil {
		t.Fatalf("Individual sous exception fermée=%+v err=%v", individual, err)
	}

	// Le lookup idempotent précède l'enforcement de la nouvelle fermeture.
	replaceShopDateExceptionInTransaction(t, tx, date, false, nil)
	idempotencyKey := fixture.key("shop-exception-idempotency")
	created, err := checkout(fixture.companyIdentity(), nil, "1.000", idempotencyKey, monday)
	if err != nil {
		t.Fatalf("création avant fermeture: %v", err)
	}
	replaceShopDateExceptionInTransaction(t, tx, date, true, nil)
	replayed, err := checkout(fixture.companyIdentity(), nil, "1.000", idempotencyKey, monday)
	if err != nil || replayed.Order.ID != created.Order.ID {
		t.Fatalf("replay après fermeture=%+v err=%v", replayed, err)
	}
	if _, err = checkout(fixture.companyIdentity(), nil, "2.000", idempotencyKey, monday); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflit idempotent après fermeture: %v", err)
	}
}

func TestCheckoutCompanyShopDateExceptionUsesZurichCivilDateAtMidnight(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	tx, err := fixture.customers.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	store := &TransactionStore{db: tx}
	location := mustDeliveryLocation(t, "Europe/Zurich")
	localMidnight := time.Date(2092, 12, 23, 0, 0, 0, 0, location)
	previousDate := localMidnight.AddDate(0, 0, -1).Format("2006-01-02")
	currentDate := localMidnight.Format("2006-01-02")

	// L'instant UTC appartient encore à la veille, mais la recherche doit porter
	// sur la nouvelle date Zurich. La plage 18:30–24:00 de la veille ne déborde pas.
	replaceShopRangesInTransaction(t, tx, nil)
	replaceShopDateExceptionInTransaction(t, tx, previousDate, true, []storedShopRange{{start: "18:30", end: "24:00"}})
	replaceShopDateExceptionInTransaction(t, tx, currentDate, true, nil)
	service := newCheckoutService(fixedCheckoutTransactionRunner{store: store}, &integrationCheckoutNumbers{}, func() time.Time {
		return localMidnight.UTC()
	})
	_, err = service.Checkout(ctx, fixture.companyIdentity(), CheckoutRequest{IdempotencyKey: fixture.key("shop-exception-midnight"), Items: []CheckoutItemRequest{{ProductID: fixture.catalog.productID, Quantity: "1.000"}}})
	if !errors.Is(err, ErrCompanyShopClosed) {
		t.Fatalf("minuit local doit utiliser la nouvelle date: %v", err)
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

func replaceShopDateExceptionInTransaction(t *testing.T, tx pgx.Tx, date string, present bool, ranges []storedShopRange) {
	t.Helper()
	ctx := context.Background()
	if _, err := tx.Exec(ctx, `DELETE FROM company_shop_date_exceptions WHERE exception_date=$1`, date); err != nil {
		t.Fatal(err)
	}
	if !present {
		return
	}
	var exceptionID int64
	if err := tx.QueryRow(ctx, `INSERT INTO company_shop_date_exceptions(exception_date,reason) VALUES($1,'49B5-B5-B2 checkout fixture') RETURNING id`, date).Scan(&exceptionID); err != nil {
		t.Fatal(err)
	}
	for _, value := range ranges {
		if _, err := tx.Exec(ctx, `INSERT INTO company_shop_date_exception_ranges(exception_id,open_time,close_time) VALUES($1,$2::time,$3::time)`, exceptionID, value.start, value.end); err != nil {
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
