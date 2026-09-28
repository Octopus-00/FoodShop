package invoices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"foodshop/api/internal/storage"
)

type InvoiceReader interface {
	GetByOrderID(context.Context, int64) (Invoice, error)
}

type Handler struct {
	reader InvoiceReader
	logos  LogoStore
	pdfs   InvoicePDFService
}

type InvoicePDFService interface {
	Generate(context.Context, int64) (PDFGeneration, error)
	Open(context.Context, int64) (Invoice, storage.OpenedDocument, error)
}

func NewHandler(reader InvoiceReader, logos LogoStore) *Handler {
	return &Handler{reader: reader, logos: logos}
}

func (handler *Handler) WithPDFService(service InvoicePDFService) *Handler {
	handler.pdfs = service
	return handler
}

func (handler *Handler) GeneratePDF(w http.ResponseWriter, r *http.Request) {
	orderID, err := invoiceOrderID(r)
	if err != nil {
		invoiceError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	if handler.pdfs == nil {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	generated, err := handler.pdfs.Generate(r.Context(), orderID)
	if errors.Is(err, ErrNotFound) {
		invoiceError(w, 404, "not_found", "Facture introuvable.")
		return
	}
	if errors.Is(err, ErrPDFNotReady) {
		invoiceError(w, http.StatusConflict, "invoice_not_ready", "La facture PDF sera disponible après la livraison.")
		return
	}
	if err != nil {
		invoiceError(w, 500, "internal_error", "Impossible de générer le PDF de la facture.")
		return
	}
	status := http.StatusOK
	if generated.Created {
		status = http.StatusCreated
	}
	writeInvoiceJSON(w, status, map[string]bool{"has_pdf": true})
}

func (handler *Handler) DownloadPDF(w http.ResponseWriter, r *http.Request) {
	orderID, err := invoiceOrderID(r)
	if err != nil {
		invoiceError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	if handler.pdfs == nil {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	invoice, opened, err := handler.pdfs.Open(r.Context(), orderID)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrPDFNotGenerated) {
		invoiceError(w, 404, "not_found", "PDF de facture introuvable.")
		return
	}
	if err != nil {
		invoiceError(w, 500, "internal_error", "Impossible de télécharger le PDF de la facture.")
		return
	}
	serveInvoicePDF(w, r, invoice, opened)
}

func serveInvoicePDF(w http.ResponseWriter, r *http.Request, invoice Invoice, opened storage.OpenedDocument) {
	defer opened.Content.Close()
	// Le hash persistant de l'artefact officiel devient l'ETag ; ce handler ne
	// régénère ni ne revalorise la facture pendant son téléchargement.
	etag := fmt.Sprintf("\"%x\"", invoice.PDF.SHA256[:])
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "Facture-" + invoice.InvoiceNumber + ".pdf"}))
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	http.ServeContent(w, r, "", time.Time{}, opened.Content)
}

func invoiceOrderID(r *http.Request) (int64, error) {
	raw := r.PathValue("id")
	orderID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || orderID <= 0 || strconv.FormatInt(orderID, 10) != raw {
		return 0, errors.New("invalid order id")
	}
	return orderID, nil
}

func etagMatches(header, expected string) bool {
	for _, candidate := range strings.Split(header, ",") {
		if strings.TrimSpace(candidate) == expected || strings.TrimSpace(candidate) == "*" {
			return true
		}
	}
	return false
}

