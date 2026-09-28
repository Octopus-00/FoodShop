package orders

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// Ces scénarios sérialisent validation et règlement par propriétaire économique ; toute erreur
// après consommation d'un avoir doit restaurer Order, Invoice, Credit Note et Stock ensemble.
func TestAdminOrderValidationCreditSettlementPostgreSQL(t *testing.T) {
	fixture := newValidationCreditIntegrationFixture(t)

	t.Run("no Credit Note preserves pending payment", func(t *testing.T) {
		ownerID := fixture.createUser(t, "validation-no-credit", "COMPANY", "USER")
		companyID := fixture.createCompany(t, ownerID, "Validation no credit")
		orderID, _ := fixture.createPendingOrder(t, ownerID, &companyID, ownerID)
		fixture.validate(t, orderID)
		fixture.assertValidationState(t, orderID, "VALIDATED", "PENDING", "0", "1000", []string{"CREATED", "VALIDATED"})
	})

	t.Run("partial Credit Note keeps exact cent amount due without second rounding", func(t *testing.T) {
		ownerID := fixture.createUser(t, "validation-partial", "COMPANY", "USER")
		companyID := fixture.createCompany(t, ownerID, "Validation partial")
		noteID := fixture.createCreditNote(t, nil, &companyID, "103", fixture.instant)
		orderID, _ := fixture.createPendingOrder(t, ownerID, &companyID, ownerID)
		fixture.validate(t, orderID)
		fixture.assertValidationState(t, orderID, "VALIDATED", "PENDING", "103", "897", []string{"CREATED", "VALIDATED"})
		fixture.assertCreditBalance(t, noteID, "0")
		fixture.assertAccountingInvariant(t, noteID)
	})

	t.Run("Individual ownership consumes the personal Credit Note", func(t *testing.T) {
		ownerID := fixture.createUser(t, "validation-individual", "INDIVIDUAL", "USER")
		noteID := fixture.createCreditNote(t, &ownerID, nil, "5000", fixture.instant)
		orderID, _ := fixture.createPendingOrder(t, ownerID, nil, ownerID)
		fixture.validate(t, orderID)
		fixture.assertValidationState(t, orderID, "VALIDATED", "PAID", "5000", "0",
			[]string{"CREATED", "VALIDATED", "PAYMENT_SETTLED_BY_CREDIT"})
		fixture.assertCreditBalance(t, noteID, "0")
	})

	t.Run("full FIFO Credit Notes pay the Order and preserve event order and actor", func(t *testing.T) {
		ownerID := fixture.createUser(t, "validation-full", "COMPANY", "USER")
		companyID := fixture.createCompany(t, ownerID, "Validation full")
		first := fixture.createCreditNote(t, nil, &companyID, "300", fixture.instant)
		second := fixture.createCreditNote(t, nil, &companyID, "700", fixture.instant.Add(time.Second))
		orderID, _ := fixture.createPendingOrder(t, ownerID, &companyID, ownerID)
		fixture.validate(t, orderID)
		fixture.assertValidationState(t, orderID, "VALIDATED", "PAID", "1000", "0",
			[]string{"CREATED", "VALIDATED", "PAYMENT_SETTLED_BY_CREDIT"})
		fixture.assertUsageFIFO(t, orderID, []int64{first, second}, []string{"300", "700"})
		var actor int64
		if err := fixture.pool.QueryRow(context.Background(), `SELECT created_by_user_id FROM order_events
			WHERE order_id=$1 AND event_type='PAYMENT_SETTLED_BY_CREDIT'`, orderID).Scan(&actor); err != nil || actor != fixture.adminID {
			t.Fatalf("settlement event actor=%d err=%v", actor, err)
		}
		for _, noteID := range []int64{first, second} {
			fixture.assertAccountingInvariant(t, noteID)
		}
	})

	t.Run("Employee-created Company Order consumes only Company Credit Notes", func(t *testing.T) {
		mainID := fixture.createUser(t, "validation-company-main", "COMPANY", "USER")
		employeeID := fixture.createUser(t, "validation-company-employee", "INDIVIDUAL", "EMPLOYEE")
		companyID := fixture.createCompany(t, mainID, "Validation employee")
		companyNote := fixture.createCreditNote(t, nil, &companyID, "1000", fixture.instant)
		personalNote := fixture.createCreditNote(t, &mainID, nil, "1000", fixture.instant.Add(-time.Second))
		orderID, _ := fixture.createPendingOrder(t, mainID, &companyID, employeeID)
		fixture.validate(t, orderID)
		fixture.assertValidationState(t, orderID, "VALIDATED", "PAID", "1000", "0",
			[]string{"CREATED", "VALIDATED", "PAYMENT_SETTLED_BY_CREDIT"})
		fixture.assertCreditBalance(t, companyNote, "0")
		fixture.assertCreditBalance(t, personalNote, "1000")
	})

	t.Run("successful validation is idempotent and manual payment stays refused", func(t *testing.T) {
		ownerID := fixture.createUser(t, "validation-idempotent", "COMPANY", "USER")
		companyID := fixture.createCompany(t, ownerID, "Validation idempotent")
		fixture.createCreditNote(t, nil, &companyID, "1000", fixture.instant)
		orderID, _ := fixture.createPendingOrder(t, ownerID, &companyID, ownerID)
		fixture.validate(t, orderID)
		if err := fixture.service.ValidateOrder(context.Background(), fixture.adminID, orderID); !errors.Is(err, ErrInvalidOrderTransition) {
			t.Fatalf("repeated validation=%v", err)
		}
		var updatedAt time.Time
		if err := fixture.pool.QueryRow(context.Background(), `SELECT updated_at FROM orders WHERE id=$1`, orderID).Scan(&updatedAt); err != nil {
			t.Fatal(err)
		}
		if err := NewAdminOrderPaymentService(NewTransactor(fixture.pool)).MarkOrderPaid(
			context.Background(), fixture.adminID, orderID, updatedAt,
		); !errors.Is(err, ErrPaymentAlreadyRecorded) {
			t.Fatalf("manual payment after automatic settlement=%v", err)
		}
		fixture.assertValidationState(t, orderID, "VALIDATED", "PAID", "1000", "0",
			[]string{"CREATED", "VALIDATED", "PAYMENT_SETTLED_BY_CREDIT"})
	})
}

