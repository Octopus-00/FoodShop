package invoices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/storage"
)

type readerStub struct {
	invoice Invoice
	err     error
}

type pdfServiceStub struct {
	generation PDFGeneration
	invoice    Invoice
	data       []byte
	err        error
}

func (stub pdfServiceStub) Generate(context.Context, int64) (PDFGeneration, error) {
	return stub.generation, stub.err
}

func (stub pdfServiceStub) Open(context.Context, int64) (Invoice, storage.OpenedDocument, error) {
	if stub.err != nil {
		return Invoice{}, storage.OpenedDocument{}, stub.err
	}
	return stub.invoice, storage.OpenedDocument{Content: &rendererReadSeekCloser{Reader: bytes.NewReader(stub.data)}, Size: int64(len(stub.data))}, nil
}

func (reader readerStub) GetByOrderID(context.Context, int64) (Invoice, error) {
	return reader.invoice, reader.err
}

// Ces tests vérifient la frontière de confidentialité des artefacts : chemins et hashes privés
// restent internes tandis que ETag, statut PDF et snapshots autorisés sont exposés.
func TestHandlerReturnsStructuredInvoiceWithoutStoragePaths(t *testing.T) {
	logo := "seller/opaque.png"
	name := "Client"
	now := time.Date(2026, 9, 7, 22, 30, 0, 0, time.UTC)
	value := Invoice{ID: "9007199254740993", OrderID: "9007199254740995", InvoiceNumber: "INV-20260908-A1B2C3",
		OrderNumber: "FS-20260907-A1B2C3", InvoiceDate: time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC), CreatedAt: now,
		Seller: SellerSnapshot{LegalName: "FOODSHOP SARL", Address: "Rue 1", PostalCode: "1800", Locality: "Vevey",
			Country: "Suisse", Email: "info@example.invalid", Phone: "021", LogoPath: &logo}, CustomerName: &name,
		BillingAddress: "Rue 2", BillingPostalCode: "1000", BillingLocality: "Lausanne", BillingCountry: "CH",
		PaymentMode: "DELIVERY", PaymentStatus: "PENDING", TotalHTCents: "100", TotalVATCents: "8", CashRoundingCents: "0", TotalTTCCents: "108", CreditAppliedCents: "3", AmountDueCents: "105", TTCRoundingPolicy: "CENT",
		OrderStatus: "VALIDATED", DocumentPolicy: DocumentPolicyStandardV1, Locked: true, Items: []Item{}, VAT: []VATSummary{}}
	handler := NewHandler(readerStub{invoice: value}, nil)
	request := httptest.NewRequest(http.MethodGet, "/admin/orders/9007199254740995/invoice", nil)
	request.SetPathValue("id", "9007199254740995")
	response := httptest.NewRecorder()
	handler.Get(response, request)
	body := response.Body.String()
	if response.Code != 200 || !strings.Contains(body, `"id":"9007199254740993"`) ||
		!strings.Contains(body, `"logo_url":"/admin/orders/9007199254740995/invoice/logo"`) ||
		!strings.Contains(body, `"cash_rounding_cents":"0"`) || !strings.Contains(body, `"total_ttc_rounding_policy":"CENT"`) ||
		!strings.Contains(body, `"credit_applied_cents":"3"`) || !strings.Contains(body, `"amount_due_cents":"105"`) ||
		!strings.Contains(body, `"has_pdf":false`) || !strings.Contains(body, `"pdf_status":"READY_TO_GENERATE"`) ||
		strings.Contains(body, "seller/opaque.png") || strings.Contains(body, "pdf_path") || strings.Contains(body, "credit_note_usages") ||
		strings.Contains(body, "credit_note_ids") || strings.Contains(body, `"status"`) {
		t.Fatalf("code=%d body=%s", response.Code, body)
	}
}

func TestInvoiceDTOExposesExactAggregateCreditSettlement(t *testing.T) {
	for _, test := range []struct {
		name, total, credit, due string
	}{
		{name: "without Credit Note", total: "1000", credit: "0", due: "1000"},
		{name: "partial", total: "1000", credit: "103", due: "897"},
		{name: "total", total: "1000", credit: "1000", due: "0"},
		{name: "NUMERIC 21 digits", total: "999999999999999999999", credit: "123456789012345678901", due: "876543210987654321098"},
	} {
		t.Run(test.name, func(t *testing.T) {
			totals := invoiceDTO(Invoice{TotalHTCents: "900", TotalVATCents: "100", CashRoundingCents: "0",
				TotalTTCCents: test.total, CreditAppliedCents: test.credit, AmountDueCents: test.due,
				TTCRoundingPolicy: "CENT"})["totals"].(map[string]string)
			if totals["total_ht_cents"] != "900" || totals["total_vat_cents"] != "100" ||
				totals["cash_rounding_cents"] != "0" || totals["total_ttc_cents"] != test.total ||
				totals["credit_applied_cents"] != test.credit || totals["amount_due_cents"] != test.due ||
				totals["total_ttc_rounding_policy"] != "CENT" {
				t.Fatalf("totals=%#v", totals)
			}
		})
	}
}

