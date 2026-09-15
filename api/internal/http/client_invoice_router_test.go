package http

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/invoices"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/storage"
	"foodshop/api/internal/subcategories"
)

type clientInvoiceReaderDouble struct {
	invoice  invoices.Invoice
	err      error
	identity invoices.ClientIdentity
	orderID  int64
	calls    int
}

func (reader *clientInvoiceReaderDouble) GetByOrderID(_ context.Context, identity invoices.ClientIdentity, orderID int64) (invoices.Invoice, error) {
	reader.identity, reader.orderID, reader.calls = identity, orderID, reader.calls+1
	return reader.invoice, reader.err
}

type clientInvoiceStoreDouble struct{ data []byte }

func (store clientInvoiceStoreDouble) Open(context.Context, string) (storage.OpenedImage, error) {
	return storage.OpenedImage{Content: &clientInvoiceReadSeekCloser{Reader: bytes.NewReader(store.data)}, Size: int64(len(store.data))}, nil
}

type clientInvoicePDFDouble struct {
	data    []byte
	invoice invoices.Invoice
	err     error
}

func (service clientInvoicePDFDouble) OpenInvoice(_ context.Context, invoice invoices.Invoice) (invoices.Invoice, storage.OpenedDocument, error) {
	if service.err != nil {
		return invoices.Invoice{}, storage.OpenedDocument{}, service.err
	}
	return invoice, storage.OpenedDocument{Content: &clientInvoiceReadSeekCloser{Reader: bytes.NewReader(service.data)}, Size: int64(len(service.data))}, nil
}

type clientInvoiceReadSeekCloser struct{ *bytes.Reader }

func (*clientInvoiceReadSeekCloser) Close() error { return nil }

func TestClientInvoiceRoutesAuthenticateValidateCanonicalIDAndHideOwnership(t *testing.T) {
	reader := &clientInvoiceReaderDouble{err: invoices.ErrNotFound}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 9007199254740993, Role: "USER", CustomerType: "INDIVIDUAL"}}
	router := clientInvoiceRouter(reader, validator, nil, nil)

	for _, identifier := range []string{"01", "0", "-1", "abc", "9223372036854775808"} {
		for _, suffix := range []string{"invoice", "invoice/logo", "invoice/pdf"} {
			target := "/orders/" + identifier + "/" + suffix
			response := httptest.NewRecorder()
			router.ServeHTTP(response, clientInvoiceRequest(target, true))
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"invalid_request"`) {
				t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
			}
		}
	}

	for _, target := range []string{"/orders/42/invoice", "/orders/42/invoice/logo", "/orders/42/invoice/pdf"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, clientInvoiceRequest(target, true))
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"not_found"`) || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}
	if reader.identity.UserID != 9007199254740993 || reader.orderID != 42 {
		t.Fatalf("identity=%+v orderID=%d", reader.identity, reader.orderID)
	}

	anonymous := httptest.NewRecorder()
	router.ServeHTTP(anonymous, clientInvoiceRequest("/orders/42/invoice", false))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous=%d", anonymous.Code)
	}

	post := httptest.NewRecorder()
	request := clientInvoiceRequest("/orders/42/invoice/pdf", true)
	request.Method = http.MethodPost
	router.ServeHTTP(post, request)
	if post.Code != http.StatusMethodNotAllowed || reader.calls != 3 {
		t.Fatalf("post=%d reader calls=%d", post.Code, reader.calls)
	}
}

func TestClientInvoiceRoutesHideEveryInvoiceSurfaceFromEmployees(t *testing.T) {
	reader := &clientInvoiceReaderDouble{invoice: clientInvoiceFixture(nil, nil)}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 9007199254740993, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}}
	router := clientInvoiceRouter(reader, validator, nil, nil)

	for _, target := range []string{"/orders/42/invoice", "/orders/42/invoice/logo", "/orders/42/invoice/pdf"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, clientInvoiceRequest(target, true))
		if response.Code != http.StatusNotFound ||
			!strings.Contains(response.Body.String(), `"code":"not_found"`) ||
			!strings.Contains(response.Body.String(), `"message":"Facture introuvable."`) ||
			response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("target=%s status=%d headers=%v body=%s", target, response.Code, response.Header(), response.Body.String())
		}
	}
	if reader.calls != 0 {
		t.Fatalf("employee reached invoice reader %d times", reader.calls)
	}
}

