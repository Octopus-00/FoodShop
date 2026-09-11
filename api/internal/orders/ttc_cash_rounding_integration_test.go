package orders

import (
	"context"
	"fmt"
	"testing"
)

func TestTTCCashRoundingConstraintsPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	var order Order
	if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		var err error
		order, err = store.InsertOrder(ctx, fixture.orderRecord(t, "ttc-constraints", fixture.ownerID, 6401))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	assertRejected := func(name, statement string, arguments ...any) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			tx, err := fixture.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err = tx.Exec(ctx, statement, arguments...); err == nil {
				t.Fatal("écriture TTC incohérente acceptée")
			}
		})
	}

	if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET total_ttc_rounding_policy='CENT',cash_rounding_cents=0,total_ttc_cents=270 WHERE id=$1`, order.ID); err != nil {
		t.Fatalf("policy CENT valide refusée: %v", err)
	}
	assertRejected("cent delta", `UPDATE orders SET cash_rounding_cents=1,total_ttc_cents=271 WHERE id=$1`, order.ID)
	if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET total_ttc_rounding_policy='CASH_0_05',cash_rounding_cents=0,total_ttc_cents=270 WHERE id=$1`, order.ID); err != nil {
		t.Fatalf("policy CASH_0_05 valide refusée: %v", err)
	}
	assertRejected("cash wrong total", `UPDATE orders SET cash_rounding_cents=1,total_ttc_cents=271 WHERE id=$1`, order.ID)
	assertRejected("cash delta low", `UPDATE orders SET cash_rounding_cents=-3,total_ttc_cents=267 WHERE id=$1`, order.ID)
	assertRejected("cash delta high", `UPDATE orders SET cash_rounding_cents=3,total_ttc_cents=273 WHERE id=$1`, order.ID)

	invoiceNumber := fmt.Sprintf("INV-20990101-%06d", order.ID%1_000_000)
	var invoiceID int64
	err := fixture.pool.QueryRow(ctx, `INSERT INTO invoices (
invoice_number,order_id,invoice_date,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
total_ht_cents,total_vat_cents,cash_rounding_cents,total_ttc_cents,total_ttc_rounding_policy,
seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,document_policy)
SELECT $1,$2,'2099-01-01','Fixture','Rue 1','1000','Lausanne','CH',250,20,0,270,'CASH_0_05',
legal_name,address,postal_code,locality,country,email,phone,'STANDARD_V1' FROM seller_settings WHERE id=1 RETURNING id`,
		invoiceNumber, order.ID).Scan(&invoiceID)
	if err != nil {
		t.Fatal(err)
	}
	assertRejected("invoice cent delta", `UPDATE invoices SET total_ttc_rounding_policy='CENT',cash_rounding_cents=1,total_ttc_cents=271 WHERE id=$1`, invoiceID)
	assertRejected("invoice cash total", `UPDATE invoices SET cash_rounding_cents=2,total_ttc_cents=272 WHERE id=$1`, invoiceID)
}
