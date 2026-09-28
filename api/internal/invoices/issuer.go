package invoices

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"time"

	"foodshop/api/internal/settings"
	"foodshop/api/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const maximumNumberAttempts = 8

type Executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type LogoStore interface {
	Open(context.Context, string) (storage.OpenedImage, error)
}

type Issuer struct {
	numbers *NumberGenerator
	logos   LogoStore
}

func NewIssuer(numbers *NumberGenerator, logos LogoStore) *Issuer {
	return &Issuer{numbers: numbers, logos: logos}
}

// Issue matérialise dans la transaction reçue les données que la validation
// Admin vient de figer : client, adresse, lignes, TVA et totaux. Il ne recharge
// ni Product ni Promotion et ne commence ni ne termine lui-même la transaction ;
// toute erreur laisse donc la validation de l'Order décider du rollback global.
func (issuer *Issuer) Issue(ctx context.Context, db Executor, source Source, issuedAt time.Time) (Invoice, error) {
	if err := validateSource(source); err != nil {
		return Invoice{}, err
	}
	seller, timezone, err := lockSeller(ctx, db)
	if err != nil {
		return Invoice{}, err
	}
	if err = issuer.verifyLogo(ctx, seller); err != nil {
		return Invoice{}, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return Invoice{}, fmt.Errorf("invoice timezone: %w", err)
	}
	allocated, err := allocate(source)
	if err != nil {
		return Invoice{}, err
	}
	invoiceDate := issuedAt.In(location)
	documentPolicy := DocumentPolicyStandardV1
	if source.CompanyOrder {
		documentPolicy = DocumentPolicyCompanyPackagingV2
	}
	var invoiceID int64
	var number string
	// La date civile utilise le fuseau configuré et le suffixe provient de
	// crypto/rand. Une collision d'invoice_number réessaie jusqu'à huit suffixes ;
	// l'unicité order_id refuse séparément une seconde Invoice pour la même Order.
	for range maximumNumberAttempts {
		suffix, suffixErr := issuer.numbers.Suffix()
		if suffixErr != nil {
			return Invoice{}, fmt.Errorf("invoice number: %w", suffixErr)
		}
		number = "INV-" + invoiceDate.Format("20060102") + "-" + suffix
		err = db.QueryRow(ctx, `INSERT INTO invoices (
invoice_number,order_id,invoice_date,customer_number,customer_name,customer_email,customer_phone,
billing_address,billing_postal_code,billing_locality,billing_country,total_ht_cents,total_vat_cents,cash_rounding_cents,total_ttc_cents,total_ttc_rounding_policy,
document_policy,pdf_path,locked,created_at,seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,
seller_uid,seller_vat_number,seller_email,seller_phone,seller_logo_path,seller_logo_sha256)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::NUMERIC,$13::NUMERIC,$14,$15::NUMERIC,$16,
$17,NULL,TRUE,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29)
ON CONFLICT (invoice_number) DO NOTHING RETURNING id`, number, source.OrderID, invoiceDate, source.CustomerNumber,
			source.CustomerName, source.CustomerEmail, source.CustomerPhone, source.BillingAddress, source.BillingPostalCode,
			source.BillingLocality, source.BillingCountry, source.TotalHTCents, source.TotalVATCents, source.CashRoundingCents,
			source.TotalTTCCents, source.TTCRoundingPolicy, documentPolicy, issuedAt, seller.LegalName, seller.Address, seller.PostalCode, seller.Locality, seller.Country, seller.UID,
			seller.VATNumber, seller.Email, seller.Phone, seller.LogoPath, hashBytes(seller.LogoSHA256)).Scan(&invoiceID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			if constraint(err) == "invoices_order_id_key" {
				return Invoice{}, ErrInvoiceAlreadyExists
			}
			return Invoice{}, fmt.Errorf("insert invoice: %w", err)
		}
		break
	}
	if invoiceID == 0 {
		return Invoice{}, ErrNumberExhausted
	}
	for index, item := range source.Items {
		var productID any
		if item.ProductID != "" {
			productID = item.ProductID
		}
		pricingModel := item.PricingModel
		if pricingModel == "" {
			pricingModel = "LEGACY"
		}
		_, err = db.Exec(ctx, `INSERT INTO invoice_items (
invoice_id,product_id,tax_category_id,product_reference,product_name,product_detail,origin,product_unit,
quantity,unit_price_cents,vat_rate,line_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents,
pricing_model,package_weight_kg)
VALUES ($1,$2,NULL,$3,$4,$5,$6,$7,$8::NUMERIC,$9::INTEGER,$10::NUMERIC,$11::NUMERIC,$12::NUMERIC,$13::NUMERIC,$14::NUMERIC,$15,$16::NUMERIC)`,
			invoiceID, productID, item.ProductReference, item.ProductName, item.ProductDetail, item.ProductOrigin,
			item.ProductUnit, item.Quantity, item.UnitPriceCents, item.VATRate, item.LineHTExactCents,
			allocated[index].HT, allocated[index].VAT, allocated[index].TTC, pricingModel, item.PackageWeightKG)
		if err != nil {
			return Invoice{}, fmt.Errorf("insert invoice item: %w", err)
		}
	}
	for _, group := range source.VAT {
		_, err = db.Exec(ctx, `INSERT INTO invoice_vat_summaries
(invoice_id,vat_rate,taxable_base_exact_cents,taxable_base_cents,vat_amount_cents)
VALUES ($1,$2::NUMERIC,$3::NUMERIC,$4::NUMERIC,$5::NUMERIC)`, invoiceID, group.Rate,
			group.TaxableBaseExactCents, group.TaxableBaseCents, group.VATCents)
		if err != nil {
			return Invoice{}, fmt.Errorf("insert invoice vat summary: %w", err)
		}
	}
	return Invoice{ID: strconv.FormatInt(invoiceID, 10), OrderID: source.OrderID, InvoiceNumber: number,
		OrderNumber: source.OrderNumber, InvoiceDate: invoiceDate, CreatedAt: issuedAt, Seller: seller,
		CustomerNumber: source.CustomerNumber, CustomerName: source.CustomerName, CustomerEmail: source.CustomerEmail,
		CustomerPhone: source.CustomerPhone, BillingAddress: source.BillingAddress, BillingPostalCode: source.BillingPostalCode,
		BillingLocality: source.BillingLocality, BillingCountry: source.BillingCountry, PaymentMode: source.PaymentMode,
		PaymentStatus: source.PaymentStatus, DocumentPolicy: documentPolicy, TotalHTCents: source.TotalHTCents, TotalVATCents: source.TotalVATCents,
		CashRoundingCents: source.CashRoundingCents, TTCRoundingPolicy: source.TTCRoundingPolicy,
		TotalTTCCents: source.TotalTTCCents, CreditAppliedCents: "0", AmountDueCents: source.TotalTTCCents,
		Locked: true}, nil
}

