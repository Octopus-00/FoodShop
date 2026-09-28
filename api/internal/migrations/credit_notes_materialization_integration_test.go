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

// La suite reconstruit des outcomes historiques puis injecte chaque incohérence de preflight ;
// PostgreSQL doit conserver l'état initial si une seule relation n'est pas matérialisable.
func TestCreditNotesMaterializationMigrationPostgreSQL(t *testing.T) {
	conn, schema := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 66)
	fixture := newCreditMigrationFixture(t, conn)
	instant := time.Date(2026, 9, 15, 12, 0, 0, 500_000_000, time.UTC)

	individualOrder, individualItem, individualInvoice := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "2.000", 225, "8.10", "PIECE")
	individualOutcome := fixture.acceptedOutcome(t, individualOrder, individualItem, "2.000", "CREDIT_NOTE", instant)

	companyOrder, companyItem, companyInvoice := fixture.createOrder(t, fixture.mainID, &fixture.companyID, fixture.mainID, "3.250", 225, "8.10", "KG")
	companyOutcome := fixture.acceptedOutcome(t, companyOrder, companyItem, "3.250", "CREDIT_NOTE", instant.Add(time.Second))

	employeeOrder, employeeItem, employeeInvoice := fixture.createOrder(t, fixture.mainID, &fixture.companyID, fixture.employeeID, "0.001", 1499, "2.60", "KG")
	employeeOutcome := fixture.acceptedOutcome(t, employeeOrder, employeeItem, "0.001", "CREDIT_NOTE", instant.Add(2*time.Second))

	splitOrder, splitItem, splitInvoice := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 199, "8.10", "KG")
	splitFirst := fixture.acceptedOutcome(t, splitOrder, splitItem, "0.500", "CREDIT_NOTE", instant.Add(3*time.Second))
	splitSecond := fixture.acceptedOutcome(t, splitOrder, splitItem, "0.500", "CREDIT_NOTE", instant.Add(3*time.Second))

	halfHTOrder, halfHTItem, halfHTInvoice := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "0.001", 500, "0", "KG")
	halfHTOutcome := fixture.acceptedOutcome(t, halfHTOrder, halfHTItem, "0.001", "CREDIT_NOTE", instant.Add(4*time.Second))
	halfVATOrder, halfVATItem, halfVATInvoice := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "8.50", "KG")
	halfVATOutcome := fixture.acceptedOutcome(t, halfVATOrder, halfVATItem, "1.000", "CREDIT_NOTE", instant.Add(5*time.Second))

	replacementOrder, replacementItem, replacementInvoice := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
	replacementOutcome := fixture.acceptedOutcome(t, replacementOrder, replacementItem, "1.000", "REPLACEMENT", instant.Add(6*time.Second))

	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 67))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate through 067: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	var applied int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations WHERE version='067_materialize_claim_credit_notes'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 067 application count=%d err=%v", applied, err)
	}

	assertCreditNote(t, conn, individualOutcome, individualInvoice, fixture.individualID, nil, "486", instant)
	assertCreditNote(t, conn, companyOutcome, companyInvoice, 0, &fixture.companyID, "790", instant.Add(time.Second))
	assertCreditNote(t, conn, employeeOutcome, employeeInvoice, 0, &fixture.companyID, "1", instant.Add(2*time.Second))
	assertCreditNote(t, conn, splitFirst, splitInvoice, fixture.individualID, nil, "108", instant.Add(3*time.Second))
	assertCreditNote(t, conn, splitSecond, splitInvoice, fixture.individualID, nil, "107", instant.Add(3*time.Second))
	assertCreditNote(t, conn, halfHTOutcome, halfHTInvoice, fixture.individualID, nil, "1", instant.Add(4*time.Second))
	assertCreditNote(t, conn, halfVATOutcome, halfVATInvoice, fixture.individualID, nil, "109", instant.Add(5*time.Second))

	var replacementNotes int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM credit_notes WHERE claim_outcome_id=$1`, replacementOutcome).Scan(&replacementNotes); err != nil || replacementNotes != 0 {
		t.Fatalf("Replacement Credit Notes=%d err=%v", replacementNotes, err)
	}
	assertCreditNotesSchema(t, conn, schema)

	constraintOrder, constraintItem, constraintInvoice := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
	constraintOutcome := fixture.acceptedOutcome(t, constraintOrder, constraintItem, "1.000", "CREDIT_NOTE", instant.Add(7*time.Second))
	validInsert := `INSERT INTO credit_notes
        (claim_outcome_id,outcome_type,source_invoice_id,owner_user_id,owner_company_id,
         initial_amount_cents,remaining_amount_cents,created_by_admin_user_id,created_at)
        VALUES($1,$2,$3,$4,$5,$6::NUMERIC,$7::NUMERIC,$8,$9)`
	assertCreditInsertRejected(t, conn, "Replacement outcome", validInsert,
		replacementOutcome, "CREDIT_NOTE", replacementInvoice, fixture.individualID, nil, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "duplicate realization", validInsert,
		individualOutcome, "CREDIT_NOTE", individualInvoice, fixture.individualID, nil, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "wrong discriminator", validInsert,
		constraintOutcome, "REPLACEMENT", constraintInvoice, fixture.individualID, nil, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "no owner", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, nil, nil, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "two owners", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, fixture.individualID, fixture.companyID, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "unknown owner", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, fixture.individualID+9_999_999, nil, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "unknown Company owner", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, nil, fixture.companyID+9_999_999, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "source Invoice null", validInsert,
		constraintOutcome, "CREDIT_NOTE", nil, fixture.individualID, nil, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "source Invoice missing", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice+9_999_999, fixture.individualID, nil, "1", "1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "Admin null", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, fixture.individualID, nil, "1", "1", nil, instant)
	assertCreditInsertRejected(t, conn, "Admin missing", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, fixture.individualID, nil, "1", "1", fixture.adminID+9_999_999, instant)
	assertCreditInsertRejected(t, conn, "initial zero", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, fixture.individualID, nil, "0", "0", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "remaining negative", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, fixture.individualID, nil, "1", "-1", fixture.adminID, instant)
	assertCreditInsertRejected(t, conn, "remaining above initial", validInsert,
		constraintOutcome, "CREDIT_NOTE", constraintInvoice, fixture.individualID, nil, "1", "2", fixture.adminID, instant)

	maximum := "999999999999999999999"
	if _, err := conn.Exec(context.Background(), validInsert, constraintOutcome, "CREDIT_NOTE", constraintInvoice,
		fixture.individualID, nil, maximum, maximum, fixture.adminID, instant.Add(7*time.Second)); err != nil {
		t.Fatalf("insert NUMERIC(21,0) Credit Note: %v", err)
	}
	var storedMaximum string
	if err := conn.QueryRow(context.Background(), `SELECT initial_amount_cents::text FROM credit_notes WHERE claim_outcome_id=$1`, constraintOutcome).Scan(&storedMaximum); err != nil || storedMaximum != maximum {
		t.Fatalf("large amount=%q err=%v", storedMaximum, err)
	}
}

func TestCreditNotesMaterializationPreflightPostgreSQL(t *testing.T) {
	t.Run("zero marginal amount", func(t *testing.T) {
		conn, _ := claimsMigrationDatabase(t)
		runCreditMigrationsThrough(t, conn, 66)
		fixture := newCreditMigrationFixture(t, conn)
		orderID, itemID, _ := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "0.001", 1, "0", "KG")
		fixture.acceptedOutcome(t, orderID, itemID, "0.001", "CREDIT_NOTE", fixture.instant)
		assertCreditMigrationRejected(t, conn, "reconstructed Credit Note amount is not positive")
	})

	t.Run("missing source Invoice", func(t *testing.T) {
		conn, _ := claimsMigrationDatabase(t)
		runCreditMigrationsThrough(t, conn, 66)
		fixture := newCreditMigrationFixture(t, conn)
		orderID, itemID := fixture.createOrderWithoutInvoice(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
		fixture.acceptedOutcome(t, orderID, itemID, "1.000", "CREDIT_NOTE", fixture.instant)
		assertCreditMigrationRejected(t, conn, "CREDIT_NOTE outcome has no source Invoice")
	})

	t.Run("invalid Individual owner", func(t *testing.T) {
		conn, _ := claimsMigrationDatabase(t)
		runCreditMigrationsThrough(t, conn, 66)
		fixture := newCreditMigrationFixture(t, conn)
		orderID, itemID, _ := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
		fixture.acceptedOutcome(t, orderID, itemID, "1.000", "CREDIT_NOTE", fixture.instant)
		if _, err := conn.Exec(context.Background(), `UPDATE users SET customer_type='COMPANY' WHERE id=$1`, fixture.individualID); err != nil {
			t.Fatal(err)
		}
		assertCreditMigrationRejected(t, conn, "CREDIT_NOTE outcome has an invalid Individual owner")
	})

	t.Run("incoherent decision audit", func(t *testing.T) {
		conn, _ := claimsMigrationDatabase(t)
		runCreditMigrationsThrough(t, conn, 66)
		fixture := newCreditMigrationFixture(t, conn)
		orderID, itemID, _ := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
		var claimID int64
		if err := conn.QueryRow(context.Background(), `INSERT INTO claims
            (order_id,order_item_id,reason,status,claimed_quantity,created_by_admin_user_id)
            VALUES($1,$2,'QUALITY_PROBLEM','OPEN',1.000,$3) RETURNING id`, orderID, itemID, fixture.adminID).Scan(&claimID); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(context.Background(), `INSERT INTO claim_outcomes
            (claim_id,outcome_type,created_by_admin_user_id,created_at)
            VALUES($1,'CREDIT_NOTE',$2,$3)`, claimID, fixture.adminID, fixture.instant); err != nil {
			t.Fatal(err)
		}
		assertCreditMigrationRejected(t, conn, "CREDIT_NOTE outcome belongs to an invalid Claim")
	})

	t.Run("incoherent outcome timestamp and event", func(t *testing.T) {
		conn, _ := claimsMigrationDatabase(t)
		runCreditMigrationsThrough(t, conn, 66)
		fixture := newCreditMigrationFixture(t, conn)
		orderID, itemID, _ := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
		outcomeID := fixture.acceptedOutcome(t, orderID, itemID, "1.000", "CREDIT_NOTE", fixture.instant)
		if _, err := conn.Exec(context.Background(), `UPDATE claim_outcomes
            SET created_at=created_at+INTERVAL '1 second' WHERE id=$1`, outcomeID); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(context.Background(), `DELETE FROM claim_events
            WHERE claim_id=(SELECT claim_id FROM claim_outcomes WHERE id=$1)`, outcomeID); err != nil {
			t.Fatal(err)
		}
		assertCreditMigrationRejected(t, conn,
			"CREDIT_NOTE outcome differs from Claim resolution",
			"CREDIT_NOTE outcome has no coherent ACCEPTED event")
	})

	for _, test := range []struct {
		name  string
		usage bool
	}{
		{"legacy Credit Note", false},
		{"legacy Credit Note usage", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			conn, _ := claimsMigrationDatabase(t)
			runCreditMigrationsThrough(t, conn, 66)
			fixture := newCreditMigrationFixture(t, conn)
			orderID, itemID, invoiceID := fixture.createOrder(t, fixture.individualID, nil, fixture.individualID, "1.000", 100, "0", "PIECE")
			fixture.acceptedOutcome(t, orderID, itemID, "1.000", "CREDIT_NOTE", fixture.instant)
			var creditNoteID int64
			if err := conn.QueryRow(context.Background(), `INSERT INTO credit_notes
                (claim_id,order_id,invoice_id,initial_amount_cents,remaining_amount_cents,created_by_user_id)
                SELECT id,order_id,$2,100,100,$3 FROM claims WHERE order_id=$1 RETURNING id`,
				orderID, invoiceID, fixture.adminID).Scan(&creditNoteID); err != nil {
				t.Fatal(err)
			}
			if test.usage {
				if _, err := conn.Exec(context.Background(), `INSERT INTO credit_note_usages
                    (credit_note_id,invoice_id,amount_cents,created_by_user_id)
                    VALUES($1,$2,1,$3)`, creditNoteID, invoiceID, fixture.adminID); err != nil {
					t.Fatal(err)
				}
				assertCreditMigrationRejected(t, conn, "historical Credit Note usage exists")
				return
			}
			assertCreditMigrationRejected(t, conn, "historical Credit Note exists")
		})
	}
}

type creditMigrationFixture struct {
	conn         *pgx.Conn
	stamp        int64
	sequence     int64
	instant      time.Time
	adminID      int64
	individualID int64
	mainID       int64
	employeeID   int64
	companyID    int64
}

func newCreditMigrationFixture(t *testing.T, conn *pgx.Conn) *creditMigrationFixture {
	t.Helper()
	fixture := &creditMigrationFixture{conn: conn, stamp: time.Now().UnixNano(), instant: time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)}
	fixture.adminID = fixture.createUser(t, "admin", "INDIVIDUAL", "ADMIN")
	fixture.individualID = fixture.createUser(t, "individual", "INDIVIDUAL", "USER")
	fixture.mainID = fixture.createUser(t, "main", "COMPANY", "USER")
	fixture.employeeID = fixture.createUser(t, "employee", "INDIVIDUAL", "EMPLOYEE")
	if err := conn.QueryRow(context.Background(), `INSERT INTO companies
        (company_name,address,postal_code,locality,country,main_account_user_id)
        VALUES($1,'Street','1000','City','CH',$2) RETURNING id`,
		fmt.Sprintf("Credit Company %d", fixture.stamp), fixture.mainID).Scan(&fixture.companyID); err != nil {
		t.Fatalf("create Company: %v", err)
	}
	return fixture
}

func (fixture *creditMigrationFixture) createUser(t *testing.T, suffix, customerType, role string) int64 {
	t.Helper()
	var id int64
	if err := fixture.conn.QueryRow(context.Background(), `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role)
        VALUES($1,'hash','Credit',$2,$3,$4) RETURNING id`,
		fmt.Sprintf("credit-%s-%d@example.invalid", suffix, fixture.stamp), suffix, customerType, role).Scan(&id); err != nil {
		t.Fatalf("create User %s: %v", suffix, err)
	}
	return id
}

func (fixture *creditMigrationFixture) createOrder(
	t *testing.T,
	customerID int64,
	companyID *int64,
	createdByID int64,
	quantity string,
	price int,
	vatRate, unit string,
) (int64, int64, int64) {
	t.Helper()
	orderID, itemID := fixture.createOrderWithoutInvoice(t, customerID, companyID, createdByID, quantity, price, vatRate, unit)
	return orderID, itemID, fixture.createInvoice(t, orderID)
}

func (fixture *creditMigrationFixture) createOrderWithoutInvoice(
	t *testing.T,
	customerID int64,
	companyID *int64,
	createdByID int64,
	quantity string,
	price int,
	vatRate, unit string,
) (int64, int64) {
	t.Helper()
	fixture.sequence++
	ctx := context.Background()
	paymentMode := "DELIVERY"
	if companyID != nil {
		paymentMode = "INVOICE"
	}
	var orderID int64
	if err := fixture.conn.QueryRow(ctx, `WITH money AS (
            SELECT $6::NUMERIC AS quantity,$7::INTEGER AS price,$8::NUMERIC AS vat
        )
        INSERT INTO orders
            (order_number,customer_user_id,company_id,created_by_user_id,status,payment_mode,payment_status,
             planned_delivery_date,customer_name,delivery_address,delivery_postal_code,delivery_locality,delivery_country,
             idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents,
             total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents)
        SELECT $1,$2,$3,$4,'DELIVERED',$5,'PENDING',CURRENT_DATE,'Credit Customer','Street','1000','City','CH',
               $9,$10,quantity*price,ROUND(quantity*price,0),ROUND(quantity*price*vat/100,0),
               ROUND(quantity*price,0)+ROUND(quantity*price*vat/100,0),'CENT','CENT',0
        FROM money RETURNING id`,
		fmt.Sprintf("FS-20260915-%06d", fixture.sequence), customerID, companyID, createdByID, paymentMode,
		quantity, price, vatRate, fmt.Sprintf("credit-%d-%d", fixture.stamp, fixture.sequence), make([]byte, 32)).Scan(&orderID); err != nil {
		t.Fatalf("create Order: %v", err)
	}
	var itemID int64
	if err := fixture.conn.QueryRow(ctx, `INSERT INTO order_items
        (order_id,product_reference,product_name,quantity,unit_price_cents,line_total_cents,
         product_unit,vat_rate,line_ht_exact_cents)
        VALUES($1,$2,'Credit product',$3::NUMERIC,$4::INTEGER,ROUND($3::NUMERIC*$4::INTEGER,0),
               $5,$6::NUMERIC,$3::NUMERIC*$4::INTEGER)
        RETURNING id`, orderID, fmt.Sprintf("CREDIT-%d-%d", fixture.stamp, fixture.sequence), quantity, price, unit, vatRate).Scan(&itemID); err != nil {
		t.Fatalf("create OrderItem: %v", err)
	}
	return orderID, itemID
}

func (fixture *creditMigrationFixture) createInvoice(t *testing.T, orderID int64) int64 {
	t.Helper()
	var invoiceID int64
	if err := fixture.conn.QueryRow(context.Background(), `INSERT INTO invoices
        (invoice_number,order_id,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
         total_ht_cents,total_vat_cents,total_ttc_cents,total_ttc_rounding_policy,cash_rounding_cents,
         seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,
         document_policy)
        SELECT $1,customer_order.id,'Credit Customer','Street','1000','City','CH',
               customer_order.total_ht_cents,customer_order.total_vat_cents,customer_order.total_ttc_cents,
               customer_order.total_ttc_rounding_policy,customer_order.cash_rounding_cents,
               seller.legal_name,seller.address,seller.postal_code,seller.locality,seller.country,seller.email,seller.phone,
               'STANDARD_V1'
        FROM orders AS customer_order CROSS JOIN seller_settings AS seller
        WHERE customer_order.id=$2 AND seller.id=1
        RETURNING invoices.id`, fmt.Sprintf("INV-20260915-%06d", fixture.sequence), orderID).Scan(&invoiceID); err != nil {
		t.Fatalf("create Invoice: %v", err)
	}
	return invoiceID
}

func (fixture *creditMigrationFixture) acceptedOutcome(
	t *testing.T,
	orderID, itemID int64,
	quantity, outcomeType string,
	instant time.Time,
) int64 {
	t.Helper()
	ctx := context.Background()
	var claimID int64
	if err := fixture.conn.QueryRow(ctx, `INSERT INTO claims
        (order_id,order_item_id,reason,status,claimed_quantity,created_by_admin_user_id,
         resolved_at,resolved_by_admin_user_id,updated_at)
        VALUES($1,$2,'QUALITY_PROBLEM','ACCEPTED',$3::NUMERIC,$4,$5,$4,$5) RETURNING id`,
		orderID, itemID, quantity, fixture.adminID, instant).Scan(&claimID); err != nil {
		t.Fatalf("create accepted Claim: %v", err)
	}
	var outcomeID int64
	if err := fixture.conn.QueryRow(ctx, `INSERT INTO claim_outcomes
        (claim_id,outcome_type,created_by_admin_user_id,created_at)
        VALUES($1,$2,$3,$4) RETURNING id`, claimID, outcomeType, fixture.adminID, instant).Scan(&outcomeID); err != nil {
		t.Fatalf("create Claim outcome: %v", err)
	}
	if _, err := fixture.conn.Exec(ctx, `INSERT INTO claim_events
        (claim_id,event_type,created_by_admin_user_id,created_at)
        VALUES($1,'ACCEPTED',$2,$3)`, claimID, fixture.adminID, instant); err != nil {
		t.Fatalf("create ACCEPTED event: %v", err)
	}
	return outcomeID
}

func runCreditMigrationsThrough(t *testing.T, conn *pgx.Conn, maximum int) {
	t.Helper()
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, maximum)).Run(); err != nil {
		t.Fatalf("migrate through %03d: %v", maximum, err)
	}
}

func assertCreditNote(
	t *testing.T,
	conn *pgx.Conn,
	outcomeID, invoiceID, ownerUserID int64,
	ownerCompanyID *int64,
	amount string,
	createdAt time.Time,
) {
	t.Helper()
	var outcomeType, initial, remaining string
	var gotInvoice, author int64
	var gotUser, gotCompany *int64
	var gotCreated time.Time
	if err := conn.QueryRow(context.Background(), `SELECT outcome_type,source_invoice_id,owner_user_id,owner_company_id,
        initial_amount_cents::text,remaining_amount_cents::text,created_by_admin_user_id,created_at
        FROM credit_notes WHERE claim_outcome_id=$1`, outcomeID).Scan(
		&outcomeType, &gotInvoice, &gotUser, &gotCompany, &initial, &remaining, &author, &gotCreated,
	); err != nil {
		t.Fatalf("load Credit Note for outcome %d: %v", outcomeID, err)
	}
	if outcomeType != "CREDIT_NOTE" || gotInvoice != invoiceID || initial != amount || remaining != amount ||
		author <= 0 || !gotCreated.Equal(createdAt) || !sameOptionalID(gotCompany, ownerCompanyID) {
		t.Fatalf("Credit Note outcome=%d type=%s invoice=%d owners=%v/%v amount=%s/%s author=%d created=%s",
			outcomeID, outcomeType, gotInvoice, gotUser, gotCompany, initial, remaining, author, gotCreated)
	}
	if ownerUserID == 0 {
		if gotUser != nil {
			t.Fatalf("owner User=%v want nil", gotUser)
		}
	} else if gotUser == nil || *gotUser != ownerUserID {
		t.Fatalf("owner User=%v want %d", gotUser, ownerUserID)
	}
}

func sameOptionalID(left, right *int64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func assertCreditInsertRejected(t *testing.T, conn *pgx.Conn, name, statement string, arguments ...any) {
	t.Helper()
	tx, err := conn.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(context.Background(), statement, arguments...); err == nil {
		t.Fatalf("%s accepted", name)
	}
}

func assertCreditNotesSchema(t *testing.T, conn *pgx.Conn, schema string) {
	t.Helper()
	ctx := context.Background()
	wantColumns := []string{
		"claim_outcome_id", "created_at", "created_by_admin_user_id", "id", "initial_amount_cents",
		"outcome_type", "owner_company_id", "owner_user_id", "remaining_amount_cents", "source_invoice_id",
	}
	var columns []string
	rows, err := conn.Query(ctx, `SELECT column_name FROM information_schema.columns
        WHERE table_schema=$1 AND table_name='credit_notes' ORDER BY column_name`, schema)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var column string
		if err = rows.Scan(&column); err != nil {
			t.Fatal(err)
		}
		columns = append(columns, column)
	}
	if strings.Join(columns, ",") != strings.Join(wantColumns, ",") {
		t.Fatalf("credit_notes columns=%v", columns)
	}
	for _, column := range []string{"claim_outcome_id", "outcome_type", "source_invoice_id", "created_by_admin_user_id"} {
		var nullable string
		if err := conn.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
            WHERE table_schema=$1 AND table_name='credit_notes' AND column_name=$2`, schema, column).Scan(&nullable); err != nil || nullable != "NO" {
			t.Fatalf("column %s nullable=%q err=%v", column, nullable, err)
		}
	}
	for _, column := range []string{"initial_amount_cents", "remaining_amount_cents"} {
		var dataType string
		var precision int
		if err := conn.QueryRow(ctx, `SELECT data_type,numeric_precision FROM information_schema.columns
            WHERE table_schema=$1 AND table_name='credit_notes' AND column_name=$2`, schema, column).Scan(&dataType, &precision); err != nil || dataType != "numeric" || precision != 21 {
			t.Fatalf("column %s type=%s(%d) err=%v", column, dataType, precision, err)
		}
	}
	for _, name := range []string{
		"uq_claim_outcome_id_type", "uq_credit_notes_claim_outcome", "fk_credit_note_claim_outcome_type",
		"chk_credit_note_outcome_type", "fk_credit_note_source_invoice", "fk_credit_note_owner_user",
		"fk_credit_note_owner_company", "chk_credit_note_exactly_one_owner", "fk_credit_note_created_by_admin",
	} {
		var count int
		if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_constraint WHERE conname=$1`, name).Scan(&count); err != nil || count != 1 {
			t.Fatalf("constraint %s count=%d err=%v", name, count, err)
		}
	}
	for _, name := range []string{
		"idx_credit_notes_source_invoice_id", "idx_credit_notes_owner_user_available", "idx_credit_notes_owner_company_available",
	} {
		var count int
		if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_indexes WHERE schemaname=$1 AND indexname=$2`, schema, name).Scan(&count); err != nil || count != 1 {
			t.Fatalf("index %s count=%d err=%v", name, count, err)
		}
	}
	var usageFK int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_constraint
        WHERE conrelid='credit_note_usages'::regclass AND conname='fk_credit_note_usage_credit_note'
          AND confrelid='credit_notes'::regclass`).Scan(&usageFK); err != nil || usageFK != 1 {
		t.Fatalf("Credit Note usage FK count=%d err=%v", usageFK, err)
	}
}

func assertCreditMigrationRejected(t *testing.T, conn *pgx.Conn, fragments ...string) {
	t.Helper()
	err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 67)).Run()
	if err == nil {
		t.Fatal("migration unexpectedly succeeded")
	}
	for _, fragment := range fragments {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("migration error=%v, want %q", err, fragment)
		}
	}
	ctx := context.Background()
	var applied, oldClaim, oldOrder, oldInvoice, oldAuthor, newOutcome int
	if err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version='067_materialize_claim_credit_notes'`).Scan(&applied); err != nil || applied != 0 {
		t.Fatalf("migration 067 unexpectedly applied: count=%d err=%v", applied, err)
	}
	for column, target := range map[string]*int{
		"claim_id": &oldClaim, "order_id": &oldOrder, "invoice_id": &oldInvoice,
		"created_by_user_id": &oldAuthor, "claim_outcome_id": &newOutcome,
	} {
		if err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.columns
            WHERE table_schema=current_schema() AND table_name='credit_notes' AND column_name=$1`, column).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	if oldClaim != 1 || oldOrder != 1 || oldInvoice != 1 || oldAuthor != 1 || newOutcome != 0 {
		t.Fatalf("partial migration schema old=%d/%d/%d/%d new=%d", oldClaim, oldOrder, oldInvoice, oldAuthor, newOutcome)
	}
	var newConstraint int
	if err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_constraint WHERE conname='uq_claim_outcome_id_type'`).Scan(&newConstraint); err != nil || newConstraint != 0 {
		t.Fatalf("partial migration constraint count=%d err=%v", newConstraint, err)
	}
}
