package orders

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type integrationCheckoutNumbers struct{ sequence atomic.Uint64 }

func (generator *integrationCheckoutNumbers) Generate(instant time.Time) (string, error) {
	sequence := generator.sequence.Add(1)
	return fmt.Sprintf("FS-%s-%06d", instant.In(mustZurichLocation()).Format("20060102"), sequence%1_000_000), nil
}

func mustZurichLocation() *time.Location {
	location, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		panic(err)
	}
	return location
}

// Cette suite opt-in prouve sur PostgreSQL l'atomicité de création, le replay concurrent d'une même
// clé et le rollback complet après insertion partielle des lignes.
func TestCheckoutServicePostgreSQL(t *testing.T) {
	customers := newCustomerIntegrationFixture(t)
	catalog := newCatalogIntegrationFixture(t)
	ctx := context.Background()
	numbers := &integrationCheckoutNumbers{}
	stamp := time.Now().UnixNano()
	t.Cleanup(func() {
		_, _ = customers.pool.Exec(context.Background(), `DELETE FROM orders WHERE customer_user_id=ANY($1)`,
			[]int64{customers.individualID, customers.mainID})
	})

	checkout := func(identity CheckoutIdentity, companyID *int64, quantity, key string, now time.Time) (OrderDetail, error) {
		service := newCheckoutService(checkoutTransactorAdapter{transactor: NewTransactor(customers.pool)}, numbers, func() time.Time { return now })
		return service.Checkout(ctx, identity, CheckoutRequest{
			IdempotencyKey: key, CompanyID: companyID,
			Items: []CheckoutItemRequest{{ProductID: catalog.productID, Quantity: quantity}},
		})
	}

	individualNow := time.Date(2026, 9, 6, 12, 0, 0, 0, mustZurichLocation())
	individualKey := fmt.Sprintf("47e7-%d-individual", stamp)
	var stockBefore string
	if err := customers.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, catalog.productID).Scan(&stockBefore); err != nil {
		t.Fatal(err)
	}
	individual, err := checkout(
		CheckoutIdentity{UserID: customers.individualID, Role: "USER", CustomerType: "INDIVIDUAL"},
		nil, "5.000", individualKey, individualNow,
	)
	if err != nil {
		t.Fatal(err)
	}
	assertIntegratedCheckout(t, customers, individual, customers.individualID, customers.individualID,
		PaymentModeDelivery, "2026-09-07", 1)
	if individual.Order.CustomerName == nil || *individual.Order.CustomerName != "Test Resolution" {
		t.Fatalf("snapshot Individual incorrect: %+v", individual.Order)
	}
	var stockAfter string
	if err := customers.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, catalog.productID).Scan(&stockAfter); err != nil || stockAfter != stockBefore {
		t.Fatalf("Stock modifié par Checkout PENDING: avant=%s après=%s err=%v", stockBefore, stockAfter, err)
	}

	repeated, err := checkout(
		CheckoutIdentity{UserID: customers.individualID, Role: "USER", CustomerType: "INDIVIDUAL"},
		nil, "5.000", individualKey, individualNow.Add(time.Hour),
	)
	if err != nil || repeated.Order.ID != individual.Order.ID {
		t.Fatalf("Match idempotent réel=%+v err=%v", repeated, err)
	}
	assertOrderPersistenceCounts(t, customers.pool, individual.Order.ID, 1, 1, 1)
	_, err = checkout(
		CheckoutIdentity{UserID: customers.individualID, Role: "USER", CustomerType: "INDIVIDUAL"},
		nil, "4.000", individualKey, individualNow,
	)
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("Mismatch idempotent réel=%v", err)
	}
	var individualOrders int
	if err := customers.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE customer_user_id=$1 AND idempotency_key=$2`, customers.individualID, individualKey).Scan(&individualOrders); err != nil || individualOrders != 1 {
		t.Fatalf("Mismatch a dupliqué l'Order: count=%d err=%v", individualOrders, err)
	}

	monday := nextDeliveryWeekday(time.Date(2199, 1, 1, 9, 0, 0, 0, mustZurichLocation()), time.Monday)
	for {
		var existingExceptions int
		if err := customers.pool.QueryRow(ctx, `SELECT COUNT(*) FROM delivery_date_exceptions WHERE exception_date IN ($1,$2)`,
			monday.AddDate(0, 0, 1).Format("2006-01-02"), monday.AddDate(0, 0, 3).Format("2006-01-02")).Scan(&existingExceptions); err != nil {
			t.Fatal(err)
		}
		if existingExceptions == 0 {
			break
		}
		monday = monday.AddDate(0, 0, 7)
	}
	companyCases := []struct {
		label                string
		hour, minute, second int
		want                 string
	}{
		{"before", 9, 59, 59, monday.AddDate(0, 0, 1).Format("2006-01-02")},
		{"equal", 10, 0, 0, monday.AddDate(0, 0, 3).Format("2006-01-02")},
		{"after", 10, 0, 1, monday.AddDate(0, 0, 3).Format("2006-01-02")},
	}
	for _, test := range companyCases {
		now := time.Date(monday.Year(), monday.Month(), monday.Day(), test.hour, test.minute, test.second, 0, monday.Location())
		detail, err := checkout(companyIdentityForIntegration(customers.mainID), nil, "1.000",
			fmt.Sprintf("47e7-%d-company-%s", stamp, test.label), now)
		if err != nil {
			t.Fatal(err)
		}
		assertIntegratedCheckout(t, customers, detail, customers.mainID, customers.mainID, PaymentModeInvoice, test.want, 1)
		if detail.Order.CompanyID == nil || *detail.Order.CompanyID != customers.companyID ||
			detail.Order.CustomerName == nil || *detail.Order.CustomerName != "Entreprise résolution" {
			t.Fatalf("snapshots Company incorrects: %+v", detail.Order)
		}
	}

	closedTuesday := monday.AddDate(0, 0, 1)
	if _, err := customers.pool.Exec(ctx, `INSERT INTO delivery_date_exceptions(exception_date,available,reason)
