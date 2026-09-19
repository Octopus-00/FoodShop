package orders

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/invoices"
	"foodshop/api/internal/storage"
)

func TestAdminOrderPaymentPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=4000 WHERE id=ANY($1)`, fixture.productIDs)
	validation := NewAdminOrderValidationService(NewTransactor(fixture.pool), testInvoiceIssuer(t))
	payment := NewAdminOrderPaymentService(NewTransactor(fixture.pool))
	var companyUserID, companyID int64
	companyEmail := fmt.Sprintf("payment-company-%d@example.invalid", fixture.stamp)
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO users
        (customer_number,email,password_hash,first_name,last_name,customer_type,role,address,postal_code,locality,country,active)
        VALUES ($1,$2,'fixture-not-a-password','Payment','Company','COMPANY','USER','Rue 1','1000','Lausanne','CH',TRUE)
        RETURNING id`, fmt.Sprintf("PAY-C-%d", fixture.stamp), companyEmail).Scan(&companyUserID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO companies
        (company_name,address,postal_code,locality,country,email,active,main_account_user_id)
        VALUES ($1,'Rue 1','1000','Lausanne','CH',$2,TRUE,$3) RETURNING id`, fmt.Sprintf("Payment Company %d", fixture.stamp), companyEmail, companyUserID).Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM stock_movements WHERE order_item_id IN (SELECT oi.id FROM order_items oi JOIN orders o ON o.id=oi.order_id WHERE o.customer_user_id=$1)`, companyUserID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM invoices WHERE order_id IN (SELECT id FROM orders WHERE customer_user_id=$1)`, companyUserID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM orders WHERE customer_user_id=$1`, companyUserID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM companies WHERE id=$1`, companyID)
		_, _ = fixture.pool.Exec(cleanup, `DELETE FROM users WHERE id=$1`, companyUserID)
	})

	create := func(t *testing.T, key string, variant int64, mode PaymentMode, validate bool) Order {
		t.Helper()
		record := fixture.orderRecord(t, key, fixture.ownerID, variant)
		record.Customer.PaymentMode = mode
		if mode == PaymentModeInvoice {
			record.Customer.CustomerUserID = companyUserID
			record.Customer.CreatedByUserID = companyUserID
			record.Customer.CompanyID = &companyID
			record.Customer.CustomerType = OrderCustomerTypeCompany
			companyName := "Payment Company"
			record.Customer.CustomerName = &companyName
		}
		var order Order
		if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, record)
			if err != nil {
				return err
			}
			if _, err = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)[:1]); err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, record.Customer.CreatedByUserID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if validate {
			if err := validation.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); err != nil {
				t.Fatal(err)
			}
		}
		if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.GetOrder(ctx, order.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return order
	}

	t.Run("individual and company keep mode totals invoice PDF stock and order status", func(t *testing.T) {
		for index, mode := range []PaymentMode{PaymentModeDelivery, PaymentModeInvoice} {
			order := create(t, "payment-mode-"+string(mode), int64(300+index), mode, true)
			fakeHash := make([]byte, 32)
			fakeHash[0] = byte(index + 1)
			if _, err := fixture.pool.Exec(ctx, `UPDATE invoices SET pdf_path=$2,pdf_sha256=$3,pdf_template_version='invoice-v1' WHERE order_id=$1`, order.ID, fmt.Sprintf("invoices/payment-%d.pdf", order.ID), fakeHash); err != nil {
				t.Fatal(err)
			}
			var beforeStatus, beforeMode, beforeOrderTotal, beforeInvoiceTotal, beforeStock, beforePDFPath, beforePDFVersion string
			var beforeHash []byte
			var beforeMovements, beforeItems, beforeVAT int
			if err := fixture.pool.QueryRow(ctx, `SELECT o.status::text,o.payment_mode::text,o.total_ttc_cents::text,
                i.total_ttc_cents::text,i.pdf_path,i.pdf_sha256,i.pdf_template_version,
                s.quantity::text,
                (SELECT COUNT(*) FROM stock_movements sm JOIN order_items oi ON oi.id=sm.order_item_id WHERE oi.order_id=o.id),
                (SELECT COUNT(*) FROM invoice_items ii WHERE ii.invoice_id=i.id),
                (SELECT COUNT(*) FROM invoice_vat_summaries iv WHERE iv.invoice_id=i.id)
              FROM orders o JOIN invoices i ON i.order_id=o.id JOIN stocks s ON s.product_id=$2 WHERE o.id=$1`, order.ID, fixture.productIDs[0]).Scan(&beforeStatus, &beforeMode, &beforeOrderTotal, &beforeInvoiceTotal, &beforePDFPath, &beforeHash, &beforePDFVersion, &beforeStock, &beforeMovements, &beforeItems, &beforeVAT); err != nil {
				t.Fatal(err)
			}
			if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
				t.Fatal(err)
			}
			var status, paymentStatus, modeAfter, orderTotal, invoiceTotal, stock, pdfPath, pdfVersion string
			var updatedAt time.Time
			var hash []byte
			var movements, items, vat, events, itemColumnsNonNull int
			if err := fixture.pool.QueryRow(ctx, `SELECT o.status::text,o.payment_status::text,o.payment_mode::text,o.updated_at,
                o.total_ttc_cents::text,i.total_ttc_cents::text,i.pdf_path,i.pdf_sha256,i.pdf_template_version,s.quantity::text,
                (SELECT COUNT(*) FROM stock_movements sm JOIN order_items oi ON oi.id=sm.order_item_id WHERE oi.order_id=o.id),
                (SELECT COUNT(*) FROM invoice_items ii WHERE ii.invoice_id=i.id),
                (SELECT COUNT(*) FROM invoice_vat_summaries iv WHERE iv.invoice_id=i.id),
                (SELECT COUNT(*) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='PAYMENT_RECEIVED' AND oe.created_by_user_id=$3),
                (SELECT COUNT(*) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='PAYMENT_RECEIVED'
                   AND (oe.order_item_id IS NOT NULL OR oe.product_id IS NOT NULL OR oe.product_reference IS NOT NULL OR oe.product_name IS NOT NULL OR oe.quantity_before IS NOT NULL OR oe.quantity_after IS NOT NULL))
              FROM orders o JOIN invoices i ON i.order_id=o.id JOIN stocks s ON s.product_id=$2 WHERE o.id=$1`, order.ID, fixture.productIDs[0], fixture.otherOwnerID).Scan(&status, &paymentStatus, &modeAfter, &updatedAt, &orderTotal, &invoiceTotal, &pdfPath, &hash, &pdfVersion, &stock, &movements, &items, &vat, &events, &itemColumnsNonNull); err != nil {
				t.Fatal(err)
			}
			if status != beforeStatus || paymentStatus != "PAID" || modeAfter != beforeMode || !updatedAt.After(order.UpdatedAt) || orderTotal != beforeOrderTotal || invoiceTotal != beforeInvoiceTotal || pdfPath != beforePDFPath || string(hash) != string(beforeHash) || pdfVersion != beforePDFVersion || stock != beforeStock || movements != beforeMovements || items != beforeItems || vat != beforeVAT || events != 1 || itemColumnsNonNull != 0 {
				t.Fatalf("mutation inattendue mode=%s status=%s/%s payment=%s event=%d", mode, beforeStatus, status, paymentStatus, events)
			}
			if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, order.ID, updatedAt); !errors.Is(err, ErrPaymentAlreadyRecorded) {
				t.Fatalf("second paiement=%v", err)
			}
		}
	})

	t.Run("missing invoice pending cancelled stale and overdue are refused", func(t *testing.T) {
		missing := create(t, "payment-no-invoice", 310, PaymentModeDelivery, false)
		_, _ = fixture.pool.Exec(ctx, `UPDATE orders SET status='VALIDATED' WHERE id=$1`, missing.ID)
		if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, missing.ID, missing.UpdatedAt); !errors.Is(err, ErrInvoiceRequired) {
			t.Fatalf("invoice absente=%v", err)
		}

		pending := create(t, "payment-pending", 311, PaymentModeDelivery, false)
		if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, pending.ID, pending.UpdatedAt); !errors.Is(err, ErrPaymentOrderState) {
			t.Fatalf("pending=%v", err)
		}

		cancelled := create(t, "payment-cancelled", 312, PaymentModeDelivery, false)
		_, _ = fixture.pool.Exec(ctx, `UPDATE orders SET status='CANCELLED' WHERE id=$1`, cancelled.ID)
		if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, cancelled.ID, cancelled.UpdatedAt); !errors.Is(err, ErrPaymentOrderState) {
			t.Fatalf("cancelled=%v", err)
		}

		stale := create(t, "payment-stale", 313, PaymentModeDelivery, true)
		if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, stale.ID, stale.UpdatedAt.Add(-time.Second)); !errors.Is(err, ErrStaleOrder) {
			t.Fatalf("stale=%v", err)
		}
		_, _ = fixture.pool.Exec(ctx, `UPDATE orders SET payment_status='OVERDUE' WHERE id=$1`, stale.ID)
		if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, stale.ID, stale.UpdatedAt); !errors.Is(err, ErrPaymentOrderState) {
			t.Fatalf("overdue=%v", err)
		}
	})

	t.Run("concurrent confirmations have one winner and one event", func(t *testing.T) {
		order := create(t, "payment-concurrent", 320, PaymentModeDelivery, true)
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wait sync.WaitGroup
		for range 2 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				<-start
				errs <- payment.MarkOrderPaid(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt)
			}()
		}
		close(start)
		wait.Wait()
		close(errs)
		success, conflict := 0, 0
		for err := range errs {
			if err == nil {
				success++
			} else if errors.Is(err, ErrPaymentAlreadyRecorded) {
				conflict++
			} else {
				t.Fatal(err)
			}
		}
		var events int
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='PAYMENT_RECEIVED'`, order.ID).Scan(&events)
		if success != 1 || conflict != 1 || events != 1 {
			t.Fatalf("success=%d conflict=%d events=%d", success, conflict, events)
		}
	})

	t.Run("official PDF bytes and hash remain identical", func(t *testing.T) {
		order := create(t, "payment-pdf", 330, PaymentModeDelivery, true)
		documents, err := storage.NewLocalDocumentStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		pdfs := invoices.NewPDFService(
			invoices.NewReader(fixture.pool),
			invoices.NewPDFRepository(fixture.pool),
			invoices.NewPDFRenderer(testInvoiceLogoStore(t)),
			documents,
		)
		generation, err := pdfs.Generate(ctx, order.ID)
		if err != nil || !generation.Created {
			t.Fatalf("génération PDF=%v created=%t", err, generation.Created)
		}
		_, beforeFile, err := pdfs.Open(ctx, order.ID)
		if err != nil {
			t.Fatal(err)
		}
		before, err := io.ReadAll(beforeFile.Content)
		_ = beforeFile.Content.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		afterInvoice, afterFile, err := pdfs.Open(ctx, order.ID)
		if err != nil {
			t.Fatal(err)
		}
		after, err := io.ReadAll(afterFile.Content)
		_ = afterFile.Content.Close()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) || afterInvoice.PDF == nil || afterInvoice.PDF.SHA256 != generation.Artifact.SHA256 {
			t.Fatal("le PDF officiel a changé après le paiement")
		}
	})
}
