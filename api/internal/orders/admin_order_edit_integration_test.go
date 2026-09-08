package orders

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestAdminOrderEditingPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	service := NewAdminOrderEditService(NewTransactor(fixture.pool))
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM stock_movements WHERE order_item_id IN (
			SELECT item.id FROM order_items item JOIN orders o ON o.id=item.order_id WHERE o.customer_user_id=$1
		)`, fixture.ownerID)
	})
	service.now = func() time.Time { return time.Date(2026, 9, 7, 14, 0, 0, 0, time.UTC) }
	_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=1000 WHERE id=ANY($1)`, fixture.productIDs)
	variant := int64(6000)

	create := func(t *testing.T, key string, count int) (Order, []OrderItem) {
		t.Helper()
		var order Order
		var items []OrderItem
		variant++
		err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, fixture.orderRecord(t, key, fixture.ownerID, variant))
			if err != nil {
				return err
			}
			items, err = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)[:count])
			if err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, fixture.ownerID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return order, items
	}

	t.Run("add update remove reprice events and no stock mutation", func(t *testing.T) {
		order, initial := create(t, "edit-sequence", 1)
		var stockBefore []string
		for _, id := range fixture.productIDs {
			var value string
			if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, id).Scan(&value); err != nil {
				t.Fatal(err)
			}
			stockBefore = append(stockBefore, value)
		}
		added, err := service.AddOrderItem(ctx, fixture.otherOwnerID, order.ID, fixture.productIDs[1], "3", order.UpdatedAt)
		if err != nil {
			t.Fatal(err)
		}
		if len(added.Items) != 2 || added.Events[len(added.Events)-1].EventType != OrderEventItemAdded || added.Events[len(added.Events)-1].CreatedByUserID == nil || *added.Events[len(added.Events)-1].CreatedByUserID != fixture.otherOwnerID {
			t.Fatalf("add=%+v", added)
		}
		updated, err := service.UpdateOrderItem(ctx, fixture.otherOwnerID, order.ID, initial[0].ID, "5", added.Order.UpdatedAt)
		if err != nil {
			t.Fatal(err)
		}
		last := updated.Events[len(updated.Events)-1]
		if last.EventType != OrderEventItemUpdated || last.Item == nil || last.Item.QuantityBefore.PostgreSQLString() != "1.250" || last.Item.QuantityAfter.PostgreSQLString() != "5.000" {
			t.Fatalf("update event=%+v", last)
		}
		var addedID int64
		for _, item := range updated.Items {
			if item.ProductID != nil && *item.ProductID == fixture.productIDs[1] {
				addedID = item.ID
			}
		}
		removed, err := service.RemoveOrderItem(ctx, fixture.otherOwnerID, order.ID, addedID, updated.Order.UpdatedAt)
		if err != nil {
			t.Fatal(err)
		}
		last = removed.Events[len(removed.Events)-1]
		if len(removed.Items) != 1 || last.EventType != OrderEventItemRemoved || last.Item == nil || last.Item.ProductID != fixture.productIDs[1] {
			t.Fatalf("remove=%+v", removed)
		}
		var movements int
		if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)`, order.ID).Scan(&movements); err != nil {
			t.Fatal(err)
		}
		for index, id := range fixture.productIDs {
			var value string
			_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, id).Scan(&value)
			if value != stockBefore[index] {
				t.Fatalf("stock %d: %s -> %s", id, stockBefore[index], value)
			}
		}
		if movements != 0 {
			t.Fatalf("movements=%d", movements)
		}
		validator := NewAdminOrderValidationService(NewTransactor(fixture.pool), testInvoiceIssuer(t))
		if err := validator.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); err != nil {
			t.Fatal(err)
		}
		var saleQuantity string
		if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stock_movements WHERE order_item_id=$1 AND movement_type='SALE'`, initial[0].ID).Scan(&saleQuantity); err != nil {
			t.Fatal(err)
		}
		var removedSales int
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id=$1`, addedID).Scan(&removedSales)
		if saleQuantity != "5.000" || removedSales != 0 {
			t.Fatalf("final sales quantity=%s removed=%d", saleQuantity, removedSales)
		}
	})

	t.Run("conflicts rollback and inactive line can be removed", func(t *testing.T) {
		order, items := create(t, "edit-conflicts", 2)
		if _, err := service.AddOrderItem(ctx, fixture.otherOwnerID, order.ID, fixture.productIDs[0], "1", order.UpdatedAt); !errors.Is(err, ErrDuplicateOrderProduct) {
			t.Fatalf("duplicate=%v", err)
		}
		if _, err := service.UpdateOrderItem(ctx, fixture.otherOwnerID, order.ID, items[0].ID, "2", order.UpdatedAt.Add(time.Second)); !errors.Is(err, ErrStaleOrder) {
			t.Fatalf("stale=%v", err)
		}
		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET active=FALSE WHERE id=$1`, fixture.productIDs[1])
		if _, err := service.UpdateOrderItem(ctx, fixture.otherOwnerID, order.ID, items[1].ID, "2", order.UpdatedAt); !errors.Is(err, ErrProductInactive) {
			t.Fatalf("inactive update=%v", err)
		}
		// L'UI impose un entier, mais le domaine Go conserve volontairement sa
		// Quantity générique pour les unités pondérales comme KG.
		corrected, err := service.UpdateOrderItem(ctx, fixture.otherOwnerID, order.ID, items[0].ID, "2.500", order.UpdatedAt)
		if err != nil {
			t.Fatalf("other active line blocked by inactive=%v", err)
		}
		removed, err := service.RemoveOrderItem(ctx, fixture.otherOwnerID, order.ID, items[1].ID, corrected.Order.UpdatedAt)
		if err != nil || len(removed.Items) != 1 {
			t.Fatalf("inactive remove=%v items=%d", err, len(removed.Items))
		}
		if _, err := service.RemoveOrderItem(ctx, fixture.otherOwnerID, order.ID, items[0].ID, removed.Order.UpdatedAt); !errors.Is(err, ErrLastOrderItem) {
			t.Fatalf("last=%v", err)
		}
		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET active=TRUE WHERE id=$1`, fixture.productIDs[1])
	})

	t.Run("concurrent editors have one winner", func(t *testing.T) {
		order, items := create(t, "edit-race", 1)
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup
		for _, quantity := range []string{"2", "3"} {
			wg.Add(1)
			go func(value string) {
				defer wg.Done()
				<-start
				_, err := service.UpdateOrderItem(ctx, fixture.otherOwnerID, order.ID, items[0].ID, value, order.UpdatedAt)
				errs <- err
			}(quantity)
		}
		close(start)
		wg.Wait()
		close(errs)
		success, stale := 0, 0
		for err := range errs {
			if err == nil {
				success++
			} else if errors.Is(err, ErrStaleOrder) {
				stale++
			} else {
				t.Fatal(err)
			}
		}
		if success != 1 || stale != 1 {
			t.Fatalf("success=%d stale=%d", success, stale)
		}
	})

	t.Run("edit versus validate is serialized and stock is consumed once", func(t *testing.T) {
		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=4000,active=TRUE WHERE id=$1`, fixture.productIDs[0])
		_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=10 WHERE product_id=$1`, fixture.productIDs[0])
		order, items := create(t, "edit-validate-race", 1)
		validator := NewAdminOrderValidationService(NewTransactor(fixture.pool), testInvoiceIssuer(t))
		start := make(chan struct{})
		editResult := make(chan error, 1)
		validationResult := make(chan error, 1)
		go func() {
			<-start
			_, err := service.UpdateOrderItem(ctx, fixture.otherOwnerID, order.ID, items[0].ID, "2", order.UpdatedAt)
			editResult <- err
		}()
		go func() { <-start; validationResult <- validator.ValidateOrder(ctx, fixture.otherOwnerID, order.ID) }()
		close(start)
		editErr, validationErr := <-editResult, <-validationResult
		if validationErr != nil {
			t.Fatalf("validation=%v edit=%v", validationErr, editErr)
		}
		if editErr != nil && !errors.Is(editErr, ErrInvalidOrderTransition) {
			t.Fatalf("edit=%v", editErr)
		}
		var status, stock string
		var sales int
		_ = fixture.pool.QueryRow(ctx, `SELECT status::text FROM orders WHERE id=$1`, order.ID).Scan(&status)
		_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stock)
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id=$1`, items[0].ID).Scan(&sales)
		wantStock := "8.750"
		if editErr == nil {
			wantStock = "8.000"
		}
		if status != "VALIDATED" || stock != wantStock || sales != 1 {
			t.Fatalf("status=%s stock=%s want=%s sales=%d edit=%v", status, stock, wantStock, sales, editErr)
		}
	})
}
