package migrations_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/migrations"

	"github.com/jackc/pgx/v5"
)

// Les fixtures historiques volontairement incohérentes exercent le preflight de migration. Chaque
// échec doit annuler toute matérialisation plutôt que laisser un historique partiellement converti.
func TestClaimReplacementsMaterializationMigrationPostgreSQL(t *testing.T) {
	conn, schema := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 68)
	fixture := newReplacementMigrationFixture(t, conn)
	instant := time.Date(2026, 9, 15, 12, 0, 0, 500_000_000, time.UTC)

	individualOrder, individualItem, individualProduct := fixture.createOrder(t,
		fixture.individualID, nil, fixture.individualID, "2.000", "PIECE", "Individual Street", "1001", "Lausanne", "CH")
	individualOutcome := fixture.acceptedOutcome(t, individualOrder, individualItem, "2.000", instant)

	companyOrder, companyItem, companyProduct := fixture.createOrder(t,
		fixture.mainID, &fixture.companyID, fixture.mainID, "3.250", "KG", "Company Street", "8001", "Zurich", "CH")
	companyOutcome := fixture.acceptedOutcome(t, companyOrder, companyItem, "3.250", instant.Add(time.Second))

	employeeOrder, employeeItem, employeeProduct := fixture.createOrder(t,
		fixture.mainID, &fixture.companyID, fixture.employeeID, "1.500", "KG", "Employee Street", "3001", "Bern", "CH")
	employeeOutcome := fixture.acceptedOutcome(t, employeeOrder, employeeItem, "1.500", instant.Add(2*time.Second))
	if _, err := conn.Exec(context.Background(), `UPDATE users SET active=FALSE WHERE id=$1`, fixture.adminID); err != nil {
		t.Fatalf("deactivate historical Admin: %v", err)
	}

	stockBefore := fixture.stockSnapshot(t)
	movementCountBefore := fixture.stockMovementCount(t)

	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 69))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate through 069: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	var applied int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations
		WHERE version='069_materialize_claim_replacements'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 069 application count=%d err=%v", applied, err)
	}

	assertReplacementSchema(t, conn, schema)
	assertReplacementEnums(t, conn)
	assertReplacementBackfill(t, conn, individualOutcome, individualProduct, "2.000", "PIECE",
		"Individual Street", "1001", "Lausanne", instant, fixture.adminID)
	assertReplacementBackfill(t, conn, companyOutcome, companyProduct, "3.250", "KG",
		"Company Street", "8001", "Zurich", instant.Add(time.Second), fixture.adminID)
	assertReplacementBackfill(t, conn, employeeOutcome, employeeProduct, "1.500", "KG",
		"Employee Street", "3001", "Bern", instant.Add(2*time.Second), fixture.adminID)

	if after := fixture.stockSnapshot(t); after != stockBefore {
		t.Fatalf("Stock changed during backfill: before=%q after=%q", stockBefore, after)
	}
	if after := fixture.stockMovementCount(t); after != movementCountBefore {
		t.Fatalf("Stock movements changed during backfill: before=%d after=%d", movementCountBefore, after)
	}

	assertReplacementConstraints(t, conn, fixture, individualOutcome, companyOutcome)
	assertReplacementProductGuard(t, conn, fixture, individualOutcome, individualProduct)
	assertReplacementStockMovementSchema(t, conn, fixture, companyOutcome, employeeOutcome, companyItem)
	assertReplacementCreditSettlementRegression(t, conn, schema)
}

