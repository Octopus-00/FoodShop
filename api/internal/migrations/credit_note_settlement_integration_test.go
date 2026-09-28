package migrations_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/migrations"

	"github.com/jackc/pgx/v5"
)

// Le preflight utilise des historiques volontairement incohérents pour vérifier que la migration du
// settlement échoue avant toute modification durable.
func TestCreditNoteSettlementMigrationPostgreSQL(t *testing.T) {
	conn, schema := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 67)
	fixture := newCreditMigrationFixture(t, conn)

	_, _, historicalInvoice := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "10.000", 100, "0", "KG")
	var historicalHT, historicalVAT, historicalTTC string
	if err := conn.QueryRow(context.Background(), `SELECT total_ht_cents::text,total_vat_cents::text,total_ttc_cents::text
		FROM invoices WHERE id=$1`, historicalInvoice).Scan(&historicalHT, &historicalVAT, &historicalTTC); err != nil {
		t.Fatal(err)
	}

	var serverVersion int
	if err := conn.QueryRow(context.Background(), `SELECT current_setting('server_version_num')::INTEGER`).Scan(&serverVersion); err != nil {
		t.Fatal(err)
	}
	if serverVersion < 120000 {
		t.Fatalf("PostgreSQL %d does not support transactional ALTER TYPE ADD VALUE", serverVersion)
	}
	t.Logf("PostgreSQL server_version_num=%d", serverVersion)

	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 68))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate through 068: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	var applied int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations
		WHERE version='068_add_credit_note_settlement'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 068 application count=%d err=%v", applied, err)
	}
	assertCreditNotesSchema(t, conn, schema)
	assertCreditNoteSettlementSchema(t, conn, schema)
	assertCreditNoteSettlementEnums(t, conn)

	assertInvoiceSettlement(t, conn, historicalInvoice, "0", "1000")
	if _, err := conn.Exec(context.Background(), `UPDATE invoices SET credit_applied_cents=600 WHERE id=$1`, historicalInvoice); err != nil {
		t.Fatal(err)
	}
	assertInvoiceSettlement(t, conn, historicalInvoice, "600", "400")
	if _, err := conn.Exec(context.Background(), `UPDATE invoices SET credit_applied_cents=1000 WHERE id=$1`, historicalInvoice); err != nil {
		t.Fatal(err)
	}
	assertInvoiceSettlement(t, conn, historicalInvoice, "1000", "0")
	assertStatementRejected(t, conn, `UPDATE invoices SET credit_applied_cents=1001 WHERE id=$1`, historicalInvoice)
	assertStatementRejected(t, conn, `UPDATE invoices SET credit_applied_cents=-1 WHERE id=$1`, historicalInvoice)

	var currentHT, currentVAT, currentTTC string
	if err := conn.QueryRow(context.Background(), `SELECT total_ht_cents::text,total_vat_cents::text,total_ttc_cents::text
		FROM invoices WHERE id=$1`, historicalInvoice).Scan(&currentHT, &currentVAT, &currentTTC); err != nil {
		t.Fatal(err)
	}
	if currentHT != historicalHT || currentVAT != historicalVAT || currentTTC != historicalTTC {
		t.Fatalf("historical totals changed %s/%s/%s → %s/%s/%s",
			historicalHT, historicalVAT, historicalTTC, currentHT, currentVAT, currentTTC)
	}

	const maximum = "999999999999999999999"
	_, _, largeInvoice := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
	if _, err := conn.Exec(context.Background(), `UPDATE invoices
		SET total_ht_cents=$2::NUMERIC,total_vat_cents=0,total_ttc_cents=$2::NUMERIC,credit_applied_cents=$2::NUMERIC
		WHERE id=$1`, largeInvoice, maximum); err != nil {
		t.Fatalf("large Invoice settlement: %v", err)
	}
	assertInvoiceSettlement(t, conn, largeInvoice, maximum, "0")

	assertCreditNoteSettlementUsages(t, conn, fixture, historicalInvoice, largeInvoice, maximum)
}