func TestHandlerExposesInvoiceItemPricingModels(t *testing.T) {
	value := Invoice{Items: []Item{
		{ID: "1", ProductReference: "PACKAGE", ProductName: "Conditionnement", PricingModel: "PACKAGE_V2"},
		{ID: "2", ProductReference: "LEGACY", ProductName: "Historique", PricingModel: "LEGACY"},
	}}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/admin/orders/7/invoice", nil)
	request.SetPathValue("id", "7")
	NewHandler(readerStub{invoice: value}, nil).Get(response, request)
	var body struct {
		Items []struct {
			ProductReference string `json:"product_reference"`
			PricingModel     string `json:"pricing_model"`
		} `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK || len(body.Items) != 2 ||
		body.Items[0].ProductReference != "PACKAGE" || body.Items[0].PricingModel != "PACKAGE_V2" ||
		body.Items[1].ProductReference != "LEGACY" || body.Items[1].PricingModel != "LEGACY" {
		t.Fatalf("code=%d items=%+v err=%v", response.Code, body.Items, err)
	}
}

func TestHandlerCompanyPackagingPDFStatus(t *testing.T) {
	for _, test := range []struct {
		status   string
		artifact bool
		expected string
	}{
		{status: "VALIDATED", expected: PDFStatusNotReady},
		{status: "PREPARATION", expected: PDFStatusNotReady},
		{status: "DELIVERY", expected: PDFStatusNotReady},
		{status: "DELIVERED", expected: PDFStatusReadyToGenerate},
		{status: "VALIDATED", artifact: true, expected: PDFStatusAvailable},
	} {
		invoice := companyPackagingInvoice(test.status)
		if test.artifact {
			invoice.PDF = &PDFArtifact{Path: "invoices/existing.pdf", TemplateVersion: PDFTemplateVersionV2}
		}
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/admin/orders/7/invoice", nil)
		request.SetPathValue("id", "7")
		NewHandler(readerStub{invoice: invoice}, nil).Get(response, request)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"pdf_status":"`+test.expected+`"`) {
			t.Fatalf("status=%s artifact=%v code=%d body=%s", test.status, test.artifact, response.Code, response.Body.String())
		}
	}
}