func TestClaimReplacementsMaterializationMigrationWithoutOutcomesPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 68)
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 69)).Run(); err != nil {
		t.Fatalf("migrate empty REPLACEMENT history: %v", err)
	}
	var replacements, events, guards, movements int
	if err := conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM replacements),
		(SELECT COUNT(*) FROM replacement_events),
		(SELECT COUNT(*) FROM active_replacement_products),
		(SELECT COUNT(*) FROM stock_movements WHERE replacement_id IS NOT NULL)`).
		Scan(&replacements, &events, &guards, &movements); err != nil {
		t.Fatal(err)
	}
	if replacements != 0 || events != 0 || guards != 0 || movements != 0 {
		t.Fatalf("unexpected empty backfill state=%d/%d/%d/%d", replacements, events, guards, movements)
	}
}

func TestClaimReplacementsMaterializationPreflightRollbackPostgreSQL(t *testing.T) {
	tests := []struct {
		name     string
		prepare  func(*testing.T, *replacementMigrationFixture, int64, int64, int64)
		fragment string
	}{
		{
			name: "legacy Replacement",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, productID int64) {
				var claimID int64
				if err := fixture.conn.QueryRow(context.Background(), `INSERT INTO claims
					(order_id,order_item_id,reason,status,claimed_quantity,created_by_admin_user_id)
					VALUES($1,$2,'QUALITY_PROBLEM','OPEN',1.000,$3) RETURNING id`, orderID, itemID, fixture.adminID).Scan(&claimID); err != nil {
					t.Fatal(err)
				}
				if _, err := fixture.conn.Exec(context.Background(), `INSERT INTO replacements
					(claim_id,order_id,order_item_id,product_id,product_reference,product_name,
					 claimed_quantity,replacement_quantity,created_by_user_id)
					VALUES($1,$2,$3,$4,'LEGACY','Legacy',1.000,1.000,$5)`,
					claimID, orderID, itemID, productID, fixture.adminID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "legacy Replacement row exists",
		},
		{
			name: "Claim not accepted",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claims SET
					status='OPEN',resolved_at=NULL,resolved_by_admin_user_id=NULL,decision_comment=NULL
					WHERE id=(SELECT claim_id FROM claim_outcomes WHERE id=$1)`, outcomeID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "belongs to an invalid Claim",
		},
		{
			name: "non Admin author",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claims SET resolved_by_admin_user_id=$2
					WHERE id=(SELECT claim_id FROM claim_outcomes WHERE id=$1)`, outcomeID, fixture.individualID); err != nil {
					t.Fatal(err)
				}
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claim_outcomes SET created_by_admin_user_id=$2 WHERE id=$1`, outcomeID, fixture.individualID); err != nil {
					t.Fatal(err)
				}
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claim_events SET created_by_admin_user_id=$2
					WHERE claim_id=(SELECT claim_id FROM claim_outcomes WHERE id=$1) AND event_type='ACCEPTED'`, outcomeID, fixture.individualID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "invalid Admin author",
		},
		{
			name: "missing Admin author",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `ALTER TABLE claims DROP CONSTRAINT fk_claim_resolved_by_admin;
					ALTER TABLE claim_outcomes DROP CONSTRAINT fk_claim_outcome_created_by_admin;
					ALTER TABLE claim_events DROP CONSTRAINT fk_claim_event_created_by_admin`); err != nil {
					t.Fatal(err)
				}
				missingID := fixture.adminID + 999999
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claims SET resolved_by_admin_user_id=$2
					WHERE id=(SELECT claim_id FROM claim_outcomes WHERE id=$1)`, outcomeID, missingID); err != nil {
					t.Fatal(err)
				}
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claim_outcomes SET created_by_admin_user_id=$2 WHERE id=$1`, outcomeID, missingID); err != nil {
					t.Fatal(err)
				}
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claim_events SET created_by_admin_user_id=$2
					WHERE claim_id=(SELECT claim_id FROM claim_outcomes WHERE id=$1) AND event_type='ACCEPTED'`, outcomeID, missingID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "invalid Admin author",
		},
		{
			name: "different timestamp",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claim_outcomes SET created_at=created_at+INTERVAL '1 second' WHERE id=$1`, outcomeID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "differs from Claim resolution",
		},
		{
			name: "missing ACCEPTED event",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `DELETE FROM claim_events
					WHERE claim_id=(SELECT claim_id FROM claim_outcomes WHERE id=$1) AND event_type='ACCEPTED'`, outcomeID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "no coherent ACCEPTED event",
		},
		{
			name: "multiple ACCEPTED events",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `INSERT INTO claim_events
					(claim_id,event_type,created_by_admin_user_id,created_at)
					SELECT claim_id,'ACCEPTED',created_by_admin_user_id,created_at FROM claim_outcomes WHERE id=$1`, outcomeID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "no coherent ACCEPTED event",
		},
		{
			name: "incoherent ACCEPTED event",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claim_events SET created_at=created_at+INTERVAL '1 second'
					WHERE claim_id=(SELECT claim_id FROM claim_outcomes WHERE id=$1) AND event_type='ACCEPTED'`, outcomeID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "no coherent ACCEPTED event",
		},
		{
			name: "OrderItem from another Order",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				otherOrder, otherItem, _ := fixture.createOrder(t,
					fixture.individualID, nil, fixture.individualID, "10.000", "KG", "Other", "2000", "Other", "CH")
				_ = otherOrder
				if _, err := fixture.conn.Exec(context.Background(), `ALTER TABLE claims DROP CONSTRAINT fk_claim_order_item`); err != nil {
					t.Fatal(err)
				}
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE claims SET order_item_id=$2
					WHERE id=(SELECT claim_id FROM claim_outcomes WHERE id=$1)`, outcomeID, otherItem); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "no coherent Order and OrderItem",
		},
		{
			name: "quantity exceeds OrderItem",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				fixture.acceptedOutcome(t, orderID, itemID, "11.000", fixture.instant)
			},
			fragment: "invalid quantity",
		},
		{
			name: "fractional PIECE",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items SET product_unit='PIECE' WHERE id=$1`, itemID); err != nil {
					t.Fatal(err)
				}
				fixture.acceptedOutcome(t, orderID, itemID, "1.500", fixture.instant)
			},
			fragment: "invalid quantity",
		},
		{
			name: "null Product",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, productID int64) {
				fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `DELETE FROM products WHERE id=$1`, productID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "no reconstructible Product",
		},
		{
			name: "absent Product",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `ALTER TABLE order_items DROP CONSTRAINT fk_order_item_product`); err != nil {
					t.Fatal(err)
				}
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items SET product_id=-999999 WHERE id=$1`, itemID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "no reconstructible Product",
		},
		{
			name: "invalid Product snapshot",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items SET product_name='' WHERE id=$1`, itemID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "incomplete Product snapshots",
		},
		{
			name: "invalid delivery snapshot",
			prepare: func(t *testing.T, fixture *replacementMigrationFixture, orderID, itemID, _ int64) {
				fixture.acceptedOutcome(t, orderID, itemID, "1.000", fixture.instant)
				if _, err := fixture.conn.Exec(context.Background(), `UPDATE orders SET delivery_address='' WHERE id=$1`, orderID); err != nil {
					t.Fatal(err)
				}
			},
			fragment: "incomplete delivery snapshots",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conn, schema := claimsMigrationDatabase(t)
			runCreditMigrationsThrough(t, conn, 68)
			fixture := newReplacementMigrationFixture(t, conn)
			orderID, itemID, productID := fixture.createOrder(t,
				fixture.individualID, nil, fixture.individualID, "10.000", "KG", "Street", "1000", "City", "CH")
			test.prepare(t, fixture, orderID, itemID, productID)
			assertReplacementMigrationRejected(t, conn, schema, test.fragment)
		})
	}
}

