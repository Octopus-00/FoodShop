package migrations_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"foodshop/api/internal/migrations"

	"github.com/jackc/pgx/v5"
)

func TestQuantityV2FoundationMigrationPreservesHistoryAndConstrainsFutureLines(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 70)
	fixture := newCreditMigrationFixture(t, conn)

	type historicalLine struct {
		unit, quantity, exact string
		price                 int
	}
	history := []historicalLine{
		{unit: "PIECE", quantity: "2.000", price: 100, exact: "200.000"},
		{unit: "KG", quantity: "1.500", price: 3500, exact: "5250.000"},
		{unit: "G", quantity: "250.000", price: 2, exact: "500.000"},
		{unit: "L", quantity: "1.250", price: 300, exact: "375.000"},
		{unit: "ML", quantity: "500.000", price: 1, exact: "500.000"},
	}
	itemIDs := make([]int64, 0, len(history))
	invoiceIDs := make([]int64, 0, len(history))
	invoiceItemIDs := make([]int64, 0, len(history))
	for _, line := range history {
		orderID, itemID, invoiceID := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID,
			line.quantity, line.price, "0.00", line.unit)
		itemIDs = append(itemIDs, itemID)
		invoiceIDs = append(invoiceIDs, invoiceID)
		var invoiceItemID int64
		if err := conn.QueryRow(context.Background(), `INSERT INTO invoice_items
            (invoice_id,product_reference,product_name,product_unit,quantity,unit_price_cents,
             vat_rate,line_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents)
            SELECT $1,product_reference,product_name,product_unit,quantity,unit_price_cents,
                   vat_rate,line_ht_exact_cents,ROUND(line_ht_exact_cents,0),0,ROUND(line_ht_exact_cents,0)
            FROM order_items WHERE id=$2 RETURNING id`, invoiceID, itemID).Scan(&invoiceItemID); err != nil {
			t.Fatalf("create historical InvoiceItem %s: %v", line.unit, err)
		}
		invoiceItemIDs = append(invoiceItemIDs, invoiceItemID)
		_ = orderID
	}

	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 71)).Run(); err != nil {
		t.Fatalf("migrate through 071: %v", err)
	}
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 71)).Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	for index, line := range history {
		assertLegacyPricingSnapshot(t, conn, "order_items", itemIDs[index], line)
		assertLegacyPricingSnapshot(t, conn, "invoice_items", invoiceItemIDs[index], line)
	}
	var applied int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations
		WHERE version='071_add_quantity_v2_foundation'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 071 applications=%d err=%v", applied, err)
	}

	orderID := createQuantityV2Order(t, conn, fixture.individualID)
	var defaultModel string
	if err := conn.QueryRow(context.Background(), `INSERT INTO order_items
		(order_id,product_reference,product_name,quantity,unit_price_cents,line_total_cents,
		 product_unit,vat_rate,line_ht_exact_cents)
		VALUES($1,'CURRENT-LEGACY','Current checkout',1.500,3500,5250,'KG',0,5250.000)
		RETURNING pricing_model::text`, orderID).Scan(&defaultModel); err != nil || defaultModel != "LEGACY" {
		t.Fatalf("current Checkout-compatible LEGACY default=%q err=%v", defaultModel, err)
	}
	insertV2OrderLine(t, conn, orderID, "KG", "2.000", "1.500", "10500.000", true)
	insertV2OrderLine(t, conn, orderID, "PIECE", "2.000", "", "7000.000", true)
	insertV2OrderLine(t, conn, orderID, "KG", "0.500", "1.500", "2625.000", false)
	insertV2OrderLine(t, conn, orderID, "KG", "2.000", "", "7000.000", false)
	insertV2OrderLine(t, conn, orderID, "G", "2.000", "", "7000.000", false)
	insertV2OrderLine(t, conn, orderID, "KG", "2.000", "1.500", "7000.000", false)
	insertV2InvoiceLine(t, conn, invoiceIDs[0], "KG", "2.000", "1.500", "10500.000", true)
	insertV2InvoiceLine(t, conn, invoiceIDs[0], "ML", "2.000", "", "7000.000", false)
}

