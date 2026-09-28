package orders

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/invoices"
	"foodshop/api/internal/storage"
)

// Le scénario PostgreSQL vérifie la transition terminale complète : événement, état de paiement et
// effets Packaging doivent partager la même transaction sans nouveau débit Stock.
func TestAdminOrderDeliveredPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=4000 WHERE id=ANY($1)`, fixture.productIDs)
	validation := NewAdminOrderValidationService(NewTransactor(fixture.pool), testInvoiceIssuer(t))
	preparation := NewAdminOrderPreparationService(NewTransactor(fixture.pool))
	delivery := NewAdminOrderDeliveryService(NewTransactor(fixture.pool))
	delivered := NewAdminOrderDeliveredService(NewTransactor(fixture.pool))
	payment := NewAdminOrderPaymentService(NewTransactor(fixture.pool))
	variant := int64(8000)

	create := func(t *testing.T, key string, validate bool) Order {
		t.Helper()
		variant++
		var order Order
		err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, fixture.orderRecord(t, key, fixture.ownerID, variant))
			if err != nil {
				return err
			}
			if _, err = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)[:1]); err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, fixture.ownerID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if validate {
			if err := validation.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); err != nil {
				t.Fatal(err)
			}
			if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
				var err error
				order, err = store.GetOrder(ctx, order.ID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if err := preparation.StartOrderPreparation(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
				t.Fatal(err)
			}
			if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
				var err error
				order, err = store.GetOrder(ctx, order.ID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if err := delivery.StartOrderDelivery(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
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

	t.Run("pending and paid payment states preserve every commercial snapshot", func(t *testing.T) {
		for index, paid := range []bool{false, true} {
			order := create(t, "delivered-success-"+string(rune('a'+index)), true)
			if paid {
				if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
					t.Fatal(err)
				}
				_ = fixture.pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id=$1`, order.ID).Scan(&order.UpdatedAt)
			}
			var beforePayment, beforeMode, beforeStock, beforeTotals, beforeItems, beforeInvoice, beforeInvoiceItems, beforeVAT string
			var beforeMovements int
			if err := fixture.pool.QueryRow(ctx, `SELECT o.payment_status::text,o.payment_mode::text,s.quantity::text,
				row(o.total_ht_exact_cents,o.total_ht_cents,o.total_vat_cents,o.total_ttc_cents)::text,
				(SELECT COALESCE(string_agg(row(oi.*)::text,'|' ORDER BY oi.id),'') FROM order_items oi WHERE oi.order_id=o.id),
				row(i.*)::text,
				(SELECT COALESCE(string_agg(row(ii.*)::text,'|' ORDER BY ii.id),'') FROM invoice_items ii WHERE ii.invoice_id=i.id),
				(SELECT COALESCE(string_agg(row(iv.*)::text,'|' ORDER BY iv.vat_rate),'') FROM invoice_vat_summaries iv WHERE iv.invoice_id=i.id),
				(SELECT COUNT(*) FROM stock_movements sm JOIN order_items oi ON oi.id=sm.order_item_id WHERE oi.order_id=o.id)
			 FROM orders o JOIN invoices i ON i.order_id=o.id JOIN stocks s ON s.product_id=$2 WHERE o.id=$1`, order.ID, fixture.productIDs[0]).Scan(&beforePayment, &beforeMode, &beforeStock, &beforeTotals, &beforeItems, &beforeInvoice, &beforeInvoiceItems, &beforeVAT, &beforeMovements); err != nil {
				t.Fatal(err)
			}
			if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: order.UpdatedAt}); err != nil {
				t.Fatal(err)
			}
			var status, afterPayment, afterMode, afterStock, afterTotals, afterItems, afterInvoice, afterInvoiceItems, afterVAT string
			var updatedAt time.Time
			var afterMovements, events, itemData int
			if err := fixture.pool.QueryRow(ctx, `SELECT o.status::text,o.payment_status::text,o.payment_mode::text,o.updated_at,s.quantity::text,
				row(o.total_ht_exact_cents,o.total_ht_cents,o.total_vat_cents,o.total_ttc_cents)::text,
				(SELECT COALESCE(string_agg(row(oi.*)::text,'|' ORDER BY oi.id),'') FROM order_items oi WHERE oi.order_id=o.id),
				row(i.*)::text,
				(SELECT COALESCE(string_agg(row(ii.*)::text,'|' ORDER BY ii.id),'') FROM invoice_items ii WHERE ii.invoice_id=i.id),
				(SELECT COALESCE(string_agg(row(iv.*)::text,'|' ORDER BY iv.vat_rate),'') FROM invoice_vat_summaries iv WHERE iv.invoice_id=i.id),
				(SELECT COUNT(*) FROM stock_movements sm JOIN order_items oi ON oi.id=sm.order_item_id WHERE oi.order_id=o.id),
				(SELECT COUNT(*) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='DELIVERED' AND oe.created_by_user_id=$3),
				(SELECT COUNT(*) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='DELIVERED' AND
				 (oe.order_item_id IS NOT NULL OR oe.product_id IS NOT NULL OR oe.product_reference IS NOT NULL OR oe.product_name IS NOT NULL OR oe.quantity_before IS NOT NULL OR oe.quantity_after IS NOT NULL))
			 FROM orders o JOIN invoices i ON i.order_id=o.id JOIN stocks s ON s.product_id=$2 WHERE o.id=$1`, order.ID, fixture.productIDs[0], fixture.otherOwnerID).Scan(&status, &afterPayment, &afterMode, &updatedAt, &afterStock, &afterTotals, &afterItems, &afterInvoice, &afterInvoiceItems, &afterVAT, &afterMovements, &events, &itemData); err != nil {
				t.Fatal(err)
			}
			if status != "DELIVERED" || afterPayment != beforePayment || afterMode != beforeMode || !updatedAt.After(order.UpdatedAt) || afterStock != beforeStock || afterTotals != beforeTotals || afterItems != beforeItems || afterInvoice != beforeInvoice || afterInvoiceItems != beforeInvoiceItems || afterVAT != beforeVAT || afterMovements != beforeMovements || events != 1 || itemData != 0 {
				t.Fatalf("mutation inattendue status=%s payment=%s/%s events=%d itemData=%d", status, beforePayment, afterPayment, events, itemData)
			}
		}
	})

	t.Run("every other state stale version and repeated start are refused", func(t *testing.T) {
		for index, status := range []OrderStatus{OrderStatusPending, OrderStatusValidated, OrderStatusPreparation, OrderStatusDelivered, OrderStatusCancelled, "UNKNOWN"} {
			order := create(t, "delivered-refused-"+string(rune('a'+index)), false)
			if status != OrderStatusPending {
				_, err := fixture.pool.Exec(ctx, `UPDATE orders SET status=$2 WHERE id=$1`, order.ID, status)
				if status == "UNKNOWN" {
					if err == nil {
						t.Fatal("statut PostgreSQL inconnu accepté")
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: order.UpdatedAt}); !errors.Is(err, ErrInvalidOrderTransition) {
				t.Fatalf("status=%s err=%v", status, err)
			}
		}
		stale := create(t, "delivered-stale", true)
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, stale.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: stale.UpdatedAt.Add(-time.Second)}); !errors.Is(err, ErrStaleOrder) {
			t.Fatalf("stale=%v", err)
		}
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, stale.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: stale.UpdatedAt}); err != nil {
			t.Fatal(err)
		}
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, stale.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: stale.UpdatedAt}); !errors.Is(err, ErrInvalidOrderTransition) {
			t.Fatalf("répétition=%v", err)
		}
	})

	t.Run("concurrent starts have one winner and one event", func(t *testing.T) {
		order := create(t, "delivered-concurrent", true)
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wait sync.WaitGroup
		for range 2 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				<-start
				errs <- delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: order.UpdatedAt})
			}()
		}
		close(start)
		wait.Wait()
		close(errs)
		success, conflicts := 0, 0
		for err := range errs {
			if err == nil {
				success++
			} else if errors.Is(err, ErrInvalidOrderTransition) || errors.Is(err, ErrStaleOrder) {
				conflicts++
			} else {
				t.Fatal(err)
			}
		}
		var events int
		_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='DELIVERED'`, order.ID).Scan(&events)
		if success != 1 || conflicts != 1 || events != 1 {
			t.Fatalf("success=%d conflicts=%d events=%d", success, conflicts, events)
		}
	})

	t.Run("payment and delivered serialize without a lost update", func(t *testing.T) {
		order := create(t, "delivered-payment", true)
		start := make(chan struct{})
		paymentResult := make(chan error, 1)
		deliveredResult := make(chan error, 1)
		go func() {
			<-start
			paymentResult <- payment.MarkOrderPaid(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt)
		}()
		go func() {
			<-start
			deliveredResult <- delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: order.UpdatedAt})
		}()
		close(start)
		paymentErr, deliveredErr := <-paymentResult, <-deliveredResult
		if (paymentErr == nil) == (deliveredErr == nil) ||
			(paymentErr != nil && !errors.Is(paymentErr, ErrStaleOrder)) ||
			(deliveredErr != nil && !errors.Is(deliveredErr, ErrStaleOrder)) {
			t.Fatalf("résultats concurrence payment=%v delivery=%v", paymentErr, deliveredErr)
		}
		_ = fixture.pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id=$1`, order.ID).Scan(&order.UpdatedAt)
		if paymentErr != nil {
			if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
				t.Fatal(err)
			}
		} else if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: order.UpdatedAt}); err != nil {
			t.Fatal(err)
		}
		var status, paymentStatus string
		_ = fixture.pool.QueryRow(ctx, `SELECT status::text,payment_status::text FROM orders WHERE id=$1`, order.ID).Scan(&status, &paymentStatus)
		if status != "DELIVERED" || paymentStatus != "PAID" {
			t.Fatalf("final=%s/%s", status, paymentStatus)
		}
	})

	t.Run("payment remains possible after delivery", func(t *testing.T) {
		order := create(t, "delivered-payment-after", true)
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: order.UpdatedAt}); err != nil {
			t.Fatal(err)
		}
		if err := fixture.pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id=$1`, order.ID).Scan(&order.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		if err := payment.MarkOrderPaid(ctx, fixture.otherOwnerID, order.ID, order.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		var status, paymentStatus string
		if err := fixture.pool.QueryRow(ctx, `SELECT status::text,payment_status::text FROM orders WHERE id=$1`, order.ID).Scan(&status, &paymentStatus); err != nil {
			t.Fatal(err)
		}
		if status != "DELIVERED" || paymentStatus != "PAID" {
			t.Fatalf("paiement après livraison=%s/%s", status, paymentStatus)
		}
	})

	t.Run("official PDF bytes path hash and template remain identical", func(t *testing.T) {
		order := create(t, "delivered-pdf", true)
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
		var beforePath, beforeTemplate string
		var beforeHash []byte
		if err := fixture.pool.QueryRow(ctx, `SELECT pdf_path,pdf_sha256,pdf_template_version FROM invoices WHERE order_id=$1`, order.ID).Scan(&beforePath, &beforeHash, &beforeTemplate); err != nil {
			t.Fatal(err)
		}
		if err := delivered.MarkOrderDelivered(ctx, fixture.otherOwnerID, order.ID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: order.UpdatedAt}); err != nil {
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
		if !bytes.Equal(before, after) || afterInvoice.PDF == nil || afterInvoice.PDF.Path != beforePath || afterInvoice.PDF.SHA256 != generation.Artifact.SHA256 || !bytes.Equal(afterInvoice.PDF.SHA256[:], beforeHash) || afterInvoice.PDF.TemplateVersion != beforeTemplate {
			t.Fatal("l'artefact PDF officiel a changé après le marquage livré")
		}
	})
}