type replacementMigrationFixture struct {
	*creditMigrationFixture
	productSequence int64
}

func newReplacementMigrationFixture(t *testing.T, conn *pgx.Conn) *replacementMigrationFixture {
	t.Helper()
	return &replacementMigrationFixture{creditMigrationFixture: newCreditMigrationFixture(t, conn)}
}

func (fixture *replacementMigrationFixture) createOrder(
	t *testing.T,
	customerID int64,
	companyID *int64,
	createdByID int64,
	quantity, unit, address, postalCode, locality, country string,
) (int64, int64, int64) {
	t.Helper()
	productID := fixture.createProduct(t, unit)
	orderID, itemID := fixture.createOrderWithoutInvoice(t, customerID, companyID, createdByID, quantity, 225, "8.10", unit)
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE orders SET
		delivery_address=$2,delivery_postal_code=$3,delivery_locality=$4,delivery_country=$5
		WHERE id=$1`, orderID, address, postalCode, locality, country); err != nil {
		t.Fatalf("update Order delivery snapshot: %v", err)
	}
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items SET
		product_id=$2,product_reference=$3,product_name=$4,product_unit=$5
		WHERE id=$1`, itemID, productID,
		fmt.Sprintf("SNAP-%d-%d", fixture.stamp, fixture.productSequence),
		fmt.Sprintf("Snapshot product %d", fixture.productSequence), unit); err != nil {
		t.Fatalf("attach Product to OrderItem: %v", err)
	}
	return orderID, itemID, productID
}

