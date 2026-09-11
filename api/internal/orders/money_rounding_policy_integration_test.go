package orders

import (
	"context"
	"testing"
	"time"
)

func TestOrderCashRoundingPolicyPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	transactor := NewTransactor(fixture.pool)

	record := fixture.orderRecord(t, "cash-rounding", fixture.ownerID, 70)
	record.TotalHTExact = persistedExactForRepositoryTest(t, "17372.000", maxTotalMilliCents)
	record.TotalHT = persistedCentsForRepositoryTest(t, 17370)
	record.TotalVAT = persistedCentsForRepositoryTest(t, 1407)
	record.CashRounding = -2
	record.TotalTTC = persistedCentsForRepositoryTest(t, 18775)
	var order Order
	if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		var err error
		order, err = store.InsertOrder(ctx, record)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	var policy, ttcPolicy, exact, ht, vat, ttc string
	var cash int16
	if err := fixture.pool.QueryRow(ctx, `SELECT total_ht_rounding_policy,total_ht_exact_cents::text,
		total_ht_cents::text,total_vat_cents::text,cash_rounding_cents,total_ttc_cents::text,total_ttc_rounding_policy FROM orders WHERE id=$1`, order.ID).
		Scan(&policy, &exact, &ht, &vat, &cash, &ttc, &ttcPolicy); err != nil {
		t.Fatal(err)
	}
	if policy != "CASH_0_05" || ttcPolicy != "CASH_0_05" || exact != "17372.000" || ht != "17370" || vat != "1407" || cash != -2 || ttc != "18775" {
		t.Fatalf("nouvelles policies=%s/%s totaux=%s/%s/%s/%d/%s", policy, ttcPolicy, exact, ht, vat, cash, ttc)
	}

	invalid := fixture.orderRecord(t, "cash-rounding-invalid", fixture.ownerID, 71)
	invalid.TotalHTExact = record.TotalHTExact
	invalid.TotalHT = persistedCentsForRepositoryTest(t, 17372)
	invalid.TotalVAT = record.TotalVAT
	invalid.CashRounding = 0
	invalid.TotalTTC = persistedCentsForRepositoryTest(t, 18779)
	if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		_, err := store.InsertOrder(ctx, invalid)
		return err
	}); err == nil {
		t.Fatal("total au centime accepté pour une nouvelle Order CASH_0_05")
	}

	// Simule une ligne historique sans recalcul : elle reste modifiable sous sa
	// politique CENT, puis une réévaluation financière la fait passer à CASH_0_05.
	if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET total_ht_rounding_policy='CENT',
		total_ttc_rounding_policy='CENT',cash_rounding_cents=0,total_ht_cents=17372,total_ttc_cents=18779 WHERE id=$1`, order.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET customer_name=customer_name WHERE id=$1`, order.ID); err != nil {
		t.Fatalf("mise à jour non financière historique refusée: %v", err)
	}
	newTotals := Totals{TotalHTExact: record.TotalHTExact, TotalHTCents: record.TotalHT,
		TotalVATCents: record.TotalVAT, CashRoundingCents: -2, TotalTTCCents: record.TotalTTC,
		TTCRoundingPolicy: TTCRoundingPolicyCash005}
	if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		return store.UpdatePendingOrderTotals(ctx, order.ID, newTotals, time.Now().UTC())
	}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `SELECT total_ht_rounding_policy,total_ttc_rounding_policy FROM orders WHERE id=$1`, order.ID).Scan(&policy, &ttcPolicy); err != nil {
		t.Fatal(err)
	}
	if policy != "CASH_0_05" || ttcPolicy != "CASH_0_05" {
		t.Fatalf("policies après recalcul=%q/%q", policy, ttcPolicy)
	}
}