func TestClientInvoiceRoutesReturnSnapshotsAndVerifiedFiles(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nfixture")
	pdf := []byte("%PDF-1.7 fixture")
	invoice := clientInvoiceFixture(png, pdf)
	reader := &clientInvoiceReaderDouble{invoice: invoice}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: "USER", CustomerType: "COMPANY"}}
	router := clientInvoiceRouter(reader, validator, clientInvoiceStoreDouble{data: png}, clientInvoicePDFDouble{data: pdf})

	structured := httptest.NewRecorder()
	router.ServeHTTP(structured, clientInvoiceRequest("/orders/9223372036854775807/invoice", true))
	if structured.Code != http.StatusOK || structured.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("structured=%d headers=%v", structured.Code, structured.Header())
	}
	for _, expected := range []string{`"id":"9007199254740993"`, `"invoice_number":"INV-20260908-A1B2C3"`, `"has_logo":true`, `"has_pdf":true`, `"quantity":"0.125"`, `"cash_rounding_cents":"0"`, `"total_ttc_cents":"6551"`, `"credit_applied_cents":"103"`, `"amount_due_cents":"6448"`, `"total_ttc_rounding_policy":"CENT"`} {
		if !strings.Contains(structured.Body.String(), expected) {
			t.Fatalf("missing %s in %s", expected, structured.Body.String())
		}
	}
	for _, forbidden := range []string{"pdf_path", "pdf_sha256", "pdf_template_version", "seller_logo_path", "seller_logo_sha256", "credit_note_usages", "credit_note_ids"} {
		if strings.Contains(structured.Body.String(), forbidden) {
			t.Fatalf("internal field exposed: %s", forbidden)
		}
	}

	individual := httptest.NewRecorder()
	individualValidator := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: "USER", CustomerType: "INDIVIDUAL"}}
	clientInvoiceRouter(reader, individualValidator, clientInvoiceStoreDouble{data: png}, clientInvoicePDFDouble{data: pdf}).
		ServeHTTP(individual, clientInvoiceRequest("/orders/9223372036854775807/invoice", true))
	if individual.Code != http.StatusOK || !strings.Contains(individual.Body.String(), `"credit_applied_cents":"103"`) ||
		!strings.Contains(individual.Body.String(), `"amount_due_cents":"6448"`) {
		t.Fatalf("individual=%d body=%s", individual.Code, individual.Body.String())
	}

	logo := httptest.NewRecorder()
	router.ServeHTTP(logo, clientInvoiceRequest("/orders/9223372036854775807/invoice/logo", true))
	if logo.Code != http.StatusOK || logo.Header().Get("Content-Type") != "image/png" || !bytes.Equal(logo.Body.Bytes(), png) {
		t.Fatalf("logo=%d headers=%v", logo.Code, logo.Header())
	}

	download := httptest.NewRecorder()
	router.ServeHTTP(download, clientInvoiceRequest("/orders/9223372036854775807/invoice/pdf", true))
	if download.Code != http.StatusOK || download.Header().Get("Content-Type") != "application/pdf" || !bytes.Equal(download.Body.Bytes(), pdf) ||
		download.Header().Get("Cache-Control") != "private, no-cache" || !strings.Contains(download.Header().Get("Content-Disposition"), "Facture-INV-20260908-A1B2C3.pdf") {
		t.Fatalf("pdf=%d headers=%v", download.Code, download.Header())
	}

	conditional := httptest.NewRecorder()
	request := clientInvoiceRequest("/orders/9223372036854775807/invoice/pdf", true)
	request.Header.Set("If-None-Match", download.Header().Get("ETag"))
	router.ServeHTTP(conditional, request)
	if conditional.Code != http.StatusNotModified {
		t.Fatalf("conditional=%d", conditional.Code)
	}
}

func TestClientInvoiceAdminAndInternalFailuresAreControlled(t *testing.T) {
	reader := &clientInvoiceReaderDouble{invoice: clientInvoiceFixture(nil, nil)}
	admin := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: "ADMIN", CustomerType: "INDIVIDUAL"}}
	response := httptest.NewRecorder()
	clientInvoiceRouter(reader, admin, nil, nil).ServeHTTP(response, clientInvoiceRequest("/orders/42/invoice", true))
	if response.Code != http.StatusNotFound || reader.calls != 0 {
		t.Fatalf("admin=%d calls=%d", response.Code, reader.calls)
	}

	reader.err = errors.New("database details")
	user := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: "USER", CustomerType: "INDIVIDUAL"}}
	response = httptest.NewRecorder()
	clientInvoiceRouter(reader, user, nil, nil).ServeHTTP(response, clientInvoiceRequest("/orders/42/invoice", true))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database") {
		t.Fatalf("internal=%d body=%s", response.Code, response.Body.String())
	}
}

