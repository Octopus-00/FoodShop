package http

import (
	"bytes"
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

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

type invoiceReaderStub struct{ calls int }

func (reader *invoiceReaderStub) GetByOrderID(context.Context, int64) (invoices.Invoice, error) {
	reader.calls++
	return invoices.Invoice{}, invoices.ErrNotFound
}

type invoicePDFServiceStub struct {
	generateCalls int
	openCalls     int
}

func (service *invoicePDFServiceStub) Generate(context.Context, int64) (invoices.PDFGeneration, error) {
	service.generateCalls++
	return invoices.PDFGeneration{Created: true}, nil
}

func (service *invoicePDFServiceStub) Open(context.Context, int64) (invoices.Invoice, storage.OpenedDocument, error) {
	service.openCalls++
	data := []byte("%PDF-fictif")
	hash := sha256.Sum256(data)
	file, err := os.CreateTemp("", "invoice-router-*.pdf")
	if err != nil {
		return invoices.Invoice{}, storage.OpenedDocument{}, err
	}
	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		return invoices.Invoice{}, storage.OpenedDocument{}, err
	}
	if _, err = file.Seek(0, 0); err != nil {
		_ = file.Close()
		return invoices.Invoice{}, storage.OpenedDocument{}, err
	}
	return invoices.Invoice{InvoiceNumber: "INV-20260908-A1B2C3", PDF: &invoices.PDFArtifact{SHA256: hash}}, storage.OpenedDocument{Content: file, Size: int64(len(data))}, nil
}

func TestInvoiceRouteRequiresAdmin(t *testing.T) {
	for _, test := range []struct {
		name, role string
		sessionErr error
		status     int
		calls      int
	}{{"admin", "ADMIN", nil, 404, 1}, {"user", "USER", nil, 403, 0}, {"anonymous", "", sessions.ErrInvalidSession, 401, 0}} {
		t.Run(test.name, func(t *testing.T) {
			reader := &invoiceReaderStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: test.role}, sessionErr: test.sessionErr}
			config := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
				subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil),
				auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config),
				AdminHandlers{Invoices: invoices.NewHandler(reader, nil)})
			request := httptest.NewRequest(http.MethodGet, "/admin/orders/7/invoice", nil)
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || reader.calls != test.calls {
				t.Fatalf("code=%d calls=%d", response.Code, reader.calls)
			}
		})
	}
}

func TestInvoicePDFRoutesRequireAdminAndPOSTRequiresCSRF(t *testing.T) {
	for _, test := range []struct {
		name, method, role, csrf string
		cookie                   bool
		status, generate, open   int
	}{
		{"post admin", http.MethodPost, "ADMIN", "VALID_CSRF", true, 201, 1, 0},
		{"post missing csrf", http.MethodPost, "ADMIN", "", true, 403, 0, 0},
		{"post individual", http.MethodPost, "USER", "VALID_CSRF", true, 403, 0, 0},
		{"post company", http.MethodPost, "USER", "VALID_CSRF", true, 403, 0, 0},
		{"post employee", http.MethodPost, "EMPLOYEE", "VALID_CSRF", true, 403, 0, 0},
		{"post anonymous", http.MethodPost, "", "VALID_CSRF", false, 401, 0, 0},
		{"get admin without csrf", http.MethodGet, "ADMIN", "", true, 200, 0, 1},
		{"get individual", http.MethodGet, "USER", "", true, 403, 0, 0},
		{"get company", http.MethodGet, "USER", "", true, 403, 0, 0},
		{"get employee", http.MethodGet, "EMPLOYEE", "", true, 403, 0, 0},
		{"get anonymous", http.MethodGet, "", "", false, 401, 0, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			pdfs := &invoicePDFServiceStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: test.role}}
			config := auth.CookieConfig{LocalHTTP: true}
			handler := invoices.NewHandler(&invoiceReaderStub{}, nil).WithPDFService(pdfs)
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
				subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil),
				auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config),
				AdminHandlers{Invoices: handler})
			request := httptest.NewRequest(test.method, "/admin/orders/7/invoice/pdf", bytes.NewReader(nil))
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || pdfs.generateCalls != test.generate || pdfs.openCalls != test.open {
				t.Fatalf("code=%d generate=%d open=%d", response.Code, pdfs.generateCalls, pdfs.openCalls)
			}
		})
	}
}