func (fixture *replacementMigrationFixture) createProduct(t *testing.T, unit string) int64 {
	t.Helper()
	fixture.productSequence++
	ctx := context.Background()
	suffix := fmt.Sprintf("%d-%d", fixture.stamp, fixture.productSequence)
	var categoryID, subcategoryID, taxID, productID int64
	if err := fixture.conn.QueryRow(ctx, `INSERT INTO categories(name,customer_type)
		VALUES($1,'INDIVIDUAL') RETURNING id`, "Replacement category "+suffix).Scan(&categoryID); err != nil {
		t.Fatalf("create Category: %v", err)
	}
	if err := fixture.conn.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,customer_type)
		VALUES($1,$2,'INDIVIDUAL') RETURNING id`, categoryID, "Replacement subcategory "+suffix).Scan(&subcategoryID); err != nil {
		t.Fatalf("create Subcategory: %v", err)
	}
	if err := fixture.conn.QueryRow(ctx, `SELECT id FROM tax_categories WHERE rate=8.10 ORDER BY id LIMIT 1`).Scan(&taxID); err != nil {
		t.Fatalf("load Tax Category: %v", err)
	}
	if err := fixture.conn.QueryRow(ctx, `INSERT INTO products
		(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock)
		VALUES($1,$2,$3,$4,225,$5,$6,0) RETURNING id`,
		"REPL-"+suffix, "Replacement product "+suffix, categoryID, subcategoryID, unit, taxID).Scan(&productID); err != nil {
		t.Fatalf("create Product: %v", err)
	}
	if _, err := fixture.conn.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,100.000)`, productID); err != nil {
		t.Fatalf("create Stock: %v", err)
	}
	return productID
}

func (fixture *replacementMigrationFixture) acceptedOutcome(t *testing.T, orderID, itemID int64, quantity string, instant time.Time) int64 {
	t.Helper()
	return fixture.creditMigrationFixture.acceptedOutcome(t, orderID, itemID, quantity, "REPLACEMENT", instant)
}