func TestAdminOrderValidationCreditSettlementRollbackPostgreSQL(t *testing.T) {
	fixture := newValidationCreditIntegrationFixture(t)
	for _, test := range []struct {
		name, table, condition string
	}{
		{name: "settlement", table: "credit_note_usages", condition: "TRUE"},
		{name: "SetOrderValidated", table: "orders", condition: "NEW.status = 'VALIDATED'"},
		{name: "VALIDATED event", table: "order_events", condition: "NEW.event_type = 'VALIDATED'"},
		{name: "SetOrderPaid", table: "orders", condition: "NEW.payment_status = 'PAID'"},
		{name: "PAYMENT_SETTLED_BY_CREDIT event", table: "order_events", condition: "NEW.event_type = 'PAYMENT_SETTLED_BY_CREDIT'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ownerID := fixture.createUser(t, "validation-rollback-"+test.name, "COMPANY", "USER")
			companyID := fixture.createCompany(t, ownerID, "Validation rollback "+test.name)
			noteID := fixture.createCreditNote(t, nil, &companyID, "1000", fixture.instant)
			orderID, itemID := fixture.createPendingOrder(t, ownerID, &companyID, ownerID)
			fixture.installFailureTrigger(t, test.table, test.condition)
			err := fixture.service.ValidateOrder(context.Background(), fixture.adminID, orderID)
			fixture.dropFailureTrigger(t, test.table)
			if err == nil {
				t.Fatalf("%s failure unexpectedly committed", test.name)
			}
			fixture.assertCompleteRollback(t, orderID, itemID, noteID)
		})
	}
}

