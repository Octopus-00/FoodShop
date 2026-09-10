package orders

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"foodshop/api/internal/invoices"
	"foodshop/api/internal/storage"
)

func TestValidationIssuesAuthoritativeInvoicePostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	var originalLegal string
	var originalPath *string
	var originalHash []byte
	var invoiceTimezone string
	if err := fixture.pool.QueryRow(ctx, `SELECT legal_name,logo_path,logo_sha256 FROM seller_settings WHERE id=1`).Scan(&originalLegal, &originalPath, &originalHash); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `SELECT timezone FROM store_settings`).Scan(&invoiceTimezone); err != nil {
		t.Fatal(err)
	}
	invoiceLocation, err := time.LoadLocation(invoiceTimezone)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = fixture.pool.Exec(context.Background(), `UPDATE seller_settings SET legal_name=$1,logo_path=$2,logo_sha256=$3 WHERE id=1`, originalLegal, originalPath, originalHash)
	})

	imageStore, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	logo := invoicePNG(t)
	logoKey, err := imageStore.SaveAsset(ctx, "seller", ".png", bytes.NewReader(logo))
	if err != nil {
		t.Fatal(err)
	}
	logoHash := sha256.Sum256(logo)
	if _, err = fixture.pool.Exec(ctx, `UPDATE seller_settings SET legal_name='Seller A',logo_path=$1,logo_sha256=$2 WHERE id=1`, logoKey, logoHash[:]); err != nil {
		t.Fatal(err)
	}
	_, _ = fixture.pool.Exec(ctx, `UPDATE products SET price_cents=4000,active=TRUE WHERE id=$1`, fixture.productIDs[0])
	_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=10 WHERE product_id=$1`, fixture.productIDs[0])

	var order Order
	err = NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		var insertErr error
		order, insertErr = store.InsertOrder(ctx, fixture.orderRecord(t, "invoice-authority", fixture.ownerID, 9901))
		if insertErr != nil {
			return insertErr
		}
		if _, insertErr = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)[:1]); insertErr != nil {
			return insertErr
		}
		_, insertErr = store.InsertCreatedEvent(ctx, order.ID, fixture.ownerID)
		return insertErr
	})
	if err != nil {
		t.Fatal(err)
	}
	issuer := invoices.NewIssuer(invoices.NewNumberGenerator(), imageStore)
	service := NewAdminOrderValidationService(NewTransactor(fixture.pool), issuer)
	fakeNow := time.Date(2026, 9, 7, 22, 30, 0, 0, time.UTC)
	service.now = func() time.Time { return fakeNow }
	if err = service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); err != nil {
		t.Fatal(err)
	}

	reader := invoices.NewReader(fixture.pool)
	issued, err := reader.GetByOrderID(ctx, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	expectedDate := issued.CreatedAt.In(invoiceLocation)
	if issued.CreatedAt.Before(fakeNow) || !issued.CreatedAt.After(order.UpdatedAt) {
		t.Fatalf("instant facture non monotone: fake=%s order=%s invoice=%s", fakeNow, order.UpdatedAt, issued.CreatedAt)
	}
	if !regexp.MustCompile(`^INV-`+expectedDate.Format("20060102")+`-[A-Z0-9]{6}$`).MatchString(issued.InvoiceNumber) ||
		issued.InvoiceDate.Format(time.DateOnly) != expectedDate.Format(time.DateOnly) || issued.Seller.LegalName != "Seller A" ||
		issued.Seller.LogoPath == nil || *issued.Seller.LogoPath != logoKey || issued.Seller.LogoSHA256 == nil ||
		*issued.Seller.LogoSHA256 != logoHash || issued.TotalHTCents != "5000" || issued.TotalVATCents != "405" ||
		issued.TotalTTCCents != "5405" || issued.PaymentMode != "DELIVERY" || issued.PaymentStatus != "PENDING" ||
		issued.DocumentPolicy != invoices.DocumentPolicyStandardV1 || issued.PDFStatus() != invoices.PDFStatusReadyToGenerate ||
		len(issued.Items) != 1 || issued.Items[0].TotalHTCents != "5000" || issued.Items[0].TotalVATCents != "405" ||
		len(issued.VAT) != 1 || issued.VAT[0].VATCents != "405" || issued.PDF != nil || !issued.Locked {
		t.Fatalf("invoice=%+v", issued)
	}
	if _, err = fixture.pool.Exec(ctx, `UPDATE seller_settings SET legal_name='Seller B',logo_path=NULL,logo_sha256=NULL WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err = fixture.pool.Exec(ctx, `UPDATE users SET first_name='Changed' WHERE id=$1`, fixture.ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err = fixture.pool.Exec(ctx, `UPDATE products SET name='Changed' WHERE id=$1`, fixture.productIDs[0]); err != nil {
		t.Fatal(err)
	}
	after, err := reader.GetByOrderID(ctx, order.ID)
	if err != nil || after.Seller.LegalName != "Seller A" || after.CustomerName == nil || *after.CustomerName != "Client snapshot" || after.Items[0].ProductName != "Produit fixture 1" || *after.Seller.LogoPath != logoKey {
		t.Fatalf("snapshot mutable: %+v err=%v", after, err)
	}
	if err = service.ValidateOrder(ctx, fixture.otherOwnerID, order.ID); err != ErrInvalidOrderTransition {
		t.Fatalf("seconde validation=%v", err)
	}
	beforePDF := invoicePDFSideEffects(t, fixture, order.ID)
	documentRoot := t.TempDir()
	documents, err := storage.NewLocalDocumentStore(documentRoot)
	if err != nil {
		t.Fatal(err)
	}
	pdfService := invoices.NewPDFService(reader, invoices.NewPDFRepository(fixture.pool), invoices.NewPDFRenderer(imageStore), documents)
	pdfHandler := invoices.NewHandler(reader, imageStore).WithPDFService(pdfService)
	results := make(chan int, 2)
	for range 2 {
		go func() {
			request := httptest.NewRequest(http.MethodPost, "/admin/orders/7/invoice/pdf", nil)
			request.SetPathValue("id", fmt.Sprint(order.ID))
			response := httptest.NewRecorder()
			pdfHandler.GeneratePDF(response, request)
			results <- response.Code
		}()
	}
	created := 0
	for range 2 {
		status := <-results
		if status == http.StatusCreated {
			created++
		} else if status != http.StatusOK {
			t.Fatalf("statut génération concurrente=%d", status)
		}
	}
	files, err := filepath.Glob(filepath.Join(documentRoot, "invoices", "*.pdf"))
	if err != nil || created != 1 || len(files) != 1 {
		t.Fatalf("génération concurrente: created=%d files=%d err=%v", created, len(files), err)
	}
	withPDF, err := reader.GetByOrderID(ctx, order.ID)
	if err != nil || withPDF.PDF == nil || withPDF.PDF.TemplateVersion != invoices.PDFTemplateVersion {
		t.Fatalf("artefact PostgreSQL absent: pdf=%+v err=%v", withPDF.PDF, err)
	}
	_, openedPDF, err := pdfService.Open(ctx, order.ID)
	if err != nil {
		t.Fatalf("relecture intègre de l'artefact: %v", err)
	}
	_ = openedPDF.Content.Close()
	afterPDF := invoicePDFSideEffects(t, fixture, order.ID)
	if beforePDF != afterPDF {
		t.Fatalf("effet de bord génération PDF: avant=%+v après=%+v", beforePDF, afterPDF)
	}
	missingHash := sha256.Sum256([]byte("missing"))
	if _, err = fixture.pool.Exec(ctx, `UPDATE seller_settings SET logo_path='seller/missing.png',logo_sha256=$1 WHERE id=1`, missingHash[:]); err != nil {
		t.Fatal(err)
	}
	_, _ = fixture.pool.Exec(ctx, `UPDATE stocks SET quantity=10 WHERE product_id=$1`, fixture.productIDs[0])
	var missingLogoOrder Order
	err = NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		var insertErr error
		missingLogoOrder, insertErr = store.InsertOrder(ctx, fixture.orderRecord(t, "invoice-missing-logo", fixture.ownerID, 9902))
		if insertErr != nil {
			return insertErr
		}
		if _, insertErr = store.InsertOrderItems(ctx, missingLogoOrder.ID, fixture.itemRecords(t)[:1]); insertErr != nil {
			return insertErr
		}
		_, insertErr = store.InsertCreatedEvent(ctx, missingLogoOrder.ID, fixture.ownerID)
		return insertErr
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = service.ValidateOrder(ctx, fixture.otherOwnerID, missingLogoOrder.ID); !errors.Is(err, invoices.ErrSellerLogoMissing) {
		t.Fatalf("logo manquant=%v", err)
	}
	var missingStatus, missingStock string
	var missingInvoices, missingSales int
	_ = fixture.pool.QueryRow(ctx, `SELECT status::text FROM orders WHERE id=$1`, missingLogoOrder.ID).Scan(&missingStatus)
	_ = fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&missingStock)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE order_id=$1`, missingLogoOrder.ID).Scan(&missingInvoices)
	_ = fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)`, missingLogoOrder.ID).Scan(&missingSales)
	if missingStatus != "PENDING" || missingStock != "10.000" || missingInvoices != 0 || missingSales != 0 {
		t.Fatalf("rollback logo status=%s stock=%s invoice=%d sale=%d", missingStatus, missingStock, missingInvoices, missingSales)
	}
}

