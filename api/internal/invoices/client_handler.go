package invoices

import (
	"context"
	"errors"
	"net/http"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/storage"
)

type ClientInvoiceReader interface {
	GetByOrderID(context.Context, ClientIdentity, int64) (Invoice, error)
}

type ClientInvoicePDFService interface {
	OpenInvoice(context.Context, Invoice) (Invoice, storage.OpenedDocument, error)
}

// ClientHandler est une frontière en lecture seule distincte des routes Admin.
// Son Reader applique l'ownership avant que les snapshots ou fichiers ne soient
// transmis au navigateur.
type ClientHandler struct {
	reader ClientInvoiceReader
	logos  LogoStore
	pdfs   ClientInvoicePDFService
}

func NewClientHandler(reader ClientInvoiceReader, logos LogoStore) *ClientHandler {
	return &ClientHandler{reader: reader, logos: logos}
}

func (handler *ClientHandler) WithPDFService(service ClientInvoicePDFService) *ClientHandler {
	handler.pdfs = service
	return handler
}

func (handler *ClientHandler) Get(w http.ResponseWriter, r *http.Request) {
	invoice, ok := handler.authorizedInvoice(w, r)
	if !ok {
		return
	}
	writeInvoiceJSON(w, http.StatusOK, clientInvoiceDTOFromDomain(invoice))
}

func (handler *ClientHandler) GetLogo(w http.ResponseWriter, r *http.Request) {
	invoice, ok := handler.authorizedInvoice(w, r)
	if !ok {
		return
	}
	if invoice.Seller.LogoPath == nil || invoice.Seller.LogoSHA256 == nil {
		invoiceError(w, http.StatusNotFound, "not_found", "Facture introuvable.")
		return
	}
	serveInvoiceLogo(w, r, invoice, handler.logos)
}

func (handler *ClientHandler) DownloadPDF(w http.ResponseWriter, r *http.Request) {
	invoice, ok := handler.authorizedInvoice(w, r)
	if !ok {
		return
	}
	if invoice.PDF == nil {
		invoiceError(w, http.StatusNotFound, "not_found", "Facture introuvable.")
		return
	}
	if handler.pdfs == nil {
		invoiceError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	verified, opened, err := handler.pdfs.OpenInvoice(r.Context(), invoice)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrPDFNotGenerated) {
		invoiceError(w, http.StatusNotFound, "not_found", "Facture introuvable.")
		return
	}
	if err != nil {
		invoiceError(w, http.StatusInternalServerError, "internal_error", "Impossible de télécharger le PDF de la facture.")
		return
	}
	serveInvoicePDF(w, r, verified, opened)
}

