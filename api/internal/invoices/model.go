package invoices

import "time"

type Source struct {
	OrderID, OrderNumber                        string
	CustomerNumber, CustomerName, CustomerEmail *string
	CustomerPhone                               *string
	BillingAddress, BillingPostalCode           string
	BillingLocality, BillingCountry             string
	PaymentMode, PaymentStatus                  string
	TotalHTCents, TotalVATCents, TotalTTCCents  string
	Items                                       []SourceItem
	VAT                                         []SourceVAT
}

type SourceItem struct {
	ID, ProductID                 string
	ProductReference, ProductName string
	ProductDetail, ProductOrigin  *string
	ProductUnit, Quantity         string
	UnitPriceCents, VATRate       string
	LineHTExactCents              string
}

type SourceVAT struct {
	Rate, TaxableBaseExactCents, TaxableBaseCents, VATCents string
}

type SellerSnapshot struct {
	LegalName, Address, PostalCode, Locality, Country string
	UID, VATNumber                                    *string
	Email, Phone                                      string
	LogoPath                                          *string
	LogoSHA256                                        *[32]byte
}

// PDFArtifact regroupe les trois propriétés indissociables d'un PDF officiel.
// Path est une clé logique privée du Storage. Le type [32]byte garantit dans le
// domaine la taille exacte d'une empreinte SHA-256.
type PDFArtifact struct {
	Path            string
	SHA256          [32]byte
	TemplateVersion string
}

type Invoice struct {
	ID, OrderID, InvoiceNumber, OrderNumber string
	InvoiceDate, CreatedAt                  time.Time
	Seller                                  SellerSnapshot
	CustomerNumber, CustomerName            *string
	CustomerEmail, CustomerPhone            *string
	BillingAddress, BillingPostalCode       string
	BillingLocality, BillingCountry         string
	PaymentMode, PaymentStatus              string
	TotalHTCents, TotalVATCents             string
	TotalTTCCents                           string
	Locked                                  bool
	PDF                                     *PDFArtifact
	Items                                   []Item
	VAT                                     []VATSummary
}

type Item struct {
	ID, ProductID                 string
	ProductReference, ProductName string
	ProductDetail, ProductOrigin  *string
	ProductUnit, Quantity         string
	UnitPriceCents, VATRate       string
	LineHTExactCents              string
	TotalHTCents, TotalVATCents   string
	TotalTTCCents                 string
}

type VATSummary struct {
	Rate, TaxableBaseExactCents, TaxableBaseCents, VATCents string
}