type invoicePDFSideEffectSnapshot struct {
	status, payment, ht, vat, ttc, stock string
	items, vats, movements               int
}

func invoicePDFSideEffects(t *testing.T, fixture orderIntegrationFixture, orderID int64) invoicePDFSideEffectSnapshot {
	t.Helper()
	var value invoicePDFSideEffectSnapshot
	err := fixture.pool.QueryRow(context.Background(), `SELECT o.status::text,o.payment_status::text,
o.total_ht_cents::text,o.total_vat_cents::text,o.total_ttc_cents::text,s.quantity::text,
(SELECT COUNT(*) FROM invoice_items ii JOIN invoices i ON i.id=ii.invoice_id WHERE i.order_id=o.id),
(SELECT COUNT(*) FROM invoice_vat_summaries iv JOIN invoices i ON i.id=iv.invoice_id WHERE i.order_id=o.id),
(SELECT COUNT(*) FROM stock_movements sm JOIN order_items oi ON oi.id=sm.order_item_id WHERE oi.order_id=o.id)
FROM orders o JOIN order_items oi ON oi.order_id=o.id JOIN stocks s ON s.product_id=oi.product_id
WHERE o.id=$1 ORDER BY oi.id LIMIT 1`, orderID).Scan(&value.status, &value.payment, &value.ht, &value.vat,
		&value.ttc, &value.stock, &value.items, &value.vats, &value.movements)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func invoicePNG(t *testing.T) []byte {
	t.Helper()
	var output bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	picture.Set(0, 0, color.White)
	if err := png.Encode(&output, picture); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}