VALUES($1,FALSE,'49B5-B4-B2 checkout fixture')`,
		closedTuesday.Format("2006-01-02")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = customers.pool.Exec(context.Background(), `DELETE FROM delivery_date_exceptions WHERE exception_date=$1 AND reason='49B5-B4-B2 checkout fixture'`, closedTuesday.Format("2006-01-02"))
	})
	withException, err := checkout(companyIdentityForIntegration(customers.mainID), nil, "1.000",
		fmt.Sprintf("47e7-%d-company-exception", stamp), monday)
	if err != nil || withException.Order.PlannedDeliveryDate.Format("2006-01-02") != monday.AddDate(0, 0, 3).Format("2006-01-02") {
		t.Fatalf("exception Company non appliquée: %+v err=%v", withException, err)
	}

	employee, err := checkout(
		CheckoutIdentity{UserID: customers.employeeID, Role: "EMPLOYEE"}, &customers.companyID, "1.000",
		fmt.Sprintf("47e7-%d-employee", stamp), monday,
	)
	if err != nil {
		t.Fatal(err)
	}
	assertIntegratedCheckout(t, customers, employee, customers.mainID, customers.employeeID,
		PaymentModeInvoice, monday.AddDate(0, 0, 3).Format("2006-01-02"), 1)
}

func TestCheckoutServicePostgreSQLConcurrentSameKey(t *testing.T) {
	customers := newCustomerIntegrationFixture(t)
	catalog := newCatalogIntegrationFixture(t)
	mustCustomerExec(t, customers.pool, `UPDATE stocks SET quantity=6.000 WHERE product_id=$1`, catalog.productID)
	t.Cleanup(func() {
		_, _ = customers.pool.Exec(context.Background(), `DELETE FROM orders WHERE customer_user_id=$1`, customers.individualID)
	})

	t.Run("same hash", func(t *testing.T) {
		results := runIntegratedCheckoutRace(t, customers, catalog, "5.000", "5.000")
		if results[0].err != nil || results[1].err != nil || results[0].detail.Order.ID == 0 || results[0].detail.Order.ID != results[1].detail.Order.ID {
			t.Fatalf("course même hash: results=%+v", results)
		}
		assertOrderPersistenceCounts(t, customers.pool, results[0].detail.Order.ID, 1, 1, 1)
	})

	t.Run("different hash", func(t *testing.T) {
		results := runIntegratedCheckoutRace(t, customers, catalog, "5.000", "6.000")
		successes, conflicts := 0, 0
		for _, result := range results {
			switch {
			case result.err == nil:
				successes++
			case errors.Is(result.err, ErrIdempotencyConflict):
				conflicts++
			default:
				t.Fatalf("erreur de course inattendue: %v", result.err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("course hash différent: successes=%d conflicts=%d", successes, conflicts)
		}
	})
}

type integratedCheckoutRaceResult struct {
	detail OrderDetail
	err    error
}

func runIntegratedCheckoutRace(
	t *testing.T,
	customers customerIntegrationFixture,
	catalog catalogIntegrationFixture,
	firstQuantity, secondQuantity string,
) []integratedCheckoutRaceResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	blocker, err := customers.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blocker.Exec(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, customers.individualID); err != nil {
		_ = blocker.Rollback(ctx)
		t.Fatal(err)
	}
	key := fmt.Sprintf("47e7-race-%d", time.Now().UnixNano())
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, mustZurichLocation())
	identity := CheckoutIdentity{UserID: customers.individualID, Role: "USER", CustomerType: "INDIVIDUAL"}
	numbers := &integrationCheckoutNumbers{}
	resultsChannel := make(chan integratedCheckoutRaceResult, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for _, quantity := range []string{firstQuantity, secondQuantity} {
		go func(quantity string) {
			ready.Done()
			service := newCheckoutService(checkoutTransactorAdapter{transactor: NewTransactor(customers.pool)}, numbers, func() time.Time { return now })
			detail, checkoutErr := service.Checkout(ctx, identity, CheckoutRequest{
				IdempotencyKey: key, Items: []CheckoutItemRequest{{ProductID: catalog.productID, Quantity: quantity}},
			})
			resultsChannel <- integratedCheckoutRaceResult{detail: detail, err: checkoutErr}
		}(quantity)
	}
	ready.Wait()
	time.Sleep(150 * time.Millisecond)
	if err := blocker.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	results := []integratedCheckoutRaceResult{<-resultsChannel, <-resultsChannel}
	var count int
	if err := customers.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE customer_user_id=$1 AND idempotency_key=$2`, customers.individualID, key).Scan(&count); err != nil || count != 1 {
		t.Fatalf("Orders gagnantes=%d err=%v", count, err)
	}
	return results
}