func (fixture *replacementMigrationFixture) stockSnapshot(t *testing.T) string {
	t.Helper()
	var snapshot string
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COALESCE(
		STRING_AGG(id::text||':'||product_id::text||':'||quantity::text||':'||updated_at::text,',' ORDER BY id),'')
		FROM stocks`).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func (fixture *replacementMigrationFixture) stockMovementCount(t *testing.T) int {
	t.Helper()
	var count int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM stock_movements`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func assertReplacementBackfill(
	t *testing.T,
	conn *pgx.Conn,
	outcomeID, productID int64,
	quantity, unit, address, postalCode, locality string,
	createdAt time.Time,
	adminID int64,
) {
	t.Helper()
	var replacementID, gotProduct, author int64
	var outcomeType, reference, name, gotUnit, gotQuantity string
	var gotAddress, gotPostalCode, gotLocality, country, status string
	var gotCreated, updated time.Time
	var planned *time.Time
	if err := conn.QueryRow(context.Background(), `SELECT
		id,outcome_type,product_id,product_reference,product_name,product_unit,quantity::text,
		delivery_address,delivery_postal_code,delivery_locality,delivery_country,status,
		created_by_admin_user_id,created_at,updated_at,planned_delivery_date
		FROM replacements WHERE claim_outcome_id=$1`, outcomeID).Scan(
		&replacementID, &outcomeType, &gotProduct, &reference, &name, &gotUnit, &gotQuantity,
		&gotAddress, &gotPostalCode, &gotLocality, &country, &status,
		&author, &gotCreated, &updated, &planned,
	); err != nil {
		t.Fatalf("load Replacement outcome %d: %v", outcomeID, err)
	}
	if replacementID <= 0 || outcomeType != "REPLACEMENT" || gotProduct != productID ||
		reference == "" || name == "" || gotUnit != unit || gotQuantity != quantity ||
		gotAddress != address || gotPostalCode != postalCode || gotLocality != locality || country != "CH" ||
		status != "PENDING" || author != adminID || !gotCreated.Equal(createdAt) || !updated.Equal(createdAt) || planned != nil {
		t.Fatalf("Replacement mismatch id=%d outcome=%s product=%d snapshots=%q/%q/%s quantity=%s address=%q/%q/%q/%q status=%s author=%d dates=%s/%s planned=%v",
			replacementID, outcomeType, gotProduct, reference, name, gotUnit, gotQuantity,
			gotAddress, gotPostalCode, gotLocality, country, status, author, gotCreated, updated, planned)
	}
	var eventCount, guardCount int
	if err := conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$1 AND event_type='CREATED'
		 AND admin_user_id=$2 AND created_at=$3),
		(SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1 AND product_id=$4)`,
		replacementID, adminID, createdAt, productID).Scan(&eventCount, &guardCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 1 || guardCount != 1 {
		t.Fatalf("Replacement event/guard count=%d/%d", eventCount, guardCount)
	}
}

func assertReplacementSchema(t *testing.T, conn *pgx.Conn, schema string) {
	t.Helper()
	wantColumns := []string{
		"claim_outcome_id", "created_at", "created_by_admin_user_id", "delivered_at", "delivered_by_admin_user_id",
		"delivery_address", "delivery_country", "delivery_locality", "delivery_postal_code", "id", "outcome_type",
		"planned_delivery_date", "prepared_at", "prepared_by_admin_user_id", "product_id", "product_name",
		"product_reference", "product_unit", "quantity", "status", "updated_at",
	}
	var columns []string
	rows, err := conn.Query(context.Background(), `SELECT column_name FROM information_schema.columns
		WHERE table_schema=$1 AND table_name='replacements' ORDER BY column_name`, schema)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var column string
		if err = rows.Scan(&column); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		columns = append(columns, column)
	}
	rows.Close()
	if strings.Join(columns, ",") != strings.Join(wantColumns, ",") {
		t.Fatalf("Replacement columns=%v", columns)
	}
	for _, name := range []string{
		"uq_replacements_claim_outcome", "fk_replacement_claim_outcome_type", "chk_replacement_outcome_type",
		"fk_replacement_product", "fk_replacement_created_by_admin", "fk_replacement_prepared_by_admin",
		"fk_replacement_delivered_by_admin", "chk_replacement_quantity", "chk_replacement_quantity_unit",
		"chk_replacement_active_product", "chk_replacement_status_lifecycle", "chk_replacement_timestamp_order",
		"fk_replacement_event_replacement", "fk_replacement_event_admin", "uq_replacement_event_type",
		"fk_active_replacement_product_replacement", "fk_active_replacement_product_product",
		"fk_stock_movement_replacement", "chk_stock_movement_replacement_source",
	} {
		var count int
		if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM pg_constraint WHERE conname=$1`, name).Scan(&count); err != nil || count != 1 {
			t.Fatalf("constraint %s count=%d err=%v", name, count, err)
		}
	}
	for _, name := range []string{
		"idx_replacements_status_created_id", "idx_replacements_product_id",
		"idx_replacement_events_replacement_created_id", "idx_active_replacement_products_product_id",
		"uq_stock_movements_replacement_id",
	} {
		var count int
		if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM pg_indexes WHERE schemaname=$1 AND indexname=$2`, schema, name).Scan(&count); err != nil || count != 1 {
			t.Fatalf("index %s count=%d err=%v", name, count, err)
		}
	}
}

func assertReplacementEnums(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	for enumName, expected := range map[string][]string{
		"replacement_status":     {"PENDING", "PREPARED", "DELIVERED"},
		"replacement_event_type": {"CREATED", "PREPARED", "DELIVERED"},
	} {
		rows, err := conn.Query(context.Background(), `SELECT value.enumlabel
			FROM pg_enum AS value JOIN pg_type AS enum_type ON enum_type.oid=value.enumtypid
			WHERE enum_type.typname=$1 ORDER BY value.enumsortorder`, enumName)
		if err != nil {
			t.Fatal(err)
		}
		var values []string
		for rows.Next() {
			var value string
			if err = rows.Scan(&value); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			values = append(values, value)
		}
		rows.Close()
		if strings.Join(values, ",") != strings.Join(expected, ",") {
			t.Fatalf("enum %s=%v", enumName, values)
		}
	}
	var stockValues []string
	rows, err := conn.Query(context.Background(), `SELECT value.enumlabel
		FROM pg_enum AS value JOIN pg_type AS enum_type ON enum_type.oid=value.enumtypid
		WHERE enum_type.typname='stock_movement_type' ORDER BY value.enumsortorder`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		if err = rows.Scan(&value); err != nil {
			t.Fatal(err)
		}
		stockValues = append(stockValues, value)
	}
	for _, expected := range []string{"RECEIPT", "SALE", "ADJUSTMENT", "LOSS", "RETURN", "REPLACEMENT"} {
		if !containsSettlementValue(stockValues, expected) {
			t.Fatalf("stock_movement_type missing %s: %v", expected, stockValues)
		}
	}
}

func assertReplacementConstraints(t *testing.T, conn *pgx.Conn, fixture *replacementMigrationFixture, outcomeA, outcomeB int64) {
	t.Helper()
	base := `INSERT INTO replacements
		(claim_outcome_id,outcome_type,product_id,product_reference,product_name,product_unit,quantity,
		 delivery_address,delivery_postal_code,delivery_locality,delivery_country,created_by_admin_user_id)
		SELECT $1,$2,product_id,'R','N',$3,$4,'A','1','L','CH',created_by_admin_user_id
		FROM replacements WHERE claim_outcome_id=$5`
	assertStatementRejected(t, conn, base, outcomeA, "CREDIT_NOTE", "KG", "1.000", outcomeB)
	assertStatementRejected(t, conn, base, outcomeA, "REPLACEMENT", "KG", "1.000", outcomeB)
	assertStatementRejected(t, conn, base, -999999, "REPLACEMENT", "KG", "1.000", outcomeB)
	assertStatementRejected(t, conn, base, outcomeA, "REPLACEMENT", "KG", "0.000", outcomeB)
	assertStatementRejected(t, conn, base, outcomeA, "REPLACEMENT", "PIECE", "1.500", outcomeB)

	var replacementID int64
	if err := conn.QueryRow(context.Background(), `SELECT id FROM replacements WHERE claim_outcome_id=$1`, outcomeA).Scan(&replacementID); err != nil {
		t.Fatal(err)
	}
	assertStatementRejected(t, conn, `UPDATE replacements SET planned_delivery_date=CURRENT_DATE WHERE id=$1`, replacementID)
	assertStatementRejected(t, conn, `UPDATE replacements SET status='PREPARED' WHERE id=$1`, replacementID)
	assertStatementRejected(t, conn, `UPDATE replacements SET status='DELIVERED' WHERE id=$1`, replacementID)
	assertStatementRejected(t, conn, `UPDATE replacements SET updated_at=created_at-INTERVAL '1 second' WHERE id=$1`, replacementID)
	assertStatementRejected(t, conn, `INSERT INTO replacement_events(replacement_id,event_type,admin_user_id)
		VALUES($1,'CREATED',$2)`, replacementID, fixture.adminID)
	assertStatementRejected(t, conn, `INSERT INTO replacement_events(replacement_id,event_type,admin_user_id)
		VALUES(-999999,'PREPARED',$1)`, fixture.adminID)
	assertStatementRejected(t, conn, `INSERT INTO replacement_events(replacement_id,event_type,admin_user_id)
		VALUES($1,'PREPARED',-999999)`, replacementID)
}

func assertReplacementProductGuard(t *testing.T, conn *pgx.Conn, fixture *replacementMigrationFixture, outcomeID, productID int64) {
	t.Helper()
	ctx := context.Background()
	var replacementID int64
	if err := conn.QueryRow(ctx, `SELECT id FROM replacements WHERE claim_outcome_id=$1`, outcomeID).Scan(&replacementID); err != nil {
		t.Fatal(err)
	}
	assertStatementRejected(t, conn, `DELETE FROM products WHERE id=$1`, productID)
	if _, err := conn.Exec(ctx, `DELETE FROM active_replacement_products WHERE replacement_id=$1`, replacementID); err != nil {
		t.Fatalf("delete active guard: %v", err)
	}
	var guards int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1 AND product_id=$2`, replacementID, productID).Scan(&guards); err != nil || guards != 1 {
		t.Fatalf("active guard restoration count=%d err=%v", guards, err)
	}
	if _, err := conn.Exec(ctx, `UPDATE replacements SET
		status='PREPARED',planned_delivery_date=CURRENT_DATE,
		prepared_by_admin_user_id=$2,prepared_at=created_at+INTERVAL '1 second',updated_at=created_at+INTERVAL '1 second'
		WHERE id=$1`, replacementID, fixture.adminID); err != nil {
		t.Fatalf("prepare Replacement fixture: %v", err)
	}
	assertStatementRejected(t, conn, `DELETE FROM products WHERE id=$1`, productID)
	if _, err := conn.Exec(ctx, `UPDATE replacements SET
		status='DELIVERED',delivered_by_admin_user_id=$2,
		delivered_at=created_at+INTERVAL '2 seconds',updated_at=created_at+INTERVAL '2 seconds'
		WHERE id=$1`, replacementID, fixture.adminID); err != nil {
		t.Fatalf("deliver Replacement fixture: %v", err)
	}
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1`, replacementID).Scan(&guards); err != nil || guards != 0 {
		t.Fatalf("delivered guard count=%d err=%v", guards, err)
	}
	if _, err := conn.Exec(ctx, `DELETE FROM products WHERE id=$1`, productID); err != nil {
		t.Fatalf("delete delivered Replacement Product: %v", err)
	}
	var gotProduct *int64
	var reference, name, unit string
	if err := conn.QueryRow(ctx, `SELECT product_id,product_reference,product_name,product_unit
		FROM replacements WHERE id=$1`, replacementID).Scan(&gotProduct, &reference, &name, &unit); err != nil {
		t.Fatal(err)
	}
	if gotProduct != nil || reference == "" || name == "" || unit != "PIECE" {
		t.Fatalf("delivered Product history=%v/%q/%q/%q", gotProduct, reference, name, unit)
	}
}

func assertReplacementStockMovementSchema(
	t *testing.T,
	conn *pgx.Conn,
	fixture *replacementMigrationFixture,
	outcomeA, outcomeB, orderItemID int64,
) {
	t.Helper()
	ctx := context.Background()
	var replacementA, replacementB, productA, productB int64
	if err := conn.QueryRow(ctx, `SELECT id,product_id FROM replacements WHERE claim_outcome_id=$1`, outcomeA).Scan(&replacementA, &productA); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `SELECT id,product_id FROM replacements WHERE claim_outcome_id=$1`, outcomeB).Scan(&replacementB, &productB); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO stock_movements
		(product_id,product_reference,product_name,movement_type,quantity,quantity_before,quantity_after,
		 created_by,replacement_id,order_item_id)
		VALUES($1,'R','N',$2,1.000,10.000,9.000,$3,$4,$5)`
	if _, err := conn.Exec(ctx, insert, productA, "REPLACEMENT", fixture.adminID, replacementA, nil); err != nil {
		t.Fatalf("valid Replacement Stock movement: %v", err)
	}
	assertStatementRejected(t, conn, insert, productA, "REPLACEMENT", fixture.adminID, replacementA, nil)
	if _, err := conn.Exec(ctx, insert, productB, "REPLACEMENT", fixture.adminID, replacementB, nil); err != nil {
		t.Fatalf("second Replacement Stock movement: %v", err)
	}
	assertStatementRejected(t, conn, insert, productB, "REPLACEMENT", fixture.adminID, nil, nil)
	assertStatementRejected(t, conn, insert, productB, "REPLACEMENT", fixture.adminID, replacementB, orderItemID)
	assertStatementRejected(t, conn, insert, productB, "SALE", fixture.adminID, replacementB, nil)
	if _, err := conn.Exec(ctx, insert, productB, "SALE", fixture.adminID, nil, orderItemID); err != nil {
		t.Fatalf("valid SALE movement: %v", err)
	}
	for _, movementType := range []string{"RECEIPT", "ADJUSTMENT", "LOSS", "RETURN"} {
		if _, err := conn.Exec(ctx, insert, productB, movementType, fixture.adminID, nil, nil); err != nil {
			t.Fatalf("valid historical movement %s: %v", movementType, err)
		}
	}
}

