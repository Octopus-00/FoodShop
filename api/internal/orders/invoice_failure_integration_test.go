package orders

import (
	"context"
	"fmt"
	"testing"
	"time"

	"foodshop/api/internal/invoices"
)

type stagedInvoiceFailure struct{ stage, number string }

func (failure stagedInvoiceFailure) Issue(ctx context.Context, db invoices.Executor, source invoices.Source, now time.Time) (invoices.Invoice, error) {
	if failure.stage == "header" {
		_, err := db.Exec(ctx, `INSERT INTO invoices(invoice_number,order_id,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,document_policy)
SELECT 'invalid',$1,'Fixture','A','1','L','C',legal_name,address,postal_code,locality,country,email,phone,'STANDARD_V1' FROM seller_settings WHERE id=1`, source.OrderID)
		return invoices.Invoice{}, err
	}
	var invoiceID int64
	err := db.QueryRow(ctx, `INSERT INTO invoices(invoice_number,order_id,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
total_ht_cents,total_vat_cents,total_ttc_cents,seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,document_policy)
SELECT $1,$2,'Fixture','A','1','L','C',$3::NUMERIC,$4::NUMERIC,$5::NUMERIC,legal_name,address,postal_code,locality,country,email,phone,'STANDARD_V1'
FROM seller_settings WHERE id=1 RETURNING id`, failure.number, source.OrderID, source.TotalHTCents, source.TotalVATCents, source.TotalTTCCents).Scan(&invoiceID)
	if err != nil {
		return invoices.Invoice{}, err
	}
	if failure.stage == "item" {
		_, err = db.Exec(ctx, `INSERT INTO invoice_items(invoice_id,product_reference,product_name,product_unit,quantity,unit_price_cents,vat_rate,line_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents)
VALUES($1,'REF','Fixture','PIECE',0,1,8.10,0,0,0,0)`, invoiceID)
		return invoices.Invoice{}, err
	}
	_, err = db.Exec(ctx, `INSERT INTO invoice_items(invoice_id,product_reference,product_name,product_unit,quantity,unit_price_cents,vat_rate,line_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents)
VALUES($1,'REF','Fixture','PIECE',1,1,8.10,1,1,0,1)`, invoiceID)
	if err != nil {
		return invoices.Invoice{}, err
	}
	_, err = db.Exec(ctx, `INSERT INTO invoice_vat_summaries(invoice_id,vat_rate,taxable_base_exact_cents,taxable_base_cents,vat_amount_cents)
VALUES($1,-1,1,1,0)`, invoiceID)
	return invoices.Invoice{}, err
}

func TestInvoiceStageFailuresRollbackWholeValidationPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=4000,active=TRUE WHERE id=$1`, fixture.productIDs[0])
	for index, stage := range []string{"header", "item", "vat"} {
		t.Run(stage, func(t *testing.T) {
			_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=10 WHERE product_id=$1`, fixture.productIDs[0])
			var order Order
			err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
				var insertErr error
				order, insertErr = store.InsertOrder(ctx, fixture.orderRecord(t, "invoice-failure-"+stage, fixture.ownerID, int64(9950+index)))
				if insertErr != nil {
					return insertErr
				}
				if _, insertErr = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)[:1]); insertErr != nil {
					return insertErr
				}
				_, insertErr = store.InsertCreatedEvent(ctx, order.ID, fixture.ownerID)
				return insertErr
			})
			if err != nil {
				t.Fatal(err)
			}
			issuer := stagedInvoiceFailure{stage: stage, number: fmt.Sprintf("INV-20990103-FAIL%02d", index)}
			err = NewAdminOrderValidationService(NewTransactor(fixture.pool), issuer).ValidateOrder(ctx, fixture.otherOwnerID, order.ID)
			if err == nil {
				t.Fatal("échec Invoice attendu")
			}
			var status, stock string
			var invoicesCount, sales, events int
			_ = fixture.pool.QueryRow(ctx, `SELECT status::text FROM orders WHERE id=$1`, order.ID).Scan(&status)
			_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stock)
			_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE order_id=$1`, order.ID).Scan(&invoicesCount)
			_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)`, order.ID).Scan(&sales)
			_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='VALIDATED'`, order.ID).Scan(&events)
			if status != "PENDING" || stock != "10.000" || invoicesCount != 0 || sales != 0 || events != 0 {
				t.Fatalf("rollback status=%s stock=%s invoices=%d sales=%d events=%d", status, stock, invoicesCount, sales, events)
			}
		})
	}
}
