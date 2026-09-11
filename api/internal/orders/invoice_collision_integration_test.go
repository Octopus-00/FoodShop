package orders

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"foodshop/api/internal/invoices"
)

func TestInvoiceNumberCollisionRetryAndExhaustionPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=4000,active=TRUE WHERE id=$1`, fixture.productIDs[0])
	_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=20 WHERE product_id=$1`, fixture.productIDs[0])
	create := func(key string, variant int64) Order {
		var order Order
		err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, fixture.orderRecord(t, key, fixture.ownerID, variant))
			if err != nil {
				return err
			}
			if _, err = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)[:1]); err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, fixture.ownerID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return order
	}
	occupied := create("invoice-number-occupied", 9910)
	_, err := fixture.pool.Exec(ctx, `INSERT INTO invoices (
invoice_number,order_id,invoice_date,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,document_policy,
cash_rounding_cents,total_ttc_rounding_policy)
SELECT 'INV-20990102-AAAAAA',$1,'2099-01-02','Fixture','Rue 1','1000','Lausanne','CH',
legal_name,address,postal_code,locality,country,email,phone,'STANDARD_V1',0,'CENT' FROM seller_settings WHERE id=1`, occupied.ID)
	if err != nil {
		t.Fatal(err)
	}

	target := create("invoice-number-retry", 9911)
	generator := invoices.NewNumberGeneratorWithReader(bytes.NewReader(append(bytes.Repeat([]byte{0}, 6), bytes.Repeat([]byte{1}, 6)...)))
	service := NewAdminOrderValidationService(NewTransactor(fixture.pool), invoices.NewIssuer(generator, testInvoiceLogoStore(t)))
	service.now = func() time.Time { return time.Date(2099, 1, 1, 23, 30, 0, 0, time.UTC) }
	if err = service.ValidateOrder(ctx, fixture.otherOwnerID, target.ID); err != nil {
		t.Fatal(err)
	}
	var number string
	if err = fixture.pool.QueryRow(ctx, `SELECT invoice_number FROM invoices WHERE order_id=$1`, target.ID).Scan(&number); err != nil || number != "INV-20990102-BBBBBB" {
		t.Fatalf("number=%q err=%v", number, err)
	}

	exhausted := create("invoice-number-exhausted", 9912)
	exhaustedGenerator := invoices.NewNumberGeneratorWithReader(bytes.NewReader(bytes.Repeat([]byte{0}, 6*8)))
	exhaustedService := NewAdminOrderValidationService(NewTransactor(fixture.pool), invoices.NewIssuer(exhaustedGenerator, testInvoiceLogoStore(t)))
	exhaustedService.now = service.now
	err = exhaustedService.ValidateOrder(ctx, fixture.otherOwnerID, exhausted.ID)
	if !errors.Is(err, invoices.ErrNumberExhausted) {
		t.Fatalf("exhaustion=%v", err)
	}
	var status, stock string
	var invoiceCount, sales, validatedEvents int
	_ = fixture.pool.QueryRow(ctx, `SELECT status::text FROM orders WHERE id=$1`, exhausted.ID).Scan(&status)
	_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stock)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE order_id=$1`, exhausted.ID).Scan(&invoiceCount)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)`, exhausted.ID).Scan(&sales)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='VALIDATED'`, exhausted.ID).Scan(&validatedEvents)
	if status != "PENDING" || invoiceCount != 0 || sales != 0 || validatedEvents != 0 || stock != "18.750" {
		t.Fatalf("rollback status=%s invoice=%d sales=%d events=%d stock=%s", status, invoiceCount, sales, validatedEvents, stock)
	}
}