func TestAdminOrderValidationConcurrentCreditSettlementPostgreSQL(t *testing.T) {
	fixture := newValidationCreditIntegrationFixture(t)

	t.Run("same Order has one validation winner and one settlement", func(t *testing.T) {
		ownerID := fixture.createUser(t, "validation-concurrent-order", "COMPANY", "USER")
		companyID := fixture.createCompany(t, ownerID, "Validation concurrent Order")
		noteID := fixture.createCreditNote(t, nil, &companyID, "1000", fixture.instant)
		orderID, _ := fixture.createPendingOrder(t, ownerID, &companyID, ownerID)
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wait sync.WaitGroup
		for range 2 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				<-start
				errs <- fixture.service.ValidateOrder(context.Background(), fixture.adminID, orderID)
			}()
		}
		close(start)
		wait.Wait()
		close(errs)
		successes, conflicts := 0, 0
		for err := range errs {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrInvalidOrderTransition):
				conflicts++
			default:
				t.Fatal(err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("concurrent same Order successes=%d conflicts=%d", successes, conflicts)
		}
		fixture.assertValidationState(t, orderID, "VALIDATED", "PAID", "1000", "0",
			[]string{"CREATED", "VALIDATED", "PAYMENT_SETTLED_BY_CREDIT"})
		fixture.assertCreditBalance(t, noteID, "0")
		fixture.assertAccountingInvariant(t, noteID)
	})

	t.Run("different Orders of the same owner cannot double consume", func(t *testing.T) {
		ownerID := fixture.createUser(t, "validation-concurrent", "COMPANY", "USER")
		companyID := fixture.createCompany(t, ownerID, "Validation concurrent")
		noteID := fixture.createCreditNote(t, nil, &companyID, "1000", fixture.instant)
		orderA, _ := fixture.createPendingOrder(t, ownerID, &companyID, ownerID)
		orderB, _ := fixture.createPendingOrder(t, ownerID, &companyID, ownerID)

		start := make(chan struct{})
		errs := make(chan error, 2)
		var wait sync.WaitGroup
		for _, orderID := range []int64{orderA, orderB} {
			wait.Add(1)
			go func(id int64) {
				defer wait.Done()
				<-start
				errs <- fixture.service.ValidateOrder(context.Background(), fixture.adminID, id)
			}(orderID)
		}
		close(start)
		wait.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		var paid, pending int
		if err := fixture.pool.QueryRow(context.Background(), `SELECT
		COUNT(*) FILTER (WHERE payment_status='PAID'), COUNT(*) FILTER (WHERE payment_status='PENDING')
		FROM orders WHERE id=ANY($1)`, []int64{orderA, orderB}).Scan(&paid, &pending); err != nil {
			t.Fatal(err)
		}
		if paid != 1 || pending != 1 {
			t.Fatalf("concurrent payments paid=%d pending=%d", paid, pending)
		}
		fixture.assertCreditBalance(t, noteID, "0")
		fixture.assertAccountingInvariant(t, noteID)
	})
}

type validationCreditIntegrationFixture struct {
	*creditSettlementIntegrationFixture
	ordersFixture orderIntegrationFixture
	service       *AdminOrderValidationService
	productID     int64
}

func newValidationCreditIntegrationFixture(t *testing.T) *validationCreditIntegrationFixture {
	t.Helper()
	base := newCreditSettlementIntegrationFixture(t)
	ordersFixture := orderIntegrationFixture{pool: base.pool, stamp: base.stamp}
	mustScanCatalog(t, base.pool, `INSERT INTO categories(name) VALUES ($1) RETURNING id`,
		&ordersFixture.categoryID, fmt.Sprintf("Credit validation category %d", base.stamp))
	mustScanCatalog(t, base.pool, `INSERT INTO subcategories(category_id,name) VALUES ($1,$2) RETURNING id`,
		&ordersFixture.subcategoryID, ordersFixture.categoryID, fmt.Sprintf("Credit validation subcategory %d", base.stamp))
	mustScanCatalog(t, base.pool, `INSERT INTO categories(customer_type,name) VALUES ('COMPANY',$1) RETURNING id`,
		&ordersFixture.companyCategoryID, fmt.Sprintf("Credit validation company category %d", base.stamp))
	mustScanCatalog(t, base.pool, `INSERT INTO subcategories(customer_type,category_id,name) VALUES ('COMPANY',$1,$2) RETURNING id`,
		&ordersFixture.companySubcategoryID, ordersFixture.companyCategoryID, fmt.Sprintf("Credit validation company subcategory %d", base.stamp))
	mustScanCatalog(t, base.pool, `INSERT INTO tax_categories(name,rate,active) VALUES ($1,0,TRUE) RETURNING id`,
		&ordersFixture.taxID, fmt.Sprintf("Credit validation tax %d", base.stamp))
	var productID int64
	mustScanCatalog(t, base.pool, `INSERT INTO products
		(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
		VALUES ($1,'Credit validation product',$2,$3,5000,'KG',$4,0,TRUE) RETURNING id`, &productID,
		fmt.Sprintf("CREDIT-VALIDATION-%d", base.stamp), ordersFixture.categoryID, ordersFixture.subcategoryID, ordersFixture.taxID)
	mustCustomerExec(t, base.pool, `INSERT INTO catalog_product_publications
		(product_id,customer_type,category_id,subcategory_id,price_cents,active)
		VALUES ($1,'COMPANY',$2,$3,1000,TRUE)`, productID, ordersFixture.companyCategoryID, ordersFixture.companySubcategoryID)
	mustCustomerExec(t, base.pool, `INSERT INTO stocks(product_id,quantity) VALUES ($1,100.000)`, productID)
	ordersFixture.productIDs = []int64{productID}
	return &validationCreditIntegrationFixture{
		creditSettlementIntegrationFixture: base,
		ordersFixture:                      ordersFixture,
		service:                            NewAdminOrderValidationService(NewTransactor(base.pool), testInvoiceIssuer(t)),
		productID:                          productID,
	}
}

