package orders

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"foodshop/api/internal/deliveryexceptions"
)

func TestDeliveryExceptionAdminLifecycleAffectsOnlyNewCheckoutsPostgreSQL(t *testing.T) {
	customers := newCustomerIntegrationFixture(t)
	catalog := newCatalogIntegrationFixture(t)
	ctx := context.Background()

	lock, err := customers.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = lock.Exec(ctx, `SELECT pg_advisory_lock(495041)`); err != nil {
		lock.Release()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = lock.Exec(context.Background(), `SELECT pg_advisory_unlock(495041)`)
		lock.Release()
	})

	location := mustDeliveryLocation(t, "Europe/Zurich")
	monday := nextDeliveryWeekday(time.Date(2197, 1, 1, 9, 0, 0, 0, location), time.Monday)
	for {
		var collisions int64
		if err = customers.pool.QueryRow(ctx, `SELECT
			(SELECT COUNT(*) FROM delivery_date_exceptions WHERE exception_date BETWEEN $1 AND $2) +
			(SELECT COUNT(*) FROM store_exceptions WHERE exception_date BETWEEN $1 AND $2)`,
			monday, monday.AddDate(0, 0, 3)).Scan(&collisions); err != nil {
			t.Fatal(err)
		}
		if collisions == 0 {
			break
		}
		monday = monday.AddDate(0, 0, 7)
	}
	tuesday := monday.AddDate(0, 0, 1)
	wednesday := monday.AddDate(0, 0, 2)
	thursday := monday.AddDate(0, 0, 3)
	reason := fmt.Sprintf("49B5-B4-B2 lifecycle %d", time.Now().UnixNano())

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = customers.pool.Exec(cleanupCtx, `DELETE FROM orders WHERE customer_user_id=ANY($1)`, []int64{customers.individualID, customers.mainID})
		_, _ = customers.pool.Exec(cleanupCtx, `DELETE FROM delivery_date_exceptions WHERE reason=$1`, reason)
		_, _ = customers.pool.Exec(cleanupCtx, `DELETE FROM store_exceptions WHERE reason=$1`, reason)
	})

	manager := deliveryexceptions.NewService(deliveryexceptions.NewRepository(customers.pool))
	closedTuesday, err := manager.Create(ctx, deliveryexceptions.CreateInput{
		ExceptionDate: tuesday.Format("2006-01-02"), Available: false, Reason: &reason,
	})
	if err != nil {
		t.Fatal(err)
	}
	openWednesday, err := manager.Create(ctx, deliveryexceptions.CreateInput{
		ExceptionDate: wednesday.Format("2006-01-02"), Available: true, Reason: &reason,
	})
	if err != nil {
		t.Fatal(err)
	}

	numbers := &integrationCheckoutNumbers{}
	checkout := func(identity CheckoutIdentity, companyID *int64, quantity, key string) (OrderDetail, error) {
		service := NewCheckoutServiceWithClock(NewTransactor(customers.pool), numbers, func() time.Time { return monday })
		return service.Checkout(ctx, identity, CheckoutRequest{
			IdempotencyKey: key,
			CompanyID:      companyID,
			Items:          []CheckoutItemRequest{{ProductID: catalog.productID, Quantity: quantity}},
		})
	}
	stamp := time.Now().UnixNano()
	initialKey := fmt.Sprintf("49b5-b4-b2-%d-initial", stamp)
	initial, err := checkout(companyIdentityForIntegration(customers.mainID), nil, "1.000", initialKey)
	if err != nil || !sameDeliveryDate(initial.Order.PlannedDeliveryDate, wednesday) {
		t.Fatalf("create Admin non appliqué: date=%s err=%v", initial.Order.PlannedDeliveryDate, err)
	}

	updatedWednesday, err := manager.Update(ctx, deliveryexceptions.UpdateInput{
		ID: openWednesday.ID, ExceptionDate: wednesday.Format("2006-01-02"), Available: false,
		Reason: &reason, ExpectedUpdatedAt: openWednesday.UpdatedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	afterUpdate, err := checkout(companyIdentityForIntegration(customers.mainID), nil, "1.000", fmt.Sprintf("49b5-b4-b2-%d-update", stamp))
	if err != nil || !sameDeliveryDate(afterUpdate.Order.PlannedDeliveryDate, thursday) {
		t.Fatalf("update Admin non appliqué: date=%s err=%v", afterUpdate.Order.PlannedDeliveryDate, err)
	}

	replayed, err := checkout(companyIdentityForIntegration(customers.mainID), nil, "1.000", initialKey)
	if err != nil || replayed.Order.ID != initial.Order.ID || !sameDeliveryDate(replayed.Order.PlannedDeliveryDate, wednesday) {
		t.Fatalf("replay recalculé: initial=%+v replay=%+v err=%v", initial.Order, replayed.Order, err)
	}
	if _, err = checkout(companyIdentityForIntegration(customers.mainID), nil, "2.000", initialKey); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflit idempotent=%v", err)
	}

	if err = manager.Delete(ctx, deliveryexceptions.DeleteInput{ID: closedTuesday.ID, ExpectedUpdatedAt: closedTuesday.UpdatedAt}); err != nil {
		t.Fatal(err)
	}
	afterDelete, err := checkout(companyIdentityForIntegration(customers.mainID), nil, "1.000", fmt.Sprintf("49b5-b4-b2-%d-delete", stamp))
	if err != nil || !sameDeliveryDate(afterDelete.Order.PlannedDeliveryDate, tuesday) {
		t.Fatalf("delete Admin non appliqué: date=%s err=%v", afterDelete.Order.PlannedDeliveryDate, err)
	}

	if _, err = customers.pool.Exec(ctx, `INSERT INTO store_exceptions(exception_date,closed,reason) VALUES($1,TRUE,$2)`, tuesday, reason); err != nil {
		t.Fatal(err)
	}
	legacyIgnored, err := checkout(companyIdentityForIntegration(customers.mainID), nil, "1.000", fmt.Sprintf("49b5-b4-b2-%d-legacy", stamp))
	if err != nil || !sameDeliveryDate(legacyIgnored.Order.PlannedDeliveryDate, tuesday) {
		t.Fatalf("legacy appliqué: date=%s err=%v", legacyIgnored.Order.PlannedDeliveryDate, err)
	}

	individual, err := checkout(
		CheckoutIdentity{UserID: customers.individualID, Role: "USER", CustomerType: "INDIVIDUAL"},
		nil, "5.000", fmt.Sprintf("49b5-b4-b2-%d-individual", stamp),
	)
	if err != nil || !sameDeliveryDate(individual.Order.PlannedDeliveryDate, tuesday) {
		t.Fatalf("Individual affecté: date=%s err=%v", individual.Order.PlannedDeliveryDate, err)
	}

	if _, err = manager.Create(ctx, deliveryexceptions.CreateInput{
		ExceptionDate: tuesday.Format("2006-01-02"), Available: false, Reason: &reason,
	}); err != nil {
		t.Fatal(err)
	}
	openWednesday, err = manager.Update(ctx, deliveryexceptions.UpdateInput{
		ID: updatedWednesday.ID, ExceptionDate: wednesday.Format("2006-01-02"), Available: true,
		Reason: &reason, ExpectedUpdatedAt: updatedWednesday.UpdatedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	employee, err := checkout(
		CheckoutIdentity{UserID: customers.employeeID, Role: "EMPLOYEE"},
		&customers.companyID, "1.000", fmt.Sprintf("49b5-b4-b2-%d-employee", stamp),
	)
	if err != nil || !sameDeliveryDate(employee.Order.PlannedDeliveryDate, wednesday) {
		t.Fatalf("Employee divergent: date=%s err=%v", employee.Order.PlannedDeliveryDate, err)
	}

	var persisted time.Time
	if err = customers.pool.QueryRow(ctx, `SELECT planned_delivery_date FROM orders WHERE id=$1`, initial.Order.ID).Scan(&persisted); err != nil || !sameDeliveryDate(persisted, wednesday) {
		t.Fatalf("historique recalculé: date=%s err=%v", persisted, err)
	}
}
