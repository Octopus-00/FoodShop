package orders

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestCheckoutServicePostgreSQLUsesUpdatedDeliveryDaysOnlyForNewOrders(t *testing.T) {
	fixture := newCheckoutPostgreSQLFixture(t)
	ctx := context.Background()
	tx, err := fixture.customers.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	store := &TransactionStore{db: tx}
	replaceShopRangesInTransaction(t, tx, targetCompanyShopRanges())
	setDeliveryDaysInTransaction(t, tx, 2, 4)

	location := mustDeliveryLocation(t, "Europe/Zurich")
	logicalNow := time.Date(2026, 9, 7, 9, 0, 0, 0, location)
	service := newCheckoutService(fixedCheckoutTransactionRunner{store: store}, &integrationCheckoutNumbers{}, func() time.Time { return logicalNow })
	checkout := func(identity CheckoutIdentity, key, quantity string) (OrderDetail, error) {
		return service.Checkout(ctx, identity, CheckoutRequest{IdempotencyKey: key,
			Items: []CheckoutItemRequest{{ProductID: fixture.catalog.productID, Quantity: quantity}}})
	}

	firstKey := fixture.key("delivery-days-a")
	first, err := checkout(fixture.companyIdentity(), firstKey, "1.000")
	if err != nil || first.Order.PlannedDeliveryDate.Format("2006-01-02") != "2026-09-08" {
		t.Fatalf("calendrier A order=%+v err=%v", first.Order, err)
	}
	setDeliveryDaysInTransaction(t, tx, 1, 3, 5)
	second, err := checkout(fixture.companyIdentity(), fixture.key("delivery-days-b"), "1.000")
	if err != nil || second.Order.PlannedDeliveryDate.Format("2006-01-02") != "2026-09-09" {
		t.Fatalf("calendrier B order=%+v err=%v", second.Order, err)
	}

	// L'Order historique et son replay conservent la date calculée sous A.
	replayed, err := checkout(fixture.companyIdentity(), firstKey, "1.000")
	if err != nil || replayed.Order.ID != first.Order.ID || replayed.Order.PlannedDeliveryDate != first.Order.PlannedDeliveryDate {
		t.Fatalf("replay historique=%+v err=%v", replayed.Order, err)
	}
	var persistedDate time.Time
	if err = tx.QueryRow(ctx, `SELECT planned_delivery_date FROM orders WHERE id=$1`, first.Order.ID).Scan(&persistedDate); err != nil || persistedDate.Format("2006-01-02") != "2026-09-08" {
		t.Fatalf("date historique=%v err=%v", persistedDate, err)
	}

	individual, err := checkout(fixture.individualIdentity(), fixture.key("delivery-days-individual"), "5.000")
	if err != nil || individual.Order.PlannedDeliveryDate.Format("2006-01-02") != "2026-09-08" {
		t.Fatalf("Individual=%+v err=%v", individual.Order, err)
	}
}

func setDeliveryDaysInTransaction(t *testing.T, tx pgx.Tx, activeDays ...int16) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), `UPDATE delivery_days SET active=day_of_week=ANY($1::smallint[])`, activeDays); err != nil {
		t.Fatal(err)
	}
}