func TestCreditNoteSettlementPreflightRollbackPostgreSQL(t *testing.T) {
	conn, schema := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 67)
	fixture := newCreditMigrationFixture(t, conn)
	orderID, itemID, invoiceID := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
	outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", "CREDIT_NOTE", fixture.instant)
	noteID := insertSettlementCreditNote(t, conn, fixture, outcomeID, invoiceID, "100")
	if _, err := conn.Exec(context.Background(), `INSERT INTO credit_note_usages
		(credit_note_id,invoice_id,amount_cents) VALUES($1,$2,1)`, noteID, invoiceID); err != nil {
		t.Fatalf("create historical Credit Note usage: %v", err)
	}

	err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 68)).Run()
	if err == nil || !strings.Contains(err.Error(), "migration 068 preflight failed: historical Credit Note usage exists") {
		t.Fatalf("migration error=%v", err)
	}

	ctx := context.Background()
	var applied int
	if err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations
		WHERE version='068_add_credit_note_settlement'`).Scan(&applied); err != nil || applied != 0 {
		t.Fatalf("migration 068 unexpectedly applied: count=%d err=%v", applied, err)
	}
	var usageType string
	if err = conn.QueryRow(ctx, `SELECT data_type FROM information_schema.columns
		WHERE table_schema=$1 AND table_name='credit_note_usages' AND column_name='amount_cents'`, schema).Scan(&usageType); err != nil || usageType != "integer" {
		t.Fatalf("usage amount type=%q err=%v", usageType, err)
	}
	for _, column := range []string{"credit_applied_cents", "amount_due_cents"} {
		var count int
		if err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema=$1 AND table_name='invoices' AND column_name=$2`, schema, column).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial Invoice column %s count=%d err=%v", column, count, err)
		}
	}
	for _, name := range []string{"uq_credit_note_usages_credit_note_invoice", "idx_credit_note_usages_invoice_id_id"} {
		var count int
		if err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_class WHERE relname=$1`, name).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial object %s count=%d err=%v", name, count, err)
		}
	}
	var enumValue int
	if err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_enum AS value
		JOIN pg_type AS enum_type ON enum_type.oid=value.enumtypid
		WHERE enum_type.typname='order_event_type' AND value.enumlabel='PAYMENT_SETTLED_BY_CREDIT'`).Scan(&enumValue); err != nil || enumValue != 0 {
		t.Fatalf("partial event enum count=%d err=%v", enumValue, err)
	}
}

