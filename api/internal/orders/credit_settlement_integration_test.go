package orders

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestCreditSettlementPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t)

	t.Run("Individual partial settlement and accounting invariant", func(t *testing.T) {
		ownerID := fixture.createUser(t, "individual-partial", "INDIVIDUAL", "USER")
		_, invoiceID := fixture.createInvoice(t, ownerID, nil, ownerID, "1000")
		noteID := fixture.createCreditNote(t, &ownerID, nil, "600", fixture.instant)

		result := fixture.settle(t, invoiceID, "1000", CreditSettlementOwner{UserID: &ownerID})
		assertSettlementResult(t, result, "600", "400", []int64{noteID}, []string{"600"})
		fixture.assertCreditBalance(t, noteID, "0")
		fixture.assertAccountingInvariant(t, noteID)
		fixture.assertInvoiceSettlement(t, invoiceID, "600", "400")
	})

	t.Run("Credit Note exceeding Invoice leaves an exact balance", func(t *testing.T) {
		ownerID := fixture.createUser(t, "individual-excess", "INDIVIDUAL", "USER")
		orderID, invoiceID := fixture.createInvoice(t, ownerID, nil, ownerID, "400")
		noteID := fixture.createCreditNote(t, &ownerID, nil, "600", fixture.instant)

		result := fixture.settle(t, invoiceID, "400", CreditSettlementOwner{UserID: &ownerID})
		assertSettlementResult(t, result, "400", "0", []int64{noteID}, []string{"400"})
		fixture.assertCreditBalance(t, noteID, "200")
		fixture.assertAccountingInvariant(t, noteID)
		fixture.assertOrderFinancialState(t, orderID, "PENDING", 0)
	})

	t.Run("FIFO uses created_at then id and shares PostgreSQL transaction time", func(t *testing.T) {
		ownerID := fixture.createUser(t, "individual-fifo", "INDIVIDUAL", "USER")
		_, invoiceID := fixture.createInvoice(t, ownerID, nil, ownerID, "600")
		first := fixture.createCreditNote(t, &ownerID, nil, "300", fixture.instant)
		second := fixture.createCreditNote(t, &ownerID, nil, "500", fixture.instant)
		third := fixture.createCreditNote(t, &ownerID, nil, "900", fixture.instant.Add(time.Second))

		result := fixture.settle(t, invoiceID, "600", CreditSettlementOwner{UserID: &ownerID})
		assertSettlementResult(t, result, "600", "0", []int64{first, second}, []string{"300", "300"})
		if len(result.Usages) != 2 || !result.Usages[0].UsedAt.Equal(result.Usages[1].UsedAt) {
			t.Fatalf("usage timestamps=%v", result.Usages)
		}
		fixture.assertCreditBalance(t, first, "0")
		fixture.assertCreditBalance(t, second, "200")
		fixture.assertCreditBalance(t, third, "900")
		for _, noteID := range []int64{first, second, third} {
			fixture.assertAccountingInvariant(t, noteID)
		}
		assertDuplicateUsageRejected(t, fixture.pool, result.Usages[0])
	})

	t.Run("source Invoice and zero balance are excluded", func(t *testing.T) {
		ownerID := fixture.createUser(t, "individual-exclusions", "INDIVIDUAL", "USER")
		_, invoiceID := fixture.createInvoice(t, ownerID, nil, ownerID, "1000")
		sourceNote := fixture.createCreditNoteWithSource(t, &ownerID, nil, "500", "500", fixture.instant, invoiceID)
		zeroNote := fixture.createCreditNote(t, &ownerID, nil, "400", fixture.instant.Add(time.Second))
		fixture.setCreditBalance(t, zeroNote, "0")

		result := fixture.settle(t, invoiceID, "1000", CreditSettlementOwner{UserID: &ownerID})
		assertSettlementResult(t, result, "0", "1000", nil, nil)
		fixture.assertCreditBalance(t, sourceNote, "500")
		fixture.assertCreditBalance(t, zeroNote, "0")
	})

	t.Run("Company ownership includes Employee-created Orders and isolates personal balance", func(t *testing.T) {
		mainID := fixture.createUser(t, "company-main", "COMPANY", "USER")
		employeeID := fixture.createUser(t, "company-employee", "INDIVIDUAL", "EMPLOYEE")
		companyID := fixture.createCompany(t, mainID, "Employee owner")
		_, invoiceID := fixture.createInvoice(t, mainID, &companyID, employeeID, "500")
		companyNote := fixture.createCreditNote(t, nil, &companyID, "500", fixture.instant)
		personalNote := fixture.createCreditNote(t, &mainID, nil, "500", fixture.instant.Add(-time.Second))

		result := fixture.settle(t, invoiceID, "500", CreditSettlementOwner{CompanyID: &companyID})
		assertSettlementResult(t, result, "500", "0", []int64{companyNote}, []string{"500"})
		fixture.assertCreditBalance(t, companyNote, "0")
		fixture.assertCreditBalance(t, personalNote, "500")
	})

	t.Run("owners remain isolated", func(t *testing.T) {
		userA := fixture.createUser(t, "owner-a", "INDIVIDUAL", "USER")
		userB := fixture.createUser(t, "owner-b", "INDIVIDUAL", "USER")
		_, invoiceA := fixture.createInvoice(t, userA, nil, userA, "300")
		noteB := fixture.createCreditNote(t, &userB, nil, "300", fixture.instant)
		result := fixture.settle(t, invoiceA, "300", CreditSettlementOwner{UserID: &userA})
		assertSettlementResult(t, result, "0", "300", nil, nil)
		fixture.assertCreditBalance(t, noteB, "300")

		mainA := fixture.createUser(t, "company-a-main", "COMPANY", "USER")
		mainB := fixture.createUser(t, "company-b-main", "COMPANY", "USER")
		companyA := fixture.createCompany(t, mainA, "A")
		companyB := fixture.createCompany(t, mainB, "B")
		_, invoiceCompanyA := fixture.createInvoice(t, mainA, &companyA, mainA, "300")
		noteCompanyB := fixture.createCreditNote(t, nil, &companyB, "300", fixture.instant)
		result = fixture.settle(t, invoiceCompanyA, "300", CreditSettlementOwner{CompanyID: &companyA})
		assertSettlementResult(t, result, "0", "300", nil, nil)
		fixture.assertCreditBalance(t, noteCompanyB, "300")
	})

	t.Run("zero TTC consumes no Credit Note", func(t *testing.T) {
		ownerID := fixture.createUser(t, "zero-ttc", "INDIVIDUAL", "USER")
		_, invoiceID := fixture.createInvoice(t, ownerID, nil, ownerID, "0")
		noteID := fixture.createCreditNote(t, &ownerID, nil, "100", fixture.instant)
		result := fixture.settle(t, invoiceID, "0", CreditSettlementOwner{UserID: &ownerID})
		assertSettlementResult(t, result, "0", "0", nil, nil)
		fixture.assertCreditBalance(t, noteID, "100")
	})

	t.Run("NUMERIC 21 settlement exceeds int64 without precision loss", func(t *testing.T) {
		ownerID := fixture.createUser(t, "large", "INDIVIDUAL", "USER")
		const maximum = "999999999999999999999"
		_, invoiceID := fixture.createInvoice(t, ownerID, nil, ownerID, maximum)
		noteID := fixture.createCreditNote(t, &ownerID, nil, maximum, fixture.instant)
		result := fixture.settle(t, invoiceID, maximum, CreditSettlementOwner{UserID: &ownerID})
		assertSettlementResult(t, result, maximum, "0", []int64{noteID}, []string{maximum})
		fixture.assertAccountingInvariant(t, noteID)
	})
}

func TestCreditSettlementRollbackPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t)
	ownerID := fixture.createUser(t, "rollback", "INDIVIDUAL", "USER")
	_, invoiceID := fixture.createInvoice(t, ownerID, nil, ownerID, "500")
	noteID := fixture.createCreditNote(t, &ownerID, nil, "1000", fixture.instant)

	err := NewTransactor(fixture.pool).WithinTransaction(context.Background(), func(store *TransactionStore) error {
		_, settleErr := store.SettleInvoiceCredits(context.Background(),
			CreditSettlementInvoice{ID: invoiceID, TotalTTC: settlementCents(t, "1000")},
			CreditSettlementOwner{UserID: &ownerID})
		return settleErr
	})
	if err == nil {
		t.Fatal("inconsistent Invoice total unexpectedly settled")
	}
	fixture.assertCreditBalance(t, noteID, "1000")
	fixture.assertInvoiceSettlement(t, invoiceID, "0", "500")
	var usages int
	if err := fixture.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM credit_note_usages WHERE invoice_id=$1`, invoiceID).Scan(&usages); err != nil || usages != 0 {
		t.Fatalf("rolled back usages=%d err=%v", usages, err)
	}
}

func TestCreditSettlementConcurrentSameOwnerPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t)
	ownerID := fixture.createUser(t, "concurrent", "INDIVIDUAL", "USER")
	_, invoiceA := fixture.createInvoice(t, ownerID, nil, ownerID, "500")
	_, invoiceB := fixture.createInvoice(t, ownerID, nil, ownerID, "500")
	noteID := fixture.createCreditNote(t, &ownerID, nil, "600", fixture.instant)

	start := make(chan struct{})
	results := make(chan CreditSettlement, 2)
	errorsChannel := make(chan error, 2)
	total := settlementCents(t, "500")
	var wait sync.WaitGroup
	for _, invoiceID := range []int64{invoiceA, invoiceB} {
		wait.Add(1)
		go func(targetID int64) {
			defer wait.Done()
			<-start
			var result CreditSettlement
			err := NewTransactor(fixture.pool).WithinTransaction(context.Background(), func(store *TransactionStore) error {
				var settleErr error
				result, settleErr = store.SettleInvoiceCredits(context.Background(),
					CreditSettlementInvoice{ID: targetID, TotalTTC: total},
					CreditSettlementOwner{UserID: &ownerID})
				return settleErr
			})
			if err != nil {
				errorsChannel <- err
				return
			}
			results <- result
		}(invoiceID)
	}
	close(start)
	wait.Wait()
	close(results)
	close(errorsChannel)
	for err := range errorsChannel {
		t.Fatal(err)
	}
	var applied int
	for result := range results {
		value := result.CreditApplied.PostgreSQLString()
		if value == "500" {
			applied += 500
		} else if value == "100" {
			applied += 100
		} else {
			t.Fatalf("concurrent applied=%s", value)
		}
	}
	if applied != 600 {
		t.Fatalf("total concurrent applied=%d", applied)
	}
	fixture.assertCreditBalance(t, noteID, "0")
	fixture.assertAccountingInvariant(t, noteID)
}

func TestCreditSettlementOwnerLockIsScopedPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t)
	ownerA := fixture.createUser(t, "lock-a", "INDIVIDUAL", "USER")
	ownerB := fixture.createUser(t, "lock-b", "INDIVIDUAL", "USER")
	_, invoiceB := fixture.createInvoice(t, ownerB, nil, ownerB, "100")
	noteB := fixture.createCreditNote(t, &ownerB, nil, "100", fixture.instant)

	locked := make(chan struct{})
	release := make(chan struct{})
	lockerDone := make(chan error, 1)
	go func() {
		lockerDone <- NewTransactor(fixture.pool).WithinTransaction(context.Background(), func(store *TransactionStore) error {
			if err := store.LockCreditSettlementOwner(context.Background(), CreditSettlementOwner{UserID: &ownerA}); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var result CreditSettlement
	err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		var settleErr error
		result, settleErr = store.SettleInvoiceCredits(ctx,
			CreditSettlementInvoice{ID: invoiceB, TotalTTC: settlementCents(t, "100")},
			CreditSettlementOwner{UserID: &ownerB})
		return settleErr
	})
	close(release)
	if lockErr := <-lockerDone; lockErr != nil {
		t.Fatal(lockErr)
	}
	if err != nil {
		t.Fatalf("different owner was serialized: %v", err)
	}
	assertSettlementResult(t, result, "100", "0", []int64{noteB}, []string{"100"})
}

type creditSettlementIntegrationFixture struct {
	pool    *pgxpool.Pool
	stamp   int64
	seq     int64
	instant time.Time
	adminID int64
}

func newCreditSettlementIntegrationFixture(t *testing.T, migrationMaximum ...int) *creditSettlementIntegrationFixture {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("load PostgreSQL configuration")
	}
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("database forbidden: %q", cfg.DBName)
	}
	adminConn, err := database.Connect(cfg)
	if err != nil {
		t.Fatal("connect PostgreSQL")
	}
	databaseName := fmt.Sprintf("foodshop_credit_settlement_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{databaseName}.Sanitize()
	if _, err = adminConn.Exec(context.Background(), "CREATE DATABASE "+identifier+" TEMPLATE template0"); err != nil {
		adminConn.Close(context.Background())
		t.Fatalf("create isolated database: %v", err)
	}
	testConfig := cfg
	testConfig.DBName = databaseName
	migrationConn, err := database.Connect(testConfig)
	if err != nil {
		t.Fatal("connect isolated migration database")
	}
	migrationDirectory := "../../migrations"
	if len(migrationMaximum) != 0 {
		migrationDirectory = orderMigrationsThrough(t, migrationMaximum[0])
	}
	if err = migrations.NewRunner(migrationConn, migrationDirectory).Run(); err != nil {
		t.Fatal(err)
	}
	if err = migrationConn.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	pool, err := database.ConnectPool(context.Background(), testConfig)
	if err != nil {
		t.Fatal("connect isolated settlement database")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		pool.Close()
		_, _ = adminConn.Exec(ctx, "DROP DATABASE IF EXISTS "+identifier+" WITH (FORCE)")
		_ = adminConn.Close(ctx)
	})
	fixture := &creditSettlementIntegrationFixture{
		pool: pool, stamp: time.Now().UnixNano(), instant: time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC),
	}
	fixture.adminID = fixture.createUser(t, "admin", "INDIVIDUAL", "ADMIN")
	return fixture
}

func orderMigrationsThrough(t *testing.T, maximum int) string {
	t.Helper()
	directory := t.TempDir()
	entries, err := os.ReadDir("../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		version, err := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0])
		if err != nil || version > maximum {
			continue
		}
		contents, err := os.ReadFile(filepath.Join("../../migrations", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, entry.Name()), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func (fixture *creditSettlementIntegrationFixture) createUser(t *testing.T, label, customerType, role string) int64 {
	t.Helper()
	fixture.seq++
	var id int64
	if err := fixture.pool.QueryRow(context.Background(), `INSERT INTO users
		(email,password_hash,first_name,last_name,customer_type,role)
		VALUES($1,'hash','Settlement',$2,$3,$4) RETURNING id`,
		fmt.Sprintf("settlement-%d-%d@example.invalid", fixture.stamp, fixture.seq), label, customerType, role).Scan(&id); err != nil {
		t.Fatalf("create User %s: %v", label, err)
	}
	return id
}

func (fixture *creditSettlementIntegrationFixture) createCompany(t *testing.T, mainID int64, label string) int64 {
	t.Helper()
	fixture.seq++
	var id int64
	if err := fixture.pool.QueryRow(context.Background(), `INSERT INTO companies
		(company_name,address,postal_code,locality,country,main_account_user_id)
		VALUES($1,'Street','1000','City','CH',$2) RETURNING id`,
		fmt.Sprintf("Settlement %s %d", label, fixture.seq), mainID).Scan(&id); err != nil {
		t.Fatalf("create Company %s: %v", label, err)
	}
	return id
}

func (fixture *creditSettlementIntegrationFixture) createInvoice(
	t *testing.T,
	customerID int64,
	companyID *int64,
	createdByID int64,
	total string,
) (int64, int64) {
	t.Helper()
	fixture.seq++
	paymentMode := "DELIVERY"
	if companyID != nil {
		paymentMode = "INVOICE"
	}
	var orderID int64
	if err := fixture.pool.QueryRow(context.Background(), `INSERT INTO orders
		(order_number,customer_user_id,company_id,created_by_user_id,status,payment_mode,payment_status,
		 planned_delivery_date,customer_name,delivery_address,delivery_postal_code,delivery_locality,delivery_country,
		 idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents,
		 total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents,customer_type)
		VALUES($1,$2,$3,$4,'DELIVERED',$5,'PENDING',CURRENT_DATE,'Settlement Customer','Street','1000','City','CH',
		       $6,$7,$8::NUMERIC,$8::NUMERIC,0,$8::NUMERIC,'CENT','CENT',0,
		       CASE WHEN $3::bigint IS NULL THEN 'INDIVIDUAL'::customer_type ELSE 'COMPANY'::customer_type END)
		RETURNING id`, fmt.Sprintf("FS-20260915-%06X", fixture.seq%0x1000000), customerID, companyID, createdByID, paymentMode,
		fmt.Sprintf("settlement-%d-%d", fixture.stamp, fixture.seq), make([]byte, 32), total).Scan(&orderID); err != nil {
		t.Fatalf("create Order: %v", err)
	}
	var invoiceID int64
	if err := fixture.pool.QueryRow(context.Background(), `INSERT INTO invoices
		(invoice_number,order_id,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
		 total_ht_cents,total_vat_cents,total_ttc_cents,total_ttc_rounding_policy,cash_rounding_cents,
		 seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,
		 document_policy)
		SELECT $1,customer_order.id,'Settlement Customer','Street','1000','City','CH',
		       customer_order.total_ht_cents,customer_order.total_vat_cents,customer_order.total_ttc_cents,
		       customer_order.total_ttc_rounding_policy,customer_order.cash_rounding_cents,
		       seller.legal_name,seller.address,seller.postal_code,seller.locality,seller.country,seller.email,seller.phone,
		       'STANDARD_V1'
		FROM orders AS customer_order CROSS JOIN seller_settings AS seller
		WHERE customer_order.id=$2 AND seller.id=1 RETURNING invoices.id`,
		fmt.Sprintf("INV-20260915-%06X", fixture.seq%0x1000000), orderID).Scan(&invoiceID); err != nil {
		t.Fatalf("create Invoice: %v", err)
	}
	return orderID, invoiceID
}

func (fixture *creditSettlementIntegrationFixture) createCreditNote(
	t *testing.T,
	ownerUserID, ownerCompanyID *int64,
	amount string,
	createdAt time.Time,
) int64 {
	t.Helper()
	return fixture.createCreditNoteWithSource(t, ownerUserID, ownerCompanyID, amount, amount, createdAt, 0)
}

func (fixture *creditSettlementIntegrationFixture) createCreditNoteWithSource(
	t *testing.T,
	ownerUserID, ownerCompanyID *int64,
	initial, remaining string,
	createdAt time.Time,
	sourceInvoiceOverride int64,
) int64 {
	t.Helper()
	var customerID, createdByID int64
	if ownerUserID != nil {
		customerID, createdByID = *ownerUserID, *ownerUserID
	} else {
		if err := fixture.pool.QueryRow(context.Background(), `SELECT main_account_user_id FROM companies WHERE id=$1`, *ownerCompanyID).Scan(&customerID); err != nil {
			t.Fatal(err)
		}
		createdByID = customerID
	}
	orderID, sourceInvoiceID := fixture.createInvoice(t, customerID, ownerCompanyID, createdByID, "100")
	if sourceInvoiceOverride > 0 {
		sourceInvoiceID = sourceInvoiceOverride
	}
	var itemID int64
	if err := fixture.pool.QueryRow(context.Background(), `INSERT INTO order_items
		(order_id,product_reference,product_name,quantity,unit_price_cents,line_total_cents,product_unit,vat_rate,line_ht_exact_cents)
		VALUES($1,$2,'Settlement product',1.000,100,100,'PIECE',0,100.000) RETURNING id`,
		orderID, fmt.Sprintf("SET-%d-%d", fixture.stamp, fixture.seq)).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	var claimID int64
	if err := fixture.pool.QueryRow(context.Background(), `INSERT INTO claims
		(order_id,order_item_id,reason,status,claimed_quantity,created_by_admin_user_id,resolved_at,resolved_by_admin_user_id,updated_at)
		VALUES($1,$2,'QUALITY_PROBLEM','ACCEPTED',1.000,$3,$4,$3,$4) RETURNING id`,
		orderID, itemID, fixture.adminID, createdAt).Scan(&claimID); err != nil {
		t.Fatal(err)
	}
	var outcomeID int64
	if err := fixture.pool.QueryRow(context.Background(), `INSERT INTO claim_outcomes
		(claim_id,outcome_type,created_by_admin_user_id,created_at)
		VALUES($1,'CREDIT_NOTE',$2,$3) RETURNING id`, claimID, fixture.adminID, createdAt).Scan(&outcomeID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(context.Background(), `INSERT INTO claim_events
		(claim_id,event_type,created_by_admin_user_id,created_at) VALUES($1,'ACCEPTED',$2,$3)`, claimID, fixture.adminID, createdAt); err != nil {
		t.Fatal(err)
	}
	var noteID int64
	if err := fixture.pool.QueryRow(context.Background(), `INSERT INTO credit_notes
		(claim_outcome_id,outcome_type,source_invoice_id,owner_user_id,owner_company_id,
		 initial_amount_cents,remaining_amount_cents,created_by_admin_user_id,created_at)
		VALUES($1,'CREDIT_NOTE',$2,$3,$4,$5::NUMERIC,$6::NUMERIC,$7,$8) RETURNING id`,
		outcomeID, sourceInvoiceID, ownerUserID, ownerCompanyID, initial, remaining, fixture.adminID, createdAt).Scan(&noteID); err != nil {
		t.Fatalf("create Credit Note: %v", err)
	}
	return noteID
}

func (fixture *creditSettlementIntegrationFixture) settle(
	t *testing.T,
	invoiceID int64,
	total string,
	owner CreditSettlementOwner,
) CreditSettlement {
	t.Helper()
	var result CreditSettlement
	err := NewTransactor(fixture.pool).WithinTransaction(context.Background(), func(store *TransactionStore) error {
		var settleErr error
		result, settleErr = store.SettleInvoiceCredits(context.Background(),
			CreditSettlementInvoice{ID: invoiceID, TotalTTC: settlementCents(t, total)}, owner)
		return settleErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (fixture *creditSettlementIntegrationFixture) setCreditBalance(t *testing.T, noteID int64, amount string) {
	t.Helper()
	if _, err := fixture.pool.Exec(context.Background(), `UPDATE credit_notes SET remaining_amount_cents=$2::NUMERIC WHERE id=$1`, noteID, amount); err != nil {
		t.Fatal(err)
	}
}

func (fixture *creditSettlementIntegrationFixture) assertCreditBalance(t *testing.T, noteID int64, expected string) {
	t.Helper()
	var balance string
	if err := fixture.pool.QueryRow(context.Background(), `SELECT remaining_amount_cents::text FROM credit_notes WHERE id=$1`, noteID).Scan(&balance); err != nil || balance != expected {
		t.Fatalf("Credit Note %d balance=%s err=%v want=%s", noteID, balance, err, expected)
	}
}

func (fixture *creditSettlementIntegrationFixture) assertAccountingInvariant(t *testing.T, noteID int64) {
	t.Helper()
	var valid bool
	if err := fixture.pool.QueryRow(context.Background(), `SELECT initial_amount_cents=remaining_amount_cents+
		COALESCE((SELECT SUM(amount_cents) FROM credit_note_usages WHERE credit_note_id=credit_notes.id),0)
		FROM credit_notes WHERE id=$1`, noteID).Scan(&valid); err != nil || !valid {
		t.Fatalf("Credit Note %d accounting invariant=%v err=%v", noteID, valid, err)
	}
}

func (fixture *creditSettlementIntegrationFixture) assertInvoiceSettlement(t *testing.T, invoiceID int64, applied, due string) {
	t.Helper()
	var gotApplied, gotDue string
	if err := fixture.pool.QueryRow(context.Background(), `SELECT credit_applied_cents::text,amount_due_cents::text
		FROM invoices WHERE id=$1`, invoiceID).Scan(&gotApplied, &gotDue); err != nil || gotApplied != applied || gotDue != due {
		t.Fatalf("Invoice %d settlement=%s/%s err=%v want=%s/%s", invoiceID, gotApplied, gotDue, err, applied, due)
	}
}

func (fixture *creditSettlementIntegrationFixture) assertOrderFinancialState(t *testing.T, orderID int64, paymentStatus string, settlementEvents int) {
	t.Helper()
	var gotPayment string
	var events int
	if err := fixture.pool.QueryRow(context.Background(), `SELECT payment_status::text,
		(SELECT COUNT(*) FROM order_events WHERE order_id=orders.id AND event_type='PAYMENT_SETTLED_BY_CREDIT')
		FROM orders WHERE id=$1`, orderID).Scan(&gotPayment, &events); err != nil || gotPayment != paymentStatus || events != settlementEvents {
		t.Fatalf("Order financial state payment=%s events=%d err=%v", gotPayment, events, err)
	}
}

func assertSettlementResult(t *testing.T, result CreditSettlement, applied, due string, noteIDs []int64, amounts []string) {
	t.Helper()
	if result.CreditApplied.PostgreSQLString() != applied || result.AmountDue.PostgreSQLString() != due || len(result.Usages) != len(noteIDs) {
		t.Fatalf("settlement applied=%s due=%s usages=%d want=%s/%s/%d",
			result.CreditApplied.PostgreSQLString(), result.AmountDue.PostgreSQLString(), len(result.Usages), applied, due, len(noteIDs))
	}
	for index := range noteIDs {
		usage := result.Usages[index]
		if usage.ID <= 0 || usage.CreditNoteID != noteIDs[index] || usage.Amount.PostgreSQLString() != amounts[index] || usage.UsedAt.IsZero() {
			t.Fatalf("usage %d=%+v want note=%d amount=%s", index, usage, noteIDs[index], amounts[index])
		}
	}
}

func assertDuplicateUsageRejected(t *testing.T, pool *pgxpool.Pool, usage CreditNoteUsage) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `INSERT INTO credit_note_usages
		(credit_note_id,invoice_id,amount_cents,created_by_user_id) VALUES($1,$2,1,NULL)`, usage.CreditNoteID, usage.InvoiceID)
	if err == nil {
		t.Fatal("duplicate Credit Note/Invoice usage accepted")
	}
}