type failingEventCheckoutStore struct{ *TransactionStore }

func (*failingEventCheckoutStore) InsertCreatedEvent(context.Context, int64, int64) (OrderEvent, error) {
	return OrderEvent{}, errors.New("injected event failure")
}

type failingEventCheckoutRunner struct{ transactor Transactor }

func (runner failingEventCheckoutRunner) WithinTransaction(ctx context.Context, fn func(checkoutRetryStore, checkoutCreationStore) error) error {
	return runner.transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		return fn(store, &failingEventCheckoutStore{TransactionStore: store})
	})
}

func TestCheckoutServicePostgreSQLRollsBackAfterItems(t *testing.T) {
	customers := newCustomerIntegrationFixture(t)
	catalog := newCatalogIntegrationFixture(t)
	ctx := context.Background()
	key := fmt.Sprintf("47e7-rollback-%d", time.Now().UnixNano())
	service := newCheckoutService(failingEventCheckoutRunner{transactor: NewTransactor(customers.pool)},
		&integrationCheckoutNumbers{}, func() time.Time { return time.Date(2026, 9, 6, 12, 0, 0, 0, mustZurichLocation()) })
	_, err := service.Checkout(ctx,
		CheckoutIdentity{UserID: customers.individualID, Role: "USER", CustomerType: "INDIVIDUAL"},
		CheckoutRequest{IdempotencyKey: key, Items: []CheckoutItemRequest{{ProductID: catalog.productID, Quantity: "5.000"}}},
	)
	if err == nil {
		t.Fatal("erreur Event injectée perdue")
	}
	var orders, items, guards, events int
	if err := customers.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE customer_user_id=$1 AND idempotency_key=$2`, customers.individualID, key).Scan(&orders); err != nil {
		t.Fatal(err)
	}
	if err := customers.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_items WHERE order_id IN (SELECT id FROM orders WHERE idempotency_key=$1)`, key).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if err := customers.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pending_order_products WHERE order_id IN (SELECT id FROM orders WHERE idempotency_key=$1)`, key).Scan(&guards); err != nil {
		t.Fatal(err)
	}
	if err := customers.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id IN (SELECT id FROM orders WHERE idempotency_key=$1)`, key).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if orders != 0 || items != 0 || guards != 0 || events != 0 {
		t.Fatalf("rollback incomplet: orders=%d items=%d guards=%d events=%d", orders, items, guards, events)
	}
}

func assertIntegratedCheckout(
	t *testing.T,
	fixture customerIntegrationFixture,
	detail OrderDetail,
	wantOwner, wantActor int64,
	wantPayment PaymentMode,
	wantDate string,
	wantItems int,
) {
	t.Helper()
	if detail.Order.Status != OrderStatusPending || detail.Order.PaymentStatus != PaymentStatusPending ||
		detail.Order.CustomerUserID != wantOwner || detail.Order.CreatedByUserID != wantActor ||
		detail.Order.PaymentMode != wantPayment || detail.Order.PlannedDeliveryDate.Format("2006-01-02") != wantDate ||
		len(detail.Items) != wantItems || len(detail.Events) != 1 || detail.Events[0].EventType != OrderEventCreated {
		t.Fatalf("OrderDetail intégré incorrect: %+v", detail)
	}
	assertOrderPersistenceCounts(t, fixture.pool, detail.Order.ID, wantItems, wantItems, 1)
	assertNoSaleOrInvoice(t, fixture.pool, detail.Order.ID, detail.Items)
}

func companyIdentityForIntegration(userID int64) CheckoutIdentity {
	return CheckoutIdentity{UserID: userID, Role: "USER", CustomerType: "COMPANY"}
}