func insertV2InvoiceLine(t *testing.T, conn *pgx.Conn, invoiceID int64, unit, quantity, weight, exact string, valid bool) {
	t.Helper()
	var weightValue any
	if weight != "" {
		weightValue = weight
	}
	_, err := conn.Exec(context.Background(), `INSERT INTO invoice_items
        (invoice_id,product_reference,product_name,quantity,unit_price_cents,product_unit,vat_rate,
         line_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents,pricing_model,package_weight_kg)
        VALUES($1,$2,'Quantity V2',$3::NUMERIC,3500,$4,0,$5::NUMERIC,
               ROUND($5::NUMERIC,0),0,ROUND($5::NUMERIC,0),'PACKAGE_V2',$6::NUMERIC)`,
		invoiceID, fmt.Sprintf("IQV2-%s-%s-%s-%s", unit, quantity, weight, exact), quantity, unit, exact, weightValue)
	if valid && err != nil {
		t.Fatalf("valid V2 Invoice line rejected unit=%s quantity=%s weight=%s exact=%s: %v", unit, quantity, weight, exact, err)
	}
	if !valid && err == nil {
		t.Fatalf("invalid V2 Invoice line accepted unit=%s quantity=%s weight=%s exact=%s", unit, quantity, weight, exact)
	}
}

func assertLegacyPricingSnapshot(t *testing.T, conn *pgx.Conn, table string, id int64, want struct {
	unit, quantity, exact string
	price                 int
}) {
	t.Helper()
	var model, unit, quantity, exact string
	var weight *string
	query := fmt.Sprintf(`SELECT pricing_model::text,package_weight_kg::text,product_unit::text,
        quantity::text,line_ht_exact_cents::text FROM %s WHERE id=$1`, pgx.Identifier{table}.Sanitize())
	if err := conn.QueryRow(context.Background(), query, id).Scan(&model, &weight, &unit, &quantity, &exact); err != nil {
		t.Fatal(err)
	}
	if model != "LEGACY" || weight != nil || unit != want.unit || quantity != want.quantity || exact != want.exact {
		t.Fatalf("%s id=%d got model=%s weight=%v unit=%s quantity=%s exact=%s want exact=%s",
			table, id, model, weight, unit, quantity, exact, want.exact)
	}
}

func createQuantityV2Order(t *testing.T, conn *pgx.Conn, userID int64) int64 {
	t.Helper()
	var orderID int64
	stamp := time.Now().UnixNano()
	if err := conn.QueryRow(context.Background(), `INSERT INTO orders
        (order_number,customer_user_id,created_by_user_id,status,payment_mode,payment_status,
         planned_delivery_date,delivery_address,delivery_postal_code,delivery_locality,delivery_country,
         idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,
         total_ttc_cents,total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents)
		VALUES($1,$2,$2,'VALIDATED','DELIVERY','PENDING',CURRENT_DATE,'Street','1000','City','CH',
               $3,$4,0,0,0,0,'CENT','CENT',0) RETURNING id`,
		fmt.Sprintf("FS-20260917-%06d", stamp%1_000_000), userID, fmt.Sprintf("qv2-%d", stamp), make([]byte, 32)).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	return orderID
}

func insertV2OrderLine(t *testing.T, conn *pgx.Conn, orderID int64, unit, quantity, weight, exact string, valid bool) {
	t.Helper()
	var weightValue any
	if weight != "" {
		weightValue = weight
	}
	_, err := conn.Exec(context.Background(), `INSERT INTO order_items
		(order_id,product_reference,product_name,quantity,unit_price_cents,line_total_cents,
         product_unit,vat_rate,line_ht_exact_cents,pricing_model,package_weight_kg)
		VALUES($1,$2,'Quantity V2',$3::NUMERIC,3500,ROUND($5::NUMERIC,0),$4,0,$5::NUMERIC,'PACKAGE_V2',$6::NUMERIC)`,
		orderID, fmt.Sprintf("QV2-%s-%s-%s-%s", unit, quantity, weight, exact), quantity, unit, exact, weightValue)
	if valid && err != nil {
		t.Fatalf("valid V2 line rejected unit=%s quantity=%s weight=%s exact=%s: %v", unit, quantity, weight, exact, err)
	}
	if !valid && err == nil {
		t.Fatalf("invalid V2 line accepted unit=%s quantity=%s weight=%s exact=%s", unit, quantity, weight, exact)
	}
}
