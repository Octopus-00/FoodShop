package orders

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestAdminOrderValidationPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	// Les scénarios historiques de validation doivent satisfaire le minimum
	// Individual maintenant recontrôlé sur les prix courants.
	_, _ = fixture.pool.Exec(context.Background(), `UPDATE products SET price_cents=4000 WHERE id=ANY($1)`, fixture.productIDs)
	service := NewAdminOrderValidationService(NewTransactor(fixture.pool), testInvoiceIssuer(t))
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = fixture.pool.Exec(context.Background(), `DELETE FROM stock_movements WHERE order_item_id IN (SELECT item.id FROM order_items item JOIN orders o ON o.id=item.order_id WHERE o.customer_user_id=$1)`, fixture.ownerID)
	})

	create := func(t *testing.T, key string, variant int64, itemCount int) (Order, []OrderItem) {
		t.Helper()
		var order Order
		var items []OrderItem
		err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, fixture.orderRecord(t, key, fixture.ownerID, variant))
			if err != nil {
				return err
			}
			records := fixture.itemRecords(t)[:itemCount]
			items, err = store.InsertOrderItems(ctx, order.ID, records)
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

	t.Run("success exact stock actor and payment unchanged", func(t *testing.T) {
		_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=1.250 WHERE product_id=$1`, fixture.productIDs[0])
		order, items := create(t, "validation-success", 101, 1)
		if err := service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); err != nil {
			t.Fatal(err)
		}
		var status, payment, stock string
		var sales, events, invoiceCount int
		var actor int64
		if err := fixture.pool.QueryRow(ctx, `SELECT status::text,payment_status::text FROM orders WHERE id=$1`, order.ID).Scan(&status, &payment); err != nil {
			t.Fatal(err)
		}
		if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stock); err != nil {
			t.Fatal(err)
		}
		if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*),MAX(created_by) FROM stock_movements WHERE order_item_id=$1`, items[0].ID).Scan(&sales, &actor); err != nil {
			t.Fatal(err)
		}
		if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='VALIDATED' AND created_by_user_id=$2`, order.ID, fixture.otherOwnerID).Scan(&events); err != nil {
			t.Fatal(err)
		}
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE order_id=$1`, order.ID).Scan(&invoiceCount)
		if status != "VALIDATED" || payment != "PENDING" || stock != "0.000" || sales != 1 || events != 1 || invoiceCount != 1 || actor != fixture.otherOwnerID {
			t.Fatalf("state=%s/%s stock=%s sales=%d events=%d actor=%d", status, payment, stock, sales, events, actor)
		}
		if err := service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); !errors.Is(err, ErrInvalidOrderTransition) {
			t.Fatalf("second=%v", err)
		}
	})

	t.Run("multiline insufficient rolls back", func(t *testing.T) {
		_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=10 WHERE product_id=ANY($1)`, fixture.productIDs)
		_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=1 WHERE product_id=$1`, fixture.productIDs[1])
		order, items := create(t, "validation-rollback", 102, 2)
		err := service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID)
		if !errors.Is(err, ErrInsufficientStock) {
			t.Fatalf("err=%v", err)
		}
		var status string
		var sales int
		var stocks []string
		if err := fixture.pool.QueryRow(ctx, `SELECT status::text FROM orders WHERE id=$1`, order.ID).Scan(&status); err != nil {
			t.Fatal(err)
		}
		for _, id := range fixture.productIDs {
			var q string
			if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, id).Scan(&q); err != nil {
				t.Fatal(err)
			}
			stocks = append(stocks, q)
		}
		if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id=ANY($1)`, []int64{items[0].ID, items[1].ID}).Scan(&sales); err != nil {
			t.Fatal(err)
		}
		if status != "PENDING" || stocks[0] != "10.000" || stocks[1] != "1.000" || sales != 0 {
			t.Fatalf("status=%s stocks=%v sales=%d", status, stocks, sales)
		}
	})

	t.Run("missing stock rolls back", func(t *testing.T) {
		order, items := create(t, "validation-missing", 106, 1)
		_, _ = fixture.pool.Exec(ctx, `DELETE FROM stocks WHERE product_id=$1`, fixture.productIDs[0])
		err := service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID)
		if !errors.Is(err, ErrStockNotFound) {
			t.Fatalf("err=%v", err)
		}
		var status string
		var sales int
		_ = fixture.pool.QueryRow(ctx, `SELECT status::text FROM orders WHERE id=$1`, order.ID).Scan(&status)
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id=$1`, items[0].ID).Scan(&sales)
		if status != "PENDING" || sales != 0 {
			t.Fatalf("status=%s sales=%d", status, sales)
		}
		_, _ = fixture.pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES ($1,10)`, fixture.productIDs[0])
	})

	t.Run("minimum product activity and final repricing are checked before stock", func(t *testing.T) {
		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=100, active=TRUE WHERE id=$1`, fixture.productIDs[0])
		_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=10 WHERE product_id=$1`, fixture.productIDs[0])
		below, belowItems := create(t, "validation-minimum", 107, 1)
		if err := service.ValidateOrder(ctx, fixture.otherOwnerID, below.ID); !errors.Is(err, ErrMinimumOrderAmount) {
			t.Fatalf("minimum err=%v", err)
		}
		var stock string
		var sales int
		_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stock)
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id=$1`, belowItems[0].ID).Scan(&sales)
		if stock != "10.000" || sales != 0 {
			t.Fatalf("minimum mutated stock=%s sales=%d", stock, sales)
		}

		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET active=FALSE WHERE id=$1`, fixture.productIDs[0])
		if err := service.ValidateOrder(ctx, fixture.otherOwnerID, below.ID); !errors.Is(err, ErrProductInactive) {
			t.Fatalf("inactive err=%v", err)
		}

		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=5000, active=TRUE WHERE id=$1`, fixture.productIDs[0])
		if err := service.ValidateOrder(ctx, fixture.otherOwnerID, below.ID); err != nil {
			t.Fatal(err)
		}
		var unitPrice int32
		var total string
		_ = fixture.pool.QueryRow(ctx, `SELECT unit_price_cents,line_total_cents::text FROM order_items WHERE id=$1`, belowItems[0].ID).Scan(&unitPrice, &total)
		_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stock)
		if unitPrice != 5000 || total != "6250" || stock != "8.750" {
			t.Fatalf("final reprice unit=%d total=%s stock=%s", unitPrice, total, stock)
		}
		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=4000 WHERE id=$1`, fixture.productIDs[0])
	})

	t.Run("company has no individual minimum", func(t *testing.T) {
		var mainID, companyID int64
		email := fmt.Sprintf("validation-company-%d@example.invalid", fixture.stamp)
		if err := fixture.pool.QueryRow(ctx, `INSERT INTO users
            (customer_number,email,password_hash,first_name,last_name,customer_type,role,address,postal_code,locality,country,active)
            VALUES ($1,$2,'fixture-not-a-password','Company','Owner','COMPANY','USER','Rue 1','1000','Lausanne','CH',TRUE)
            RETURNING id`, fmt.Sprintf("VAL-C-%d", fixture.stamp), email).Scan(&mainID); err != nil {
			t.Fatal(err)
		}
		if err := fixture.pool.QueryRow(ctx, `INSERT INTO companies
            (company_name,address,postal_code,locality,country,email,active,main_account_user_id)
            VALUES ($1,'Rue 1','1000','Lausanne','CH',$2,TRUE,$3) RETURNING id`, fmt.Sprintf("Validation Company %d", fixture.stamp), email, mainID).Scan(&companyID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = fixture.pool.Exec(cleanup, `DELETE FROM stock_movements WHERE order_item_id IN (SELECT item.id FROM order_items item JOIN orders o ON o.id=item.order_id WHERE o.customer_user_id=$1)`, mainID)
			_, _ = fixture.pool.Exec(cleanup, `DELETE FROM invoices WHERE order_id IN (SELECT id FROM orders WHERE customer_user_id=$1)`, mainID)
			_, _ = fixture.pool.Exec(cleanup, `DELETE FROM orders WHERE customer_user_id=$1`, mainID)
			_, _ = fixture.pool.Exec(cleanup, `DELETE FROM companies WHERE id=$1`, companyID)
			_, _ = fixture.pool.Exec(cleanup, `DELETE FROM users WHERE id=$1`, mainID)
		})
		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=100,active=TRUE WHERE id=$1`, fixture.productIDs[0])
		_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=10 WHERE product_id=$1`, fixture.productIDs[0])
		record := fixture.orderRecord(t, "validation-company-minimum", mainID, 180)
		record.Customer.CompanyID = &companyID
		record.Customer.CustomerType = OrderCustomerTypeCompany
		record.Customer.PaymentMode = PaymentModeInvoice
		var order Order
		if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, record)
			if err != nil {
				return err
			}
			if _, err = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)[:1]); err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, mainID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if err := service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); err != nil {
			t.Fatalf("company validation=%v", err)
		}
		var invoicePaymentMode, invoicePaymentStatus string
		if err := fixture.pool.QueryRow(ctx, `SELECT o.payment_mode::text,o.payment_status::text FROM invoices i JOIN orders o ON o.id=i.order_id WHERE i.order_id=$1`, order.ID).Scan(&invoicePaymentMode, &invoicePaymentStatus); err != nil || invoicePaymentMode != "INVOICE" || invoicePaymentStatus != "PENDING" {
			t.Fatalf("company invoice payment=%s/%s err=%v", invoicePaymentMode, invoicePaymentStatus, err)
		}
		_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=4000 WHERE id=$1`, fixture.productIDs[0])
	})

	t.Run("all non pending statuses are refused", func(t *testing.T) {
		for index, status := range []OrderStatus{OrderStatusValidated, OrderStatusPreparation, OrderStatusDelivery, OrderStatusDelivered, OrderStatusCancelled} {
			order, _ := create(t, "validation-status-"+string(status), int64(110+index), 1)
			_, _ = fixture.pool.Exec(ctx, `UPDATE orders SET status=$2 WHERE id=$1`, order.ID, status)
			if err := service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); !errors.Is(err, ErrInvalidOrderTransition) {
				t.Fatalf("status=%s err=%v", status, err)
			}
		}
	})

	t.Run("concurrent same order has one winner", func(t *testing.T) {
		_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=10 WHERE product_id=$1`, fixture.productIDs[0])
		order, items := create(t, "validation-race", 103, 1)
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); <-start; errs <- service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID) }()
		}
		close(start)
		wg.Wait()
		close(errs)
		successes, conflicts := 0, 0
		for err := range errs {
			if err == nil {
				successes++
			} else if errors.Is(err, ErrInvalidOrderTransition) {
				conflicts++
			} else {
				t.Fatal(err)
			}
		}
		var stock string
		var sales, events, invoicesCount int
		_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stock)
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id=$1`, items[0].ID).Scan(&sales)
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='VALIDATED'`, order.ID).Scan(&events)
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE order_id=$1`, order.ID).Scan(&invoicesCount)
		if successes != 1 || conflicts != 1 || stock != "8.750" || sales != 1 || events != 1 || invoicesCount != 1 {
			t.Fatalf("wins=%d conflicts=%d stock=%s sales=%d events=%d", successes, conflicts, stock, sales, events)
		}
	})

	t.Run("concurrent orders sharing stock never go negative", func(t *testing.T) {
		_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=2 WHERE product_id=$1`, fixture.productIDs[0])
		orderA, _ := create(t, "shared-a", 104, 1)
		orderB, _ := create(t, "shared-b", 105, 1)
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup
		for _, id := range []int64{orderA.ID, orderB.ID} {
			wg.Add(1)
			go func(orderID int64) {
				defer wg.Done()
				<-start
				errs <- service.ValidateOrder(ctx, fixture.otherOwnerID, orderID)
			}(id)
		}
		close(start)
		wg.Wait()
		close(errs)
		successes, insufficient := 0, 0
		for err := range errs {
			if err == nil {
				successes++
			} else if errors.Is(err, ErrInsufficientStock) {
				insufficient++
			} else {
				t.Fatal(err)
			}
		}
		var stock string
		_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stock)
		if successes != 1 || insufficient != 1 || stock != "0.750" {
			t.Fatalf("wins=%d insufficient=%d stock=%s", successes, insufficient, stock)
		}
	})
}