func TestHandlerPendingOrderHasNoInvoice(t *testing.T) {
	handler := NewHandler(readerStub{err: ErrNotFound}, nil)
	request := httptest.NewRequest(http.MethodGet, "/admin/orders/7/invoice", nil)
	request.SetPathValue("id", "7")
	response := httptest.NewRecorder()
	handler.Get(response, request)
	if response.Code != 404 || !strings.Contains(response.Body.String(), "not_found") {
		t.Fatalf("code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHandlerHasPDFUsesArtifactWithoutExposingPrivateMetadata(t *testing.T) {
	name := "Client"
	value := Invoice{ID: "1", OrderID: "2", InvoiceNumber: "INV-20260908-A1B2C3", OrderNumber: "FS-1",
		InvoiceDate: time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC), CreatedAt: time.Now(),
		Seller: SellerSnapshot{LegalName: "FOODSHOP SARL", Address: "Rue 1", PostalCode: "1800", Locality: "Vevey",
			Country: "Suisse", Email: "info@example.invalid", Phone: "021"}, CustomerName: &name,
		BillingAddress: "Rue 2", BillingPostalCode: "1000", BillingLocality: "Lausanne", BillingCountry: "CH",
		PaymentMode: "DELIVERY", PaymentStatus: "PENDING", TotalHTCents: "100", TotalVATCents: "8",
		TotalTTCCents: "108", Locked: true, PDF: &PDFArtifact{Path: "invoices/private.pdf", TemplateVersion: "invoice-v1"}}
	handler := NewHandler(readerStub{invoice: value}, nil)
	request := httptest.NewRequest(http.MethodGet, "/admin/orders/2/invoice", nil)
	request.SetPathValue("id", "2")
	response := httptest.NewRecorder()
	handler.Get(response, request)
	body := response.Body.String()
	if response.Code != 200 || !strings.Contains(body, `"has_pdf":true`) || strings.Contains(body, "private.pdf") ||
		strings.Contains(body, "pdf_sha256") || strings.Contains(body, "pdf_template_version") {
		t.Fatalf("code=%d body=%s", response.Code, body)
	}
}

func TestHandlerGeneratePDFReturnsCreatedThenExisting(t *testing.T) {
	for _, test := range []struct {
		created bool
		status  int
	}{{true, http.StatusCreated}, {false, http.StatusOK}} {
		handler := NewHandler(readerStub{}, nil).WithPDFService(pdfServiceStub{generation: PDFGeneration{Created: test.created}})
		request := httptest.NewRequest(http.MethodPost, "/admin/orders/7/invoice/pdf", nil)
		request.SetPathValue("id", "7")
		response := httptest.NewRecorder()
		handler.GeneratePDF(response, request)
		if response.Code != test.status || response.Body.String() != "{\"has_pdf\":true}\n" {
			t.Fatalf("created=%v code=%d body=%s", test.created, response.Code, response.Body.String())
		}
	}
}

func TestHandlerGeneratePDFReturnsControlledNotReadyConflict(t *testing.T) {
	handler := NewHandler(readerStub{}, nil).WithPDFService(pdfServiceStub{err: ErrPDFNotReady})
	request := httptest.NewRequest(http.MethodPost, "/admin/orders/7/invoice/pdf", nil)
	request.SetPathValue("id", "7")
	response := httptest.NewRecorder()
	handler.GeneratePDF(response, request)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"invoice_not_ready"`) ||
		strings.Contains(response.Body.String(), "DELIVERED") || strings.Contains(response.Body.String(), "invoice_packaging_lines") {
		t.Fatalf("code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHandlerPDFRejectsNonCanonicalOrderIDs(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "+7", "07", "9223372036854775808"} {
		handler := NewHandler(readerStub{}, nil).WithPDFService(pdfServiceStub{})
		request := httptest.NewRequest(http.MethodPost, "/admin/orders/"+value+"/invoice/pdf", nil)
		request.SetPathValue("id", value)
		response := httptest.NewRecorder()
		handler.GeneratePDF(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("id=%q code=%d", value, response.Code)
		}
	}
}

func TestHandlerDownloadPDFHeadersAndNotModified(t *testing.T) {
	data := []byte("%PDF official")
	hash := sha256.Sum256(data)
	artifact := PDFArtifact{Path: "invoices/private.pdf", SHA256: hash, TemplateVersion: PDFTemplateVersion}
	invoice := Invoice{InvoiceNumber: "INV-20260908-A1B2C3", PDF: &artifact}
	handler := NewHandler(readerStub{}, nil).WithPDFService(pdfServiceStub{invoice: invoice, data: data})
	request := httptest.NewRequest(http.MethodGet, "/admin/orders/7/invoice/pdf", nil)
	request.SetPathValue("id", "7")
	response := httptest.NewRecorder()
	handler.DownloadPDF(response, request)
	etag := response.Header().Get("ETag")
	if response.Code != 200 || response.Body.String() != string(data) || response.Header().Get("Content-Type") != "application/pdf" ||
		!strings.Contains(response.Header().Get("Content-Disposition"), "Facture-INV-20260908-A1B2C3.pdf") ||
		response.Header().Get("Cache-Control") != "private, no-cache" || etag == "" || strings.Contains(response.Header().Get("Content-Disposition"), "private.pdf") {
		t.Fatalf("code=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/admin/orders/7/invoice/pdf", nil)
	request.SetPathValue("id", "7")
	request.Header.Set("If-None-Match", etag)
	response = httptest.NewRecorder()
	handler.DownloadPDF(response, request)
	if response.Code != http.StatusNotModified || response.Body.Len() != 0 {
		t.Fatalf("304 attendu: code=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHandlerPDFErrorsAreControlled(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		status int
	}{
		{"missing invoice", ErrNotFound, 404},
		{"missing PDF", ErrPDFNotGenerated, 404},
		{"integrity", ErrPDFIntegrity, 500},
		{"internal", errors.New("storage /private/path"), 500},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := NewHandler(readerStub{}, nil).WithPDFService(pdfServiceStub{err: test.err})
			request := httptest.NewRequest(http.MethodGet, "/admin/orders/7/invoice/pdf", nil)
			request.SetPathValue("id", "7")
			response := httptest.NewRecorder()
			handler.DownloadPDF(response, request)
			if response.Code != test.status || strings.Contains(response.Body.String(), "/private/path") {
				t.Fatalf("code=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}