func (handler *ClientHandler) authorizedInvoice(w http.ResponseWriter, r *http.Request) (Invoice, bool) {
	orderID, err := invoiceOrderID(r)
	if err != nil {
		invoiceError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return Invoice{}, false
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.reader == nil {
		invoiceError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return Invoice{}, false
	}
	if !clientInvoiceIdentitySupported(ClientIdentity{UserID: identity.UserID, Role: identity.Role, CustomerType: identity.CustomerType}) {
		invoiceError(w, http.StatusNotFound, "not_found", "Facture introuvable.")
		return Invoice{}, false
	}
	invoice, err := handler.reader.GetByOrderID(r.Context(), ClientIdentity{
		UserID: identity.UserID, Role: identity.Role, CustomerType: identity.CustomerType,
	}, orderID)
	if errors.Is(err, ErrNotFound) {
		invoiceError(w, http.StatusNotFound, "not_found", "Facture introuvable.")
		return Invoice{}, false
	}
	if err != nil {
		invoiceError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return Invoice{}, false
	}
	return invoice, true
}

func clientInvoiceIdentitySupported(identity ClientIdentity) bool {
	return identity.UserID > 0 && identity.Role == "USER" &&
		(identity.CustomerType == "INDIVIDUAL" || identity.CustomerType == "COMPANY")
}

type clientInvoiceDTO struct {
	ID            string                   `json:"id"`
	InvoiceNumber string                   `json:"invoice_number"`
	InvoiceDate   string                   `json:"invoice_date"`
	IssuedAt      string                   `json:"issued_at"`
	OrderNumber   string                   `json:"order_number"`
	Seller        clientInvoiceSellerDTO   `json:"seller"`
	Customer      clientInvoiceCustomerDTO `json:"customer"`
	Billing       clientInvoiceAddressDTO  `json:"billing_address"`
	PaymentMode   string                   `json:"payment_mode"`
	PaymentStatus string                   `json:"payment_status"`
	Items         []clientInvoiceItemDTO   `json:"items"`
	VAT           []clientInvoiceVATDTO    `json:"vat_summaries"`
	Totals        clientInvoiceTotalsDTO   `json:"totals"`
	HasPDF        bool                     `json:"has_pdf"`
}

type clientInvoiceSellerDTO struct {
	LegalName  string  `json:"legal_name"`
	Address    string  `json:"address"`
	PostalCode string  `json:"postal_code"`
	Locality   string  `json:"locality"`
	Country    string  `json:"country"`
	UID        *string `json:"uid"`
	VATNumber  *string `json:"vat_number"`
	Email      string  `json:"email"`
	Phone      string  `json:"phone"`
	HasLogo    bool    `json:"has_logo"`
}

type clientInvoiceCustomerDTO struct {
	Number *string `json:"number"`
	Name   *string `json:"name"`
	Email  *string `json:"email"`
	Phone  *string `json:"phone"`
}

type clientInvoiceAddressDTO struct {
	Address    string `json:"address"`
	PostalCode string `json:"postal_code"`
	Locality   string `json:"locality"`
	Country    string `json:"country"`
}

type clientInvoiceItemDTO struct {
	ID               string  `json:"id"`
	ProductID        *string `json:"product_id"`
	ProductReference string  `json:"product_reference"`
	ProductName      string  `json:"product_name"`
	ProductDetail    *string `json:"product_detail"`
	ProductOrigin    *string `json:"product_origin"`
	ProductUnit      string  `json:"product_unit"`
	Quantity         string  `json:"quantity"`
	UnitPriceCents   string  `json:"unit_price_cents"`
	VATRate          string  `json:"vat_rate"`
	LineHTExactCents string  `json:"line_ht_exact_cents"`
	TotalHTCents     string  `json:"total_ht_cents"`
	TotalVATCents    string  `json:"total_vat_cents"`
	TotalTTCCents    string  `json:"total_ttc_cents"`
	PricingModel     string  `json:"pricing_model"`
	PackageWeightKG  *string `json:"package_weight_kg"`
}

type clientInvoiceVATDTO struct {
	VATRate               string `json:"vat_rate"`
	TaxableBaseExactCents string `json:"taxable_base_exact_cents"`
	TaxableBaseCents      string `json:"taxable_base_cents"`
	VATAmountCents        string `json:"vat_amount_cents"`
}

type clientInvoiceTotalsDTO struct {
	TotalHTCents       string `json:"total_ht_cents"`
	TotalVATCents      string `json:"total_vat_cents"`
	CashRoundingCents  string `json:"cash_rounding_cents"`
	TotalTTCCents      string `json:"total_ttc_cents"`
	CreditAppliedCents string `json:"credit_applied_cents"`
	AmountDueCents     string `json:"amount_due_cents"`
	TTCRoundingPolicy  string `json:"total_ttc_rounding_policy"`
}

func clientInvoiceDTOFromDomain(invoice Invoice) clientInvoiceDTO {
	items := make([]clientInvoiceItemDTO, len(invoice.Items))
	for index, item := range invoice.Items {
		var productID *string
		if item.ProductID != "" {
			value := item.ProductID
			productID = &value
		}
		items[index] = clientInvoiceItemDTO{ID: item.ID, ProductID: productID,
			ProductReference: item.ProductReference, ProductName: item.ProductName, ProductDetail: item.ProductDetail,
			ProductOrigin: item.ProductOrigin, ProductUnit: item.ProductUnit, Quantity: item.Quantity,
			UnitPriceCents: item.UnitPriceCents, VATRate: item.VATRate, LineHTExactCents: item.LineHTExactCents,
			TotalHTCents: item.TotalHTCents, TotalVATCents: item.TotalVATCents, TotalTTCCents: item.TotalTTCCents,
			PricingModel: item.PricingModel, PackageWeightKG: item.PackageWeightKG}
	}
	vat := make([]clientInvoiceVATDTO, len(invoice.VAT))
	for index, group := range invoice.VAT {
		vat[index] = clientInvoiceVATDTO{VATRate: group.Rate, TaxableBaseExactCents: group.TaxableBaseExactCents,
			TaxableBaseCents: group.TaxableBaseCents, VATAmountCents: group.VATCents}
	}
	return clientInvoiceDTO{ID: invoice.ID, InvoiceNumber: invoice.InvoiceNumber,
		InvoiceDate: invoice.InvoiceDate.Format(time.DateOnly), IssuedAt: invoice.CreatedAt.UTC().Format(time.RFC3339Nano),
		OrderNumber: invoice.OrderNumber, Seller: clientInvoiceSellerDTO{LegalName: invoice.Seller.LegalName,
			Address: invoice.Seller.Address, PostalCode: invoice.Seller.PostalCode, Locality: invoice.Seller.Locality,
			Country: invoice.Seller.Country, UID: invoice.Seller.UID, VATNumber: invoice.Seller.VATNumber,
			Email: invoice.Seller.Email, Phone: invoice.Seller.Phone, HasLogo: invoice.Seller.LogoPath != nil},
		Customer: clientInvoiceCustomerDTO{Number: invoice.CustomerNumber, Name: invoice.CustomerName,
			Email: invoice.CustomerEmail, Phone: invoice.CustomerPhone},
		Billing: clientInvoiceAddressDTO{Address: invoice.BillingAddress, PostalCode: invoice.BillingPostalCode,
			Locality: invoice.BillingLocality, Country: invoice.BillingCountry},
		PaymentMode: invoice.PaymentMode, PaymentStatus: invoice.PaymentStatus, Items: items, VAT: vat,
		Totals: clientInvoiceTotalsDTO{TotalHTCents: invoice.TotalHTCents, TotalVATCents: invoice.TotalVATCents,
			CashRoundingCents: invoice.CashRoundingCents, TotalTTCCents: invoice.TotalTTCCents,
			CreditAppliedCents: invoice.CreditAppliedCents, AmountDueCents: invoice.AmountDueCents,
			TTCRoundingPolicy: invoice.TTCRoundingPolicy}, HasPDF: invoice.PDF != nil}
}
