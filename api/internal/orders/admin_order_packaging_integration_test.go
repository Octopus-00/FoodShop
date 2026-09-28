package orders

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/invoices"
	"foodshop/api/internal/storage"
)

// La suite force succès, concurrence et échecs intermédiaires afin de prouver l'atomicité entre
// snapshots Invoice, mouvements Packaging, ledger et transition DELIVERED.
func TestAdminOrderDeliveredCompanyPackagingPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	transactor := NewTransactor(fixture.pool)
	validation := NewAdminOrderValidationService(transactor, testInvoiceIssuer(t))
	preparation := NewAdminOrderPreparationService(transactor)
	delivery := NewAdminOrderDeliveryService(transactor)
	delivered := NewAdminOrderDeliveredService(transactor)

	var mainID, employeeID, companyID int64
	email := fmt.Sprintf("packaging-company-%d@example.invalid", fixture.stamp)
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO users
(customer_number,email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,$2,'fixture-not-a-password','Packaging','Company','COMPANY','USER',TRUE) RETURNING id`, fmt.Sprintf("PACK-%d", fixture.stamp), email).Scan(&mainID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO companies
(company_name,address,postal_code,locality,country,email,active,main_account_user_id)
VALUES ($1,'Rue 1','1000','Lausanne','CH',$2,TRUE,$3) RETURNING id`, fmt.Sprintf("Packaging Company %d", fixture.stamp), email, mainID).Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO users
(email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,'fixture-not-a-password','Packaging','Employee','INDIVIDUAL','EMPLOYEE',TRUE) RETURNING id`, fmt.Sprintf("packaging-employee-%d@example.invalid", fixture.stamp)).Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM packaging_movements WHERE company_id=$1`, companyID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM invoice_packaging_lines WHERE invoice_id IN (SELECT id FROM invoices WHERE order_id IN (SELECT id FROM orders WHERE customer_user_id=$1))`, mainID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id IN (SELECT id FROM orders WHERE customer_user_id=$1))`, mainID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM invoices WHERE order_id IN (SELECT id FROM orders WHERE customer_user_id=$1)`, mainID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM orders WHERE customer_user_id=$1`, mainID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM companies WHERE id=$1`, companyID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM users WHERE id=$1`, employeeID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM users WHERE id=$1`, mainID)
	})

	createDelivery := func(t *testing.T, key string, variant, createdBy int64) Order {
		t.Helper()
		record := fixture.orderRecord(t, key, mainID, variant)
		record.Customer.CompanyID = &companyID
		record.Customer.CustomerType = OrderCustomerTypeCompany
		record.Customer.CustomerUserID = mainID
		record.Customer.CreatedByUserID = createdBy
		record.Customer.PaymentMode = PaymentModeInvoice
		companyName := "Packaging Company"
		record.Customer.CustomerName = &companyName
		var order Order
		if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, record)
			if err != nil {
				return err
			}
			if _, err = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)[:1]); err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, createdBy)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if err := validation.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); err != nil {
			t.Fatal(err)
		}
		_ = fixture.pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id=$1`, order.ID).Scan(&order.UpdatedAt)
		if err := preparation.StartOrderPreparation(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		_ = fixture.pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id=$1`, order.ID).Scan(&order.UpdatedAt)
		if err := delivery.StartOrderDelivery(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		_ = fixture.pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id=$1`, order.ID).Scan(&order.UpdatedAt)
		issued, err := invoices.NewReader(fixture.pool).GetByOrderID(ctx, order.ID)
		if err != nil || issued.DocumentPolicy != invoices.DocumentPolicyCompanyPackagingV2 || issued.OrderStatus != "DELIVERY" || issued.PDFStatus() != invoices.PDFStatusNotReady {
			t.Fatalf("pre-delivery invoice policy/status/readiness=%s/%s/%s err=%v", issued.DocumentPolicy, issued.OrderStatus, issued.PDFStatus(), err)
		}
		return order
	}

	activeTypes, err := (&TransactionStore{db: fixture.pool}).LockActivePackagingTypes(ctx)
	if err != nil || len(activeTypes) == 0 {
		t.Fatalf("types=%+v err=%v", activeTypes, err)
	}
	requestFor := func(order Order, deliveredFirst, returnedFirst int64) AdminOrderDeliveredRequest {
		items := make([]DeliveredPackaging, len(activeTypes))
		for index, itemType := range activeTypes {
			items[index] = DeliveredPackaging{PackagingTypeID: itemType.ID}
		}
		items[0].DeliveredQuantity = deliveredFirst
		items[0].ReturnedQuantity = returnedFirst
		return AdminOrderDeliveredRequest{ExpectedUpdatedAt: order.UpdatedAt, PackagingProvided: true, Packaging: items}
	}

	t.Run("atomic snapshots movements balance totals and existing PDF invariance", func(t *testing.T) {
		order := createDelivery(t, "packaging-success", 12001, mainID)
		var invoiceID int64
		var invoiceTotalsBefore, orderTotalsBefore string
		if err := fixture.pool.QueryRow(ctx, `SELECT i.id,row(i.total_ht_cents,i.total_vat_cents,i.total_ttc_cents)::text,row(o.total_ht_exact_cents,o.total_ht_cents,o.total_vat_cents,o.total_ttc_cents)::text FROM invoices i JOIN orders o ON o.id=i.order_id WHERE i.order_id=$1`, order.ID).Scan(&invoiceID, &invoiceTotalsBefore, &orderTotalsBefore); err != nil {
			t.Fatal(err)
		}
		if _, err := fixture.pool.Exec(ctx, `UPDATE invoices SET pdf_path='invoices/existing.pdf',pdf_sha256=decode(repeat('ab',32),'hex'),pdf_template_version='invoice-v1' WHERE id=$1`, invoiceID); err != nil {
			t.Fatal(err)
		}
		if _, err := fixture.pool.Exec(ctx, `INSERT INTO packaging_movements
(company_id,packaging_type_id,movement_type,quantity_delta,reason,created_by_user_id,occurred_at)
VALUES ($1,$2,'OPENING_BALANCE',20,'Fixture opening balance',$3,NOW())`, companyID, activeTypes[0].ID, fixture.otherOwnerID); err != nil {
			t.Fatal(err)
		}
		request := requestFor(order, 14, 17)
		for left, right := 0, len(request.Packaging)-1; left < right; left, right = left+1, right-1 {
			request.Packaging[left], request.Packaging[right] = request.Packaging[right], request.Packaging[left]
		}
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, request); err != nil {
			t.Fatal(err)
		}
		var status, policy, invoiceTotalsAfter, orderTotalsAfter, pdfPath, pdfHash, template string
		var snapshots, orderMovements, events int
		var balance int64
		var eventAt time.Time
		var movementTimes int
		if err := fixture.pool.QueryRow(ctx, `SELECT o.status::text,i.document_policy,row(i.total_ht_cents,i.total_vat_cents,i.total_ttc_cents)::text,row(o.total_ht_exact_cents,o.total_ht_cents,o.total_vat_cents,o.total_ttc_cents)::text,i.pdf_path,encode(i.pdf_sha256,'hex'),i.pdf_template_version,
(SELECT COUNT(*) FROM invoice_packaging_lines WHERE invoice_id=i.id),
(SELECT COUNT(*) FROM packaging_movements WHERE order_id=o.id),
(SELECT COUNT(*) FROM order_events WHERE order_id=o.id AND event_type='DELIVERED'),
(SELECT COALESCE(SUM(quantity_delta),0) FROM packaging_movements WHERE company_id=o.company_id AND packaging_type_id=$2),
(SELECT created_at FROM order_events WHERE order_id=o.id AND event_type='DELIVERED'),
(SELECT COUNT(DISTINCT occurred_at) FROM packaging_movements WHERE order_id=o.id)
FROM orders o JOIN invoices i ON i.order_id=o.id WHERE o.id=$1`, order.ID, activeTypes[0].ID).Scan(&status, &policy, &invoiceTotalsAfter, &orderTotalsAfter, &pdfPath, &pdfHash, &template, &snapshots, &orderMovements, &events, &balance, &eventAt, &movementTimes); err != nil {
			t.Fatal(err)
		}
		var movementAt time.Time
		if err := fixture.pool.QueryRow(ctx, `SELECT occurred_at FROM packaging_movements WHERE order_id=$1 LIMIT 1`, order.ID).Scan(&movementAt); err != nil {
			t.Fatal(err)
		}
		if status != "DELIVERED" || policy != invoices.DocumentPolicyCompanyPackagingV2 || snapshots != len(activeTypes) || orderMovements != 2 || events != 1 || balance != 17 || invoiceTotalsAfter != invoiceTotalsBefore || orderTotalsAfter != orderTotalsBefore || pdfPath != "invoices/existing.pdf" || pdfHash != "abababababababababababababababababababababababababababababababab" || template != "invoice-v1" || movementTimes != 1 || !movementAt.Equal(eventAt) {
			t.Fatalf("status=%s snapshots=%d movements=%d events=%d balance=%d invoice_totals=%s/%s order_totals=%s/%s pdf=%s/%s times=%s/%s", status, snapshots, orderMovements, events, balance, invoiceTotalsBefore, invoiceTotalsAfter, orderTotalsBefore, orderTotalsAfter, pdfPath, template, movementAt, eventAt)
		}
		var ownedMovements int
		if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM packaging_movements WHERE order_id=$1 AND company_id=$2 AND created_by_user_id=$3`, order.ID, companyID, fixture.otherOwnerID).Scan(&ownedMovements); err != nil || ownedMovements != 2 {
			t.Fatalf("main-account movement ownership=%d err=%v", ownedMovements, err)
		}
		rows, err := fixture.pool.Query(ctx, `SELECT l.packaging_type_id,l.name_snapshot,l.unit_value_cents_snapshot,l.sort_order_snapshot,l.delivered_quantity,l.returned_quantity
FROM invoice_packaging_lines l WHERE l.invoice_id=$1 ORDER BY l.sort_order_snapshot,l.packaging_type_id`, invoiceID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		index := 0
		for rows.Next() {
			var id int64
			var name string
			var value, sort int32
			var deliveredQuantity, returnedQuantity int64
			if err := rows.Scan(&id, &name, &value, &sort, &deliveredQuantity, &returnedQuantity); err != nil {
				t.Fatal(err)
			}
			expected := activeTypes[index]
			if id != expected.ID || name != expected.Name || value != expected.UnitValueCents || sort != expected.SortOrder || (index == 0 && (deliveredQuantity != 14 || returnedQuantity != 17)) || (index > 0 && (deliveredQuantity != 0 || returnedQuantity != 0)) {
				t.Fatalf("snapshot[%d]=%d/%s/%d/%d/%d/%d", index, id, name, value, sort, deliveredQuantity, returnedQuantity)
			}
			index++
		}
		var snapshotBefore, snapshotAfter string
		if err := fixture.pool.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(l) - 'id' - 'created_at' ORDER BY sort_order_snapshot,packaging_type_id),'[]')::text FROM invoice_packaging_lines l WHERE invoice_id=$1`, invoiceID).Scan(&snapshotBefore); err != nil {
			t.Fatal(err)
		}
		tx, err := fixture.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `UPDATE packaging_types SET name=name || ' changed',unit_value_cents=unit_value_cents+1,sort_order=2000000000,active=FALSE WHERE id=$1`, activeTypes[0].ID); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(l) - 'id' - 'created_at' ORDER BY sort_order_snapshot,packaging_type_id),'[]')::text FROM invoice_packaging_lines l WHERE invoice_id=$1`, invoiceID).Scan(&snapshotAfter); err != nil {
			t.Fatal(err)
		}
		if snapshotAfter != snapshotBefore {
			t.Fatalf("snapshot changed with current type: before=%s after=%s", snapshotBefore, snapshotAfter)
		}
		loaded, err := invoices.NewReader(fixture.pool).GetByOrderID(ctx, order.ID)
		if err != nil || loaded.DocumentPolicy != invoices.DocumentPolicyCompanyPackagingV2 || loaded.OrderStatus != "DELIVERED" || len(loaded.PackagingLines) != len(activeTypes) {
			t.Fatalf("reader policy/status/lines=%s/%s/%d err=%v", loaded.DocumentPolicy, loaded.OrderStatus, len(loaded.PackagingLines), err)
		}
		for index, line := range loaded.PackagingLines {
			if line.PackagingTypeID != activeTypes[index].ID || line.Name != activeTypes[index].Name || line.SortOrder != int(activeTypes[index].SortOrder) {
				t.Fatalf("reader packaging[%d]=%+v", index, line)
			}
		}
	})

	t.Run("a return can create a negative Company balance", func(t *testing.T) {
		if len(activeTypes) < 2 {
			t.Skip("at least two active packaging types are required")
		}
		order := createDelivery(t, "packaging-negative-balance", 12005, mainID)
		request := requestFor(order, 0, 0)
		request.Packaging[1].ReturnedQuantity = 5
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, request); err != nil {
			t.Fatal(err)
		}
		var balance int64
		if err := fixture.pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_delta),0) FROM packaging_movements WHERE company_id=$1 AND packaging_type_id=$2`, companyID, activeTypes[1].ID).Scan(&balance); err != nil {
			t.Fatal(err)
		}
		if balance != -5 {
			t.Fatalf("balance=%d", balance)
		}
	})

	t.Run("an Employee-created order charges the Order Company and records the Admin actor", func(t *testing.T) {
		order := createDelivery(t, "packaging-employee-order", 12006, employeeID)
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, requestFor(order, 3, 1)); err != nil {
			t.Fatal(err)
		}
		var movementCompanyID, actorID int64
		var policy string
		if err := fixture.pool.QueryRow(ctx, `SELECT m.company_id,m.created_by_user_id,i.document_policy FROM packaging_movements m JOIN invoices i ON i.order_id=m.order_id WHERE m.order_id=$1 ORDER BY m.id LIMIT 1`, order.ID).Scan(&movementCompanyID, &actorID, &policy); err != nil {
			t.Fatal(err)
		}
		if movementCompanyID != companyID || actorID != fixture.otherOwnerID || policy != invoices.DocumentPolicyCompanyPackagingV2 {
			t.Fatalf("company/actor/policy=%d/%d/%s", movementCompanyID, actorID, policy)
		}
		issued, err := invoices.NewReader(fixture.pool).GetByOrderID(ctx, order.ID)
		if err != nil || issued.PDFStatus() != invoices.PDFStatusReadyToGenerate || len(issued.PackagingLines) != len(activeTypes) {
			t.Fatalf("employee Company invoice readiness=%s lines=%d err=%v", issued.PDFStatus(), len(issued.PackagingLines), err)
		}
		documentRoot := t.TempDir()
		documents, err := storage.NewLocalDocumentStore(documentRoot)
		if err != nil {
			t.Fatal(err)
		}
		pdfService := invoices.NewPDFService(invoices.NewReader(fixture.pool), invoices.NewPDFRepository(fixture.pool),
			invoices.NewPDFRenderer(testInvoiceLogoStore(t)), documents)
		results := make(chan invoices.PDFGeneration, 2)
		errorsChannel := make(chan error, 2)
		var wait sync.WaitGroup
		for range 2 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				result, generateErr := pdfService.Generate(ctx, order.ID)
				results <- result
				errorsChannel <- generateErr
			}()
		}
		wait.Wait()
		close(results)
		close(errorsChannel)
		created := 0
		for result := range results {
			if result.Created {
				created++
			}
			if result.Artifact.TemplateVersion != invoices.PDFTemplateVersionV7 {
				t.Fatalf("employee Company template=%s", result.Artifact.TemplateVersion)
			}
		}
		for generateErr := range errorsChannel {
			if generateErr != nil {
				t.Fatal(generateErr)
			}
		}
		files, globErr := filepath.Glob(filepath.Join(documentRoot, "invoices", "*.pdf"))
		if globErr != nil || created != 1 || len(files) != 1 {
			t.Fatalf("employee Company PDF concurrency created=%d files=%d err=%v", created, len(files), globErr)
		}
		withPDF, opened, openErr := pdfService.Open(ctx, order.ID)
		if openErr != nil || withPDF.PDF == nil || withPDF.PDF.TemplateVersion != invoices.PDFTemplateVersionV7 || opened.Content == nil {
			t.Fatalf("employee Company official PDF=%+v err=%v", withPDF.PDF, openErr)
		}
		_ = opened.Content.Close()
	})

	t.Run("invalid complete set rolls everything back", func(t *testing.T) {
		order := createDelivery(t, "packaging-invalid", 12002, mainID)
		request := requestFor(order, 1, 0)
		request.Packaging = request.Packaging[:len(request.Packaging)-1]
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, request); !errors.Is(err, ErrInvalidPackaging) {
			t.Fatalf("err=%v", err)
		}
		var status string
		var snapshots, movements, events int
		if err := fixture.pool.QueryRow(ctx, `SELECT status::text,
(SELECT COUNT(*) FROM invoice_packaging_lines l JOIN invoices i ON i.id=l.invoice_id WHERE i.order_id=o.id),
(SELECT COUNT(*) FROM packaging_movements WHERE order_id=o.id),
(SELECT COUNT(*) FROM order_events WHERE order_id=o.id AND event_type='DELIVERED') FROM orders o WHERE id=$1`, order.ID).Scan(&status, &snapshots, &movements, &events); err != nil {
			t.Fatal(err)
		}
		if status != "DELIVERY" || snapshots != 0 || movements != 0 || events != 0 {
			t.Fatalf("partial state=%s/%d/%d/%d", status, snapshots, movements, events)
		}
	})

	t.Run("a failure after partial packaging writes rolls the transaction back", func(t *testing.T) {
		if len(activeTypes) < 2 {
			t.Skip("at least two active packaging types are required")
		}
		order := createDelivery(t, "packaging-write-failure", 12004, mainID)
		var invoiceID int64
		if err := fixture.pool.QueryRow(ctx, `SELECT id FROM invoices WHERE order_id=$1`, order.ID).Scan(&invoiceID); err != nil {
			t.Fatal(err)
		}
		blocked := activeTypes[1]
		if _, err := fixture.pool.Exec(ctx, `INSERT INTO invoice_packaging_lines
(invoice_id,packaging_type_id,name_snapshot,unit_value_cents_snapshot,sort_order_snapshot,delivered_quantity,returned_quantity)
VALUES ($1,$2,$3,$4,$5,0,0)`, invoiceID, blocked.ID, blocked.Name, blocked.UnitValueCents, blocked.SortOrder); err != nil {
			t.Fatal(err)
		}
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, requestFor(order, 4, 2)); err == nil {
			t.Fatal("duplicate snapshot failure was accepted")
		}
		var status string
		var snapshots, movements, events int
		if err := fixture.pool.QueryRow(ctx, `SELECT status::text,
(SELECT COUNT(*) FROM invoice_packaging_lines WHERE invoice_id=$2),
(SELECT COUNT(*) FROM packaging_movements WHERE order_id=o.id),
(SELECT COUNT(*) FROM order_events WHERE order_id=o.id AND event_type='DELIVERED')
FROM orders o WHERE id=$1`, order.ID, invoiceID).Scan(&status, &snapshots, &movements, &events); err != nil {
			t.Fatal(err)
		}
		if status != "DELIVERY" || snapshots != 1 || movements != 0 || events != 0 {
			t.Fatalf("partial state=%s/%d/%d/%d", status, snapshots, movements, events)
		}
	})

	t.Run("concurrent finalizations have one complete winner", func(t *testing.T) {
		order := createDelivery(t, "packaging-concurrent", 12003, mainID)
		requests := []AdminOrderDeliveredRequest{requestFor(order, 2, 1), requestFor(order, 8, 3)}
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wait sync.WaitGroup
		for _, request := range requests {
			request := request
			wait.Add(1)
			go func() {
				defer wait.Done()
				<-start
				errs <- delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, request)
			}()
		}
		close(start)
		wait.Wait()
		close(errs)
		success, conflict := 0, 0
		for err := range errs {
			if err == nil {
				success++
			} else if errors.Is(err, ErrInvalidOrderTransition) || errors.Is(err, ErrStaleOrder) {
				conflict++
			} else {
				t.Fatal(err)
			}
		}
		var snapshots, movements, events int
		_ = fixture.pool.QueryRow(ctx, `SELECT
(SELECT COUNT(*) FROM invoice_packaging_lines l JOIN invoices i ON i.id=l.invoice_id WHERE i.order_id=$1),
(SELECT COUNT(*) FROM packaging_movements WHERE order_id=$1),
(SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='DELIVERED')`, order.ID).Scan(&snapshots, &movements, &events)
		if success != 1 || conflict != 1 || snapshots != len(activeTypes) || movements != 2 || events != 1 {
			t.Fatalf("success=%d conflict=%d snapshots=%d movements=%d events=%d", success, conflict, snapshots, movements, events)
		}
	})
}