func (handler *Handler) Get(w http.ResponseWriter, r *http.Request) {
	orderID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || orderID <= 0 {
		invoiceError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	invoice, err := handler.reader.GetByOrderID(r.Context(), orderID)
	if errors.Is(err, ErrNotFound) {
		invoiceError(w, 404, "not_found", "Facture introuvable.")
		return
	}
	if err != nil {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	writeInvoiceJSON(w, 200, invoiceDTO(invoice))
}

func (handler *Handler) GetLogo(w http.ResponseWriter, r *http.Request) {
	orderID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || orderID <= 0 {
		invoiceError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	invoice, err := handler.reader.GetByOrderID(r.Context(), orderID)
	if errors.Is(err, ErrNotFound) {
		invoiceError(w, 404, "not_found", "Logo introuvable.")
		return
	}
	if err != nil || handler.logos == nil {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	if invoice.Seller.LogoPath == nil || invoice.Seller.LogoSHA256 == nil {
		invoiceError(w, 404, "not_found", "Logo introuvable.")
		return
	}
	serveInvoiceLogo(w, r, invoice, handler.logos)
}

func serveInvoiceLogo(w http.ResponseWriter, r *http.Request, invoice Invoice, logos LogoStore) {
	if logos == nil {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	opened, err := logos.Open(r.Context(), *invoice.Seller.LogoPath)
	if err != nil {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	defer opened.Content.Close()
	// Le logo est relu depuis Storage puis vérifié contre le hash du Seller
	// Snapshot de l'Invoice. Le logo vendeur courant ne peut donc pas altérer
	// rétroactivement une facture déjà émise.
	header := make([]byte, 512)
	n, readErr := opened.Content.Read(header)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	if _, err = opened.Content.Seek(0, 0); err != nil {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	contentType := http.DetectContentType(header[:n])
	if contentType != "image/png" && contentType != "image/jpeg" {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	hasher := sha256.New()
	if _, err = io.Copy(hasher, opened.Content); err != nil || !bytes.Equal(hasher.Sum(nil), invoice.Seller.LogoSHA256[:]) {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	if _, err = opened.Content.Seek(0, 0); err != nil {
		invoiceError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", fmt.Sprintf("\"%x\"", invoice.Seller.LogoSHA256[:]))
	http.ServeContent(w, r, "", time.Time{}, opened.Content)
}

func invoiceDTO(invoice Invoice) map[string]any {
	var logoURL *string
	if invoice.Seller.LogoPath != nil {
		value := "/admin/orders/" + invoice.OrderID + "/invoice/logo"
		logoURL = &value
	}
	items := make([]map[string]any, 0, len(invoice.Items))
	for _, item := range invoice.Items {
		var productID *string
		if item.ProductID != "" {
			value := item.ProductID
			productID = &value
		}
		items = append(items, map[string]any{"id": item.ID, "product_id": productID, "product_reference": item.ProductReference,
			"product_name": item.ProductName, "product_detail": item.ProductDetail, "product_origin": item.ProductOrigin,
			"product_unit": item.ProductUnit, "quantity": item.Quantity, "unit_price_cents": item.UnitPriceCents,
			"vat_rate": item.VATRate, "line_ht_exact_cents": item.LineHTExactCents, "total_ht_cents": item.TotalHTCents,
			"total_vat_cents": item.TotalVATCents, "total_ttc_cents": item.TotalTTCCents, "pricing_model": item.PricingModel})
	}
	vat := make([]map[string]string, 0, len(invoice.VAT))
	for _, group := range invoice.VAT {
		vat = append(vat, map[string]string{"vat_rate": group.Rate, "taxable_base_exact_cents": group.TaxableBaseExactCents,
			"taxable_base_cents": group.TaxableBaseCents, "vat_amount_cents": group.VATCents})
	}
	return map[string]any{"id": invoice.ID, "invoice_number": invoice.InvoiceNumber, "order_id": invoice.OrderID,
		"order_number": invoice.OrderNumber, "invoice_date": invoice.InvoiceDate.Format("2006-01-02"),
		"issued_at": invoice.CreatedAt.UTC().Format(time.RFC3339Nano), "seller": map[string]any{"legal_name": invoice.Seller.LegalName,
			"address": invoice.Seller.Address, "postal_code": invoice.Seller.PostalCode, "locality": invoice.Seller.Locality,
			"country": invoice.Seller.Country, "uid": invoice.Seller.UID, "vat_number": invoice.Seller.VATNumber,
			"email": invoice.Seller.Email, "phone": invoice.Seller.Phone, "has_logo": invoice.Seller.LogoPath != nil, "logo_url": logoURL},
		"customer": map[string]any{"number": invoice.CustomerNumber, "name": invoice.CustomerName, "email": invoice.CustomerEmail,
			"phone": invoice.CustomerPhone}, "billing_address": map[string]string{"address": invoice.BillingAddress,
			"postal_code": invoice.BillingPostalCode, "locality": invoice.BillingLocality, "country": invoice.BillingCountry},
		"payment_mode": invoice.PaymentMode, "payment_status": invoice.PaymentStatus, "items": items, "vat_summaries": vat,
		"totals": map[string]string{"total_ht_cents": invoice.TotalHTCents, "total_vat_cents": invoice.TotalVATCents,
			"cash_rounding_cents": invoice.CashRoundingCents, "total_ttc_cents": invoice.TotalTTCCents,
			"credit_applied_cents": invoice.CreditAppliedCents, "amount_due_cents": invoice.AmountDueCents,
			"total_ttc_rounding_policy": invoice.TTCRoundingPolicy}, "has_pdf": invoice.PDF != nil, "pdf_status": invoice.PDFStatus()}
}

func invoiceError(w http.ResponseWriter, status int, code, message string) {
	writeInvoiceJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeInvoiceJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