func (fixture *validationCreditIntegrationFixture) createPendingOrder(
	t *testing.T, customerID int64, companyID *int64, createdByID int64,
) (int64, int64) {
	t.Helper()
	fixture.seq++
	record := fixture.ordersFixture.orderRecord(t, fmt.Sprintf("credit-validation-%d", fixture.seq), customerID, fixture.seq+1000)
	record.Customer.CreatedByUserID = createdByID
	record.Customer.CompanyID = companyID
	if companyID != nil {
		record.Customer.CustomerType = OrderCustomerTypeCompany
		record.Customer.PaymentMode = PaymentModeInvoice
	}
	quantity, err := ParseQuantity("1.000")
	if err != nil {
		t.Fatal(err)
	}
	item := fixture.ordersFixture.itemRecords(t)[0]
	item.Quantity = quantity
	item.LineHTExact = persistedExactForRepositoryTest(t, "100.000", maxLineMilliCents)
	item.LineTotal = persistedCentsForRepositoryTest(t, 100)
	var order Order
	var items []OrderItem
	err = NewTransactor(fixture.pool).WithinTransaction(context.Background(), func(store *TransactionStore) error {
		var insertErr error
		order, insertErr = store.InsertOrder(context.Background(), record)
		if insertErr != nil {
			return insertErr
		}
		items, insertErr = store.InsertOrderItems(context.Background(), order.ID, []CreateOrderItemRecord{item})
		if insertErr != nil {
			return insertErr
		}
		_, insertErr = store.InsertCreatedEvent(context.Background(), order.ID, createdByID)
		return insertErr
	})
	if err != nil {
		t.Fatalf("create pending Order: %v: %v", err, errors.Unwrap(err))
	}
	return order.ID, items[0].ID
}

func (fixture *validationCreditIntegrationFixture) validate(t *testing.T, orderID int64) {
	t.Helper()
	if err := fixture.service.ValidateOrder(context.Background(), fixture.adminID, orderID); err != nil {
		t.Fatal(err)
	}
}

func (fixture *validationCreditIntegrationFixture) installFailureTrigger(t *testing.T, table, condition string) {
	t.Helper()
	statement := fmt.Sprintf(`CREATE FUNCTION fail_validation_credit_step() RETURNS trigger
		LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced validation Credit Settlement failure'; END $$;
		CREATE TRIGGER fail_validation_credit_step BEFORE INSERT OR UPDATE ON %s
		FOR EACH ROW WHEN (%s) EXECUTE FUNCTION fail_validation_credit_step()`, table, condition)
	if _, err := fixture.pool.Exec(context.Background(), statement); err != nil {
		t.Fatal(err)
	}
}