func assertCreditNoteSettlementSchema(t *testing.T, conn *pgx.Conn, schema string) {
	t.Helper()
	ctx := context.Background()
	var usageColumns []string
	rows, err := conn.Query(ctx, `SELECT column_name FROM information_schema.columns
		WHERE table_schema=$1 AND table_name='credit_note_usages' ORDER BY ordinal_position`, schema)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var column string
		if err = rows.Scan(&column); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		usageColumns = append(usageColumns, column)
	}
	rows.Close()
	wantUsageColumns := []string{"id", "credit_note_id", "invoice_id", "amount_cents", "used_at", "created_by_user_id"}
	if strings.Join(usageColumns, ",") != strings.Join(wantUsageColumns, ",") {
		t.Fatalf("credit_note_usages columns=%v", usageColumns)
	}
	for _, column := range []string{"amount_cents"} {
		var dataType, nullable string
		var precision, scale int
		if err := conn.QueryRow(ctx, `SELECT data_type,is_nullable,numeric_precision,numeric_scale
			FROM information_schema.columns
			WHERE table_schema=$1 AND table_name='credit_note_usages' AND column_name=$2`, schema, column).
			Scan(&dataType, &nullable, &precision, &scale); err != nil || dataType != "numeric" || nullable != "NO" || precision != 21 || scale != 0 {
			t.Fatalf("usage column %s type=%s nullable=%s precision=%d scale=%d err=%v", column, dataType, nullable, precision, scale, err)
		}
	}
	var usageAuthorNullable, usageTimestampNullable, usageTimestampDefault string
	if err := conn.QueryRow(ctx, `SELECT
		(SELECT is_nullable FROM information_schema.columns WHERE table_schema=$1 AND table_name='credit_note_usages' AND column_name='created_by_user_id'),
		(SELECT is_nullable FROM information_schema.columns WHERE table_schema=$1 AND table_name='credit_note_usages' AND column_name='used_at'),
		(SELECT column_default FROM information_schema.columns WHERE table_schema=$1 AND table_name='credit_note_usages' AND column_name='used_at')`, schema).
		Scan(&usageAuthorNullable, &usageTimestampNullable, &usageTimestampDefault); err != nil || usageAuthorNullable != "YES" ||
		usageTimestampNullable != "NO" || !strings.Contains(usageTimestampDefault, "now()") {
		t.Fatalf("usage audit author=%s timestamp=%s default=%q err=%v",
			usageAuthorNullable, usageTimestampNullable, usageTimestampDefault, err)
	}
	for _, name := range []string{
		"fk_credit_note_usage_credit_note", "fk_credit_note_usage_invoice", "fk_credit_note_usage_user",
		"chk_credit_note_usage_amount", "uq_credit_note_usages_credit_note_invoice",
		"chk_invoice_credit_applied_non_negative", "chk_invoice_credit_applied_not_above_total",
		"chk_invoice_amount_due_non_negative",
	} {
		var count int
		if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_constraint WHERE conname=$1`, name).Scan(&count); err != nil || count != 1 {
			t.Fatalf("constraint %s count=%d err=%v", name, count, err)
		}
	}
	var uniqueDefinition string
	if err := conn.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conname='uq_credit_note_usages_credit_note_invoice'`).Scan(&uniqueDefinition); err != nil || uniqueDefinition != "UNIQUE (credit_note_id, invoice_id)" {
		t.Fatalf("usage unique=%q err=%v", uniqueDefinition, err)
	}
	var indexDefinition string
	if err := conn.QueryRow(ctx, `SELECT indexdef FROM pg_indexes
		WHERE schemaname=$1 AND indexname='idx_credit_note_usages_invoice_id_id'`, schema).Scan(&indexDefinition); err != nil || !strings.Contains(indexDefinition, "(invoice_id, id)") {
		t.Fatalf("usage Invoice index=%q err=%v", indexDefinition, err)
	}

	var appliedType, appliedNullable, appliedDefault string
	var appliedPrecision, appliedScale int
	if err := conn.QueryRow(ctx, `SELECT data_type,is_nullable,column_default,numeric_precision,numeric_scale
		FROM information_schema.columns WHERE table_schema=$1 AND table_name='invoices' AND column_name='credit_applied_cents'`, schema).
		Scan(&appliedType, &appliedNullable, &appliedDefault, &appliedPrecision, &appliedScale); err != nil ||
		appliedType != "numeric" || appliedNullable != "NO" || appliedPrecision != 21 || appliedScale != 0 || !strings.Contains(appliedDefault, "0") {
		t.Fatalf("credit_applied type=%s nullable=%s default=%q precision=%d scale=%d err=%v",
			appliedType, appliedNullable, appliedDefault, appliedPrecision, appliedScale, err)
	}
	var dueType, generated, expression string
	var duePrecision, dueScale int
	if err := conn.QueryRow(ctx, `SELECT data_type,is_generated,generation_expression,numeric_precision,numeric_scale
		FROM information_schema.columns WHERE table_schema=$1 AND table_name='invoices' AND column_name='amount_due_cents'`, schema).
		Scan(&dueType, &generated, &expression, &duePrecision, &dueScale); err != nil || dueType != "numeric" || generated != "ALWAYS" ||
		duePrecision != 21 || dueScale != 0 || !strings.Contains(expression, "total_ttc_cents") || !strings.Contains(expression, "credit_applied_cents") {
		t.Fatalf("amount_due type=%s generated=%s expression=%q precision=%d scale=%d err=%v",
			dueType, generated, expression, duePrecision, dueScale, err)
	}
}