func TestClientInvoiceMissingAndAlteredArtifactsAreNeverServed(t *testing.T) {
	user := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: "USER", CustomerType: "INDIVIDUAL"}}
	reader := &clientInvoiceReaderDouble{invoice: clientInvoiceFixture(nil, nil)}
	for _, suffix := range []string{"logo", "pdf"} {
		response := httptest.NewRecorder()
		clientInvoiceRouter(reader, user, nil, nil).ServeHTTP(response, clientInvoiceRequest("/orders/42/invoice/"+suffix, true))
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"not_found"`) {
			t.Fatalf("missing %s=%d %s", suffix, response.Code, response.Body.String())
		}
	}

	original := []byte("\x89PNG\r\n\x1a\noriginal")
	reader.invoice = clientInvoiceFixture(original, []byte("%PDF original"))
	altered := httptest.NewRecorder()
	clientInvoiceRouter(reader, user, clientInvoiceStoreDouble{data: []byte("\x89PNG\r\n\x1a\naltered")}, nil).
		ServeHTTP(altered, clientInvoiceRequest("/orders/42/invoice/logo", true))
	if altered.Code != http.StatusInternalServerError || strings.Contains(altered.Body.String(), "hash") {
		t.Fatalf("altered logo=%d %s", altered.Code, altered.Body.String())
	}

	brokenPDF := httptest.NewRecorder()
	clientInvoiceRouter(reader, user, nil, clientInvoicePDFDouble{err: invoices.ErrPDFIntegrity}).
		ServeHTTP(brokenPDF, clientInvoiceRequest("/orders/42/invoice/pdf", true))
	if brokenPDF.Code != http.StatusInternalServerError || strings.Contains(brokenPDF.Body.String(), "integrity") {
		t.Fatalf("altered PDF=%d %s", brokenPDF.Code, brokenPDF.Body.String())
	}
}

func clientInvoiceRouter(reader invoices.ClientInvoiceReader, validator *categorySessionDouble, logos invoices.LogoStore, pdfs invoices.ClientInvoicePDFService) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	handler := invoices.NewClientHandler(reader, logos).WithPDFService(pdfs)
	return NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, config),
		auth.RequireMutationAuthentication(validator, config), AdminHandlers{ClientInvoices: handler})
}

func clientInvoiceRequest(target string, cookie bool) *http.Request {
	request := httptest.NewRequest(http.MethodGet, target, nil)
	if cookie {
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	}
	return request
}

func clientInvoiceFixture(logo, pdf []byte) invoices.Invoice {
	invoice := invoices.Invoice{ID: "9007199254740993", OrderID: "9223372036854775807", InvoiceNumber: "INV-20260908-A1B2C3", OrderNumber: "FS-48C",
		InvoiceDate: time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC), CreatedAt: time.Date(2026, 9, 8, 10, 0, 0, 123, time.UTC),
		Seller:         invoices.SellerSnapshot{LegalName: "FoodShop", Address: "Rue 1", PostalCode: "1000", Locality: "Lausanne", Country: "CH", Email: "seller@example.invalid", Phone: "+41000"},
		BillingAddress: "Rue client 2", BillingPostalCode: "2000", BillingLocality: "Neuchâtel", BillingCountry: "CH",
		PaymentMode: "INVOICE", PaymentStatus: "PENDING", TotalHTCents: "6060", TotalVATCents: "491", CashRoundingCents: "0", TotalTTCCents: "6551", CreditAppliedCents: "103", AmountDueCents: "6448", TTCRoundingPolicy: "CENT", Locked: true,
		Items: []invoices.Item{{ID: "9007199254740994", ProductReference: "REF", ProductName: "Produit", ProductUnit: "KG", Quantity: "0.125", UnitPriceCents: "450", VATRate: "8.10", LineHTExactCents: "6060.000", TotalHTCents: "6060", TotalVATCents: "491", TotalTTCCents: "6551"}},
		VAT:   []invoices.VATSummary{{Rate: "8.10", TaxableBaseExactCents: "6060.000", TaxableBaseCents: "6060", VATCents: "491"}}}
	if logo != nil {
		path, hash := "seller/snapshot.png", sha256.Sum256(logo)
		invoice.Seller.LogoPath, invoice.Seller.LogoSHA256 = &path, &hash
	}
	if pdf != nil {
		invoice.PDF = &invoices.PDFArtifact{Path: "invoices/snapshot.pdf", SHA256: sha256.Sum256(pdf), TemplateVersion: "invoice-v1"}
	}
	return invoice
}
