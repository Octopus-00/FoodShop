package invoices

import (
	"strings"
	"time"
)

const (
	DocumentPolicyStandardV1         = "STANDARD_V1"
	DocumentPolicyCompanyPackagingV2 = "COMPANY_PACKAGING_V2"
	PDFStatusAvailable               = "AVAILABLE"
	PDFStatusReadyToGenerate         = "READY_TO_GENERATE"
	PDFStatusNotReady                = "NOT_READY"
)

type Source struct {
	OrderID, OrderNumber                        string
	CustomerNumber, CustomerName, CustomerEmail *string
	CustomerPhone                               *string
	BillingAddress, BillingPostalCode           string
	BillingLocality, BillingCountry             string
	PaymentMode, PaymentStatus                  string
	TotalHTCents, TotalVATCents                 string
	CashRoundingCents, TotalTTCCents            string
	TTCRoundingPolicy                           string
	CompanyOrder                                bool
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
	PricingModel                  string
	PackageWeightKG               *string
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

// Invoice est la matérialisation financière persistée d'une Order, distincte
// de son workflow opérationnel et des octets PDF qui pourront la représenter.
// Ses snapshots restent historiques ; PaymentStatus et OrderStatus sont des
// projections de l'Order liée, tandis que règlement et consignes complètent
// ensuite l'agrégat sans recalculer ses totaux d'origine.
type Invoice struct {
	ID, OrderID, InvoiceNumber, OrderNumber string
	InvoiceDate, CreatedAt                  time.Time
	Seller                                  SellerSnapshot
	CustomerNumber, CustomerName            *string
	CustomerEmail, CustomerPhone            *string
	BillingAddress, BillingPostalCode       string
	BillingLocality, BillingCountry         string
	PaymentMode, PaymentStatus              string
	OrderStatus, DocumentPolicy             string
	TotalHTCents, TotalVATCents             string
	CashRoundingCents, TTCRoundingPolicy    string
	TotalTTCCents, CreditAppliedCents       string
	AmountDueCents                          string
	Locked                                  bool
	PDF                                     *PDFArtifact
	Items                                   []Item
	VAT                                     []VATSummary
	PackagingLines                          []InvoicePackagingLine
}

type InvoicePackagingLine struct {
	PackagingTypeID                     int64
	Name                                string
	UnitValueCents, SortOrder           int
	DeliveredQuantity, ReturnedQuantity int64
}

func (invoice Invoice) PDFStatus() string {
	if invoice.PDF != nil {
		return PDFStatusAvailable
	}
	if invoice.DocumentPolicy == DocumentPolicyStandardV1 {
		return PDFStatusReadyToGenerate
	}
	if invoice.DocumentPolicy == DocumentPolicyCompanyPackagingV2 && invoice.OrderStatus == "DELIVERED" && len(invoice.PackagingLines) > 0 && validatePackagingLines(invoice.PackagingLines) == nil {
		return PDFStatusReadyToGenerate
	}
	return PDFStatusNotReady
}

func validatePackagingLines(lines []InvoicePackagingLine) error {
	seen := make(map[int64]struct{}, len(lines))
	for _, line := range lines {
		_, duplicate := seen[line.PackagingTypeID]
		if duplicate || line.PackagingTypeID <= 0 || line.Name == "" || strings.TrimSpace(line.Name) != line.Name ||
			line.UnitValueCents < 0 || line.SortOrder <= 0 || line.DeliveredQuantity < 0 || line.ReturnedQuantity < 0 {
			return ErrPDFInvariant
		}
		seen[line.PackagingTypeID] = struct{}{}
	}
	return nil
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
	PricingModel                  string
	PackageWeightKG               *string
}

type VATSummary struct {
	Rate, TaxableBaseExactCents, TaxableBaseCents, VATCents string
}