func lockSeller(ctx context.Context, db Executor) (SellerSnapshot, string, error) {
	var current settings.SellerSettings
	var hash []byte
	var timezone string
	// FOR SHARE garde Seller Settings et Store Settings stables pendant la
	// construction du snapshot Invoice, sans réclamer un verrou d'écriture.
	err := db.QueryRow(ctx, `SELECT s.legal_name,s.address,s.postal_code,s.locality,s.country,s.uid,s.vat_number,
s.email,s.phone,s.logo_path,s.logo_sha256,st.timezone
FROM seller_settings s CROSS JOIN store_settings st WHERE s.id=1 FOR SHARE OF s,st`).Scan(&current.LegalName,
		&current.Address, &current.PostalCode, &current.Locality, &current.Country, &current.UID, &current.VATNumber,
		&current.Email, &current.Phone, &current.LogoPath, &hash, &timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return SellerSnapshot{}, "", ErrSellerMissing
	}
	if err != nil {
		return SellerSnapshot{}, "", fmt.Errorf("lock seller settings: %w", err)
	}
	if hash != nil {
		if len(hash) != 32 {
			return SellerSnapshot{}, "", ErrSellerMissing
		}
		var value [32]byte
		copy(value[:], hash)
		current.LogoSHA256 = &value
	}
	snapshot := settings.BuildInvoiceSellerSnapshot(current)
	return SellerSnapshot{LegalName: snapshot.LegalName, Address: snapshot.Address, PostalCode: snapshot.PostalCode,
		Locality: snapshot.Locality, Country: snapshot.Country, UID: snapshot.UID, VATNumber: snapshot.VATNumber,
		Email: snapshot.Email, Phone: snapshot.Phone, LogoPath: snapshot.LogoPath, LogoSHA256: snapshot.LogoSHA256}, timezone, nil
}

func (issuer *Issuer) verifyLogo(ctx context.Context, seller SellerSnapshot) error {
	if seller.LogoPath == nil && seller.LogoSHA256 == nil {
		return nil
	}
	if seller.LogoPath == nil || seller.LogoSHA256 == nil || issuer.logos == nil {
		return ErrSellerLogoMissing
	}
	opened, err := issuer.logos.Open(ctx, *seller.LogoPath)
	if err != nil {
		return ErrSellerLogoMissing
	}
	defer opened.Content.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, opened.Content); err != nil {
		return ErrSellerLogoMissing
	}
	returnHash := hash.Sum(nil)
	if len(returnHash) != len(seller.LogoSHA256) {
		return ErrSellerLogoMissing
	}
	for index := range returnHash {
		if returnHash[index] != seller.LogoSHA256[index] {
			return ErrSellerLogoMissing
		}
	}
	return nil
}

func validateSource(source Source) error {
	orderID, err := strconv.ParseInt(source.OrderID, 10, 64)
	if err != nil || orderID <= 0 || source.OrderNumber == "" || source.CustomerName == nil || *source.CustomerName == "" ||
		source.BillingAddress == "" || source.BillingPostalCode == "" || source.BillingLocality == "" || source.BillingCountry == "" || len(source.Items) == 0 ||
		!validSourceTotals(source) {
		return ErrInvalidSource
	}
	return nil
}

func validSourceTotals(source Source) bool {
	ht, htOK := new(big.Int).SetString(source.TotalHTCents, 10)
	vat, vatOK := new(big.Int).SetString(source.TotalVATCents, 10)
	ttc, ttcOK := new(big.Int).SetString(source.TotalTTCCents, 10)
	delta, deltaErr := strconv.ParseInt(source.CashRoundingCents, 10, 16)
	if !htOK || !vatOK || !ttcOK || deltaErr != nil || ht.Sign() < 0 || vat.Sign() < 0 || ttc.Sign() < 0 || delta < -2 || delta > 2 {
		return false
	}
	raw := new(big.Int).Add(ht, vat)
	if new(big.Int).Sub(ttc, raw).Cmp(big.NewInt(delta)) != 0 {
		return false
	}
	switch source.TTCRoundingPolicy {
	case "CENT":
		return delta == 0
	case "CASH_0_05":
		return new(big.Int).Mod(new(big.Int).Set(ttc), big.NewInt(5)).Sign() == 0
	default:
		return false
	}
}

func hashBytes(value *[32]byte) []byte {
	if value == nil {
		return nil
	}
	return value[:]
}

func constraint(err error) string {
	var postgres *pgconn.PgError
	if errors.As(err, &postgres) {
		return postgres.ConstraintName
	}
	return ""
}