func (fixture *validationCreditIntegrationFixture) dropFailureTrigger(t *testing.T, table string) {
	t.Helper()
	statement := fmt.Sprintf(`DROP TRIGGER fail_validation_credit_step ON %s;
		DROP FUNCTION fail_validation_credit_step()`, table)
	if _, err := fixture.pool.Exec(context.Background(), statement); err != nil {
		t.Fatal(err)
	}
}

func (fixture *validationCreditIntegrationFixture) assertValidationState(
	t *testing.T, orderID int64, status, payment, applied, due string, eventTypes []string,
) {
	t.Helper()
	var gotStatus, gotPayment, gotApplied, gotDue string
	if err := fixture.pool.QueryRow(context.Background(), `SELECT o.status::text,o.payment_status::text,
		i.credit_applied_cents::text,i.amount_due_cents::text FROM orders o JOIN invoices i ON i.order_id=o.id
		WHERE o.id=$1`, orderID).Scan(&gotStatus, &gotPayment, &gotApplied, &gotDue); err != nil {
		t.Fatal(err)
	}
	rows, err := fixture.pool.Query(context.Background(), `SELECT event_type::text FROM order_events WHERE order_id=$1 ORDER BY id`, orderID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var gotEvents []string
	for rows.Next() {
		var eventType string
		if err := rows.Scan(&eventType); err != nil {
			t.Fatal(err)
		}
		gotEvents = append(gotEvents, eventType)
	}
	if gotStatus != status || gotPayment != payment || gotApplied != applied || gotDue != due || fmt.Sprint(gotEvents) != fmt.Sprint(eventTypes) {
		t.Fatalf("state=%s/%s settlement=%s/%s events=%v want=%s/%s %s/%s %v",
			gotStatus, gotPayment, gotApplied, gotDue, gotEvents, status, payment, applied, due, eventTypes)
	}
}

func (fixture *validationCreditIntegrationFixture) assertUsageFIFO(
	t *testing.T, orderID int64, noteIDs []int64, amounts []string,
) {
	t.Helper()
	rows, err := fixture.pool.Query(context.Background(), `SELECT u.credit_note_id,u.amount_cents::text
		FROM credit_note_usages u JOIN invoices i ON i.id=u.invoice_id WHERE i.order_id=$1 ORDER BY u.id`, orderID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	index := 0
	for rows.Next() {
		var noteID int64
		var amount string
		if err := rows.Scan(&noteID, &amount); err != nil {
			t.Fatal(err)
		}
		if index >= len(noteIDs) || noteID != noteIDs[index] || amount != amounts[index] {
			t.Fatalf("usage %d=%d/%s", index, noteID, amount)
		}
		index++
	}
	if index != len(noteIDs) {
		t.Fatalf("usage count=%d want=%d", index, len(noteIDs))
	}
}

func (fixture *validationCreditIntegrationFixture) assertCompleteRollback(t *testing.T, orderID, itemID, noteID int64) {
	t.Helper()
	var status, payment, stock, balance string
	var invoicesCount, usages, movements, terminalEvents int
	ctx := context.Background()
	if err := fixture.pool.QueryRow(ctx, `SELECT status::text,payment_status::text FROM orders WHERE id=$1`, orderID).Scan(&status, &payment); err != nil {
		t.Fatal(err)
	}
	_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productID).Scan(&stock)
	_ = fixture.pool.QueryRow(ctx, `SELECT remaining_amount_cents::text FROM credit_notes WHERE id=$1`, noteID).Scan(&balance)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE order_id=$1`, orderID).Scan(&invoicesCount)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM credit_note_usages u JOIN invoices i ON i.id=u.invoice_id WHERE i.order_id=$1`, orderID).Scan(&usages)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id=$1`, itemID).Scan(&movements)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type IN ('VALIDATED','PAYMENT_SETTLED_BY_CREDIT')`, orderID).Scan(&terminalEvents)
	if status != "PENDING" || payment != "PENDING" || stock != "100.000" || balance != "1000" ||
		invoicesCount != 0 || usages != 0 || movements != 0 || terminalEvents != 0 {
		t.Fatalf("rollback status=%s/%s stock=%s balance=%s invoice=%d usages=%d movements=%d events=%d",
			status, payment, stock, balance, invoicesCount, usages, movements, terminalEvents)
	}
}