func assertCreditNoteSettlementEnums(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	rows, err := conn.Query(context.Background(), `SELECT value.enumlabel
		FROM pg_enum AS value JOIN pg_type AS enum_type ON enum_type.oid=value.enumtypid
		WHERE enum_type.typname='order_event_type' ORDER BY value.enumsortorder`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err = rows.Scan(&value); err != nil {
			t.Fatal(err)
		}
		values = append(values, value)
	}
	for _, expected := range []string{
		"CREATED", "VALIDATED", "PREPARATION_STARTED", "DELIVERY_STARTED", "DELIVERED", "CANCELLED",
		"ITEM_ADDED", "ITEM_UPDATED", "ITEM_REMOVED", "PAYMENT_RECEIVED", "PAYMENT_SETTLED_BY_CREDIT",
	} {
		if !containsSettlementValue(values, expected) {
			t.Fatalf("order_event_type missing %s: %v", expected, values)
		}
	}
}

func assertCreditNoteSettlementUsages(
	t *testing.T,
	conn *pgx.Conn,
	fixture *creditMigrationFixture,
	invoiceA, invoiceB int64,
	maximum string,
) {
	t.Helper()
	orderA, itemA, sourceA := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
	outcomeA := fixture.acceptedOutcome(t, orderA, itemA, "1.000", "CREDIT_NOTE", time.Now().UTC())
	noteA := insertSettlementCreditNote(t, conn, fixture, outcomeA, sourceA, maximum)
	orderB, itemB, sourceB := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
	outcomeB := fixture.acceptedOutcome(t, orderB, itemB, "1.000", "CREDIT_NOTE", time.Now().UTC().Add(time.Second))
	noteB := insertSettlementCreditNote(t, conn, fixture, outcomeB, sourceB, "100")

	insert := `INSERT INTO credit_note_usages (credit_note_id,invoice_id,amount_cents) VALUES($1,$2,$3::NUMERIC)`
	if _, err := conn.Exec(context.Background(), insert, noteA, invoiceA, "1"); err != nil {
		t.Fatalf("positive usage: %v", err)
	}
	assertStatementRejected(t, conn, insert, noteA, invoiceA, "2")
	if _, err := conn.Exec(context.Background(), insert, noteA, invoiceB, maximum); err != nil {
		t.Fatalf("same Credit Note on second Invoice with large amount: %v", err)
	}
	if _, err := conn.Exec(context.Background(), insert, noteB, invoiceA, "1"); err != nil {
		t.Fatalf("second Credit Note on same Invoice: %v", err)
	}
	assertStatementRejected(t, conn, insert, noteB, invoiceB, "0")
}

func insertSettlementCreditNote(
	t *testing.T,
	conn *pgx.Conn,
	fixture *creditMigrationFixture,
	outcomeID, sourceInvoiceID int64,
	amount string,
) int64 {
	t.Helper()
	var noteID int64
	if err := conn.QueryRow(context.Background(), `INSERT INTO credit_notes
		(claim_outcome_id,outcome_type,source_invoice_id,owner_user_id,owner_company_id,
		 initial_amount_cents,remaining_amount_cents,created_by_admin_user_id)
		VALUES($1,'CREDIT_NOTE',$2,$3,NULL,$4::NUMERIC,$4::NUMERIC,$5) RETURNING id`,
		outcomeID, sourceInvoiceID, fixture.individualID, amount, fixture.adminID).Scan(&noteID); err != nil {
		t.Fatalf("create Credit Note: %v", err)
	}
	return noteID
}

func assertInvoiceSettlement(t *testing.T, conn *pgx.Conn, invoiceID int64, applied, due string) {
	t.Helper()
	var gotApplied, gotDue string
	if err := conn.QueryRow(context.Background(), `SELECT credit_applied_cents::text,amount_due_cents::text
		FROM invoices WHERE id=$1`, invoiceID).Scan(&gotApplied, &gotDue); err != nil || gotApplied != applied || gotDue != due {
		t.Fatalf("Invoice settlement applied=%s due=%s err=%v, want %s/%s", gotApplied, gotDue, err, applied, due)
	}
}

func assertStatementRejected(t *testing.T, conn *pgx.Conn, statement string, arguments ...any) {
	t.Helper()
	if _, err := conn.Exec(context.Background(), statement, arguments...); err == nil {
		t.Fatalf("statement unexpectedly accepted: %s", statement)
	}
}

func containsSettlementValue(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}