func assertReplacementCreditSettlementRegression(t *testing.T, conn *pgx.Conn, schema string) {
	t.Helper()
	for _, table := range []string{"credit_notes", "credit_note_usages", "invoices"} {
		var count int
		if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM information_schema.tables
			WHERE table_schema=$1 AND table_name=$2`, schema, table).Scan(&count); err != nil || count != 1 {
			t.Fatalf("settlement table %s count=%d err=%v", table, count, err)
		}
	}
	for _, column := range []string{"credit_applied_cents", "amount_due_cents"} {
		var count int
		if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema=$1 AND table_name='invoices' AND column_name=$2`, schema, column).Scan(&count); err != nil || count != 1 {
			t.Fatalf("Invoice settlement column %s count=%d err=%v", column, count, err)
		}
	}
}

func assertReplacementMigrationRejected(t *testing.T, conn *pgx.Conn, schema, fragment string) {
	t.Helper()
	err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 69)).Run()
	if err == nil || !strings.Contains(err.Error(), fragment) {
		t.Fatalf("migration error=%v, want %q", err, fragment)
	}
	var applied int
	if err = conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations
		WHERE version='069_materialize_claim_replacements'`).Scan(&applied); err != nil || applied != 0 {
		t.Fatalf("migration 069 unexpectedly applied count=%d err=%v", applied, err)
	}
	for _, table := range []string{"replacement_events", "active_replacement_products"} {
		var count int
		if err = conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM information_schema.tables
			WHERE table_schema=$1 AND table_name=$2`, schema, table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial table %s count=%d err=%v", table, count, err)
		}
	}
	for _, enumName := range []string{"replacement_status", "replacement_event_type"} {
		var count int
		if err = conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM pg_type WHERE typname=$1`, enumName).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial enum %s count=%d err=%v", enumName, count, err)
		}
	}
	var replacementColumn, enumValue int
	if err = conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema=$1 AND table_name='stock_movements' AND column_name='replacement_id'`, schema).Scan(&replacementColumn); err != nil || replacementColumn != 0 {
		t.Fatalf("partial Stock replacement column count=%d err=%v", replacementColumn, err)
	}
	if err = conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM pg_enum AS value
		JOIN pg_type AS enum_type ON enum_type.oid=value.enumtypid
		WHERE enum_type.typname='stock_movement_type' AND value.enumlabel='REPLACEMENT'`).Scan(&enumValue); err != nil || enumValue != 0 {
		t.Fatalf("partial Stock enum count=%d err=%v", enumValue, err)
	}
	var oldClaim, newOutcome int
	if err = conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name='replacements' AND column_name='claim_id'),
		(SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name='replacements' AND column_name='claim_outcome_id')`, schema).
		Scan(&oldClaim, &newOutcome); err != nil || oldClaim != 1 || newOutcome != 0 {
		t.Fatalf("legacy Replacement schema claim/outcome=%d/%d err=%v", oldClaim, newOutcome, err)
	}
}
