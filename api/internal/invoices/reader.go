package invoices

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Reader struct{ db Executor }

func NewReader(db Executor) *Reader { return &Reader{db: db} }

const invoiceAggregateSelect = `SELECT i.id,i.order_id,i.invoice_number,o.order_number,i.invoice_date,i.created_at,
i.seller_legal_name,i.seller_address,i.seller_postal_code,i.seller_locality,i.seller_country,i.seller_uid,
i.seller_vat_number,i.seller_email,i.seller_phone,i.seller_logo_path,i.seller_logo_sha256,
i.customer_number,i.customer_name,i.customer_email,i.customer_phone,i.billing_address,i.billing_postal_code,
i.billing_locality,i.billing_country,o.payment_mode::text,o.payment_status::text,o.status::text,i.document_policy,i.total_ht_cents::text,
i.total_vat_cents::text,i.cash_rounding_cents::text,i.total_ttc_cents::text,i.credit_applied_cents::text,
i.amount_due_cents::text,i.total_ttc_rounding_policy,i.locked,i.pdf_path,i.pdf_sha256,i.pdf_template_version
FROM invoices i JOIN orders o ON o.id=i.order_id`

func (reader *Reader) GetByOrderID(ctx context.Context, orderID int64) (Invoice, error) {
	return reader.get(ctx, invoiceAggregateSelect+` WHERE i.order_id=$1`, orderID)
}

// get charge l'en-tête autorisé puis les deux collections persistées. Les
// variantes clientes fournissent uniquement des clauses SQL fixes définies par
// le programme : aucune donnée HTTP n'est concaténée à la requête.
func (reader *Reader) get(ctx context.Context, query string, arguments ...any) (Invoice, error) {
	var result Invoice
	var id, storedOrderID int64
	var logoHash []byte
	var pdfPath, pdfTemplateVersion *string
	var pdfHash []byte
	err := reader.db.QueryRow(ctx, query, arguments...).Scan(&id, &storedOrderID,
		&result.InvoiceNumber, &result.OrderNumber, &result.InvoiceDate, &result.CreatedAt, &result.Seller.LegalName,
		&result.Seller.Address, &result.Seller.PostalCode, &result.Seller.Locality, &result.Seller.Country,
		&result.Seller.UID, &result.Seller.VATNumber, &result.Seller.Email, &result.Seller.Phone,
		&result.Seller.LogoPath, &logoHash, &result.CustomerNumber, &result.CustomerName, &result.CustomerEmail,
		&result.CustomerPhone, &result.BillingAddress, &result.BillingPostalCode, &result.BillingLocality,
		&result.BillingCountry, &result.PaymentMode, &result.PaymentStatus, &result.OrderStatus, &result.DocumentPolicy, &result.TotalHTCents,
		&result.TotalVATCents, &result.CashRoundingCents, &result.TotalTTCCents, &result.CreditAppliedCents,
		&result.AmountDueCents, &result.TTCRoundingPolicy,
		&result.Locked, &pdfPath, &pdfHash, &pdfTemplateVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, fmt.Errorf("read invoice: %w", err)
	}
	if !validDocumentPolicy(result.DocumentPolicy) {
		return Invoice{}, ErrPDFInvariant
	}
	if !validTTCRounding(result.TTCRoundingPolicy, result.CashRoundingCents) {
		return Invoice{}, ErrPDFInvariant
	}
	result.ID, result.OrderID = strconv.FormatInt(id, 10), strconv.FormatInt(storedOrderID, 10)
	if logoHash != nil {
		if len(logoHash) != 32 {
			return Invoice{}, errors.New("invalid invoice logo hash")
		}
		var value [32]byte
		copy(value[:], logoHash)
		result.Seller.LogoSHA256 = &value
	}
	if err = mapPDFArtifact(&result, pdfPath, pdfHash, pdfTemplateVersion); err != nil {
		return Invoice{}, err
	}
	if result.Items, err = reader.items(ctx, id); err != nil {
		return Invoice{}, err
	}
	if result.VAT, err = reader.vat(ctx, id); err != nil {
		return Invoice{}, err
	}
	if result.PackagingLines, err = reader.packaging(ctx, id); err != nil {
		return Invoice{}, err
	}
	return result, nil
}

func validTTCRounding(policy, delta string) bool {
	value, err := strconv.ParseInt(delta, 10, 16)
	if err != nil || value < -2 || value > 2 {
		return false
	}
	return (policy == "CENT" && value == 0) || policy == "CASH_0_05"
}

func validDocumentPolicy(value string) bool {
	return value == DocumentPolicyStandardV1 || value == DocumentPolicyCompanyPackagingV2
}

func mapPDFArtifact(invoice *Invoice, path *string, hash []byte, templateVersion *string) error {
	if path == nil && hash == nil && templateVersion == nil {
		invoice.PDF = nil
		return nil
	}
	if path == nil || len(hash) != 32 || templateVersion == nil || strings.TrimSpace(*path) != *path ||
		strings.TrimSpace(*templateVersion) != *templateVersion || *path == "" || *templateVersion == "" {
		return errors.New("invalid invoice PDF artifact")
	}
	artifact := PDFArtifact{Path: *path, TemplateVersion: *templateVersion}
	copy(artifact.SHA256[:], hash)
	invoice.PDF = &artifact
	return nil
}

func (reader *Reader) items(ctx context.Context, invoiceID int64) ([]Item, error) {
	rows, err := reader.db.Query(ctx, `SELECT id,product_id,product_reference,product_name,product_detail,origin,
product_unit::text,quantity::text,unit_price_cents::text,vat_rate::text,line_ht_exact_cents::text,
total_ht_cents::text,total_vat_cents::text,total_ttc_cents::text,
pricing_model::text,package_weight_kg::text
FROM invoice_items WHERE invoice_id=$1 ORDER BY id`, invoiceID)
	if err != nil {
		return nil, fmt.Errorf("read invoice items: %w", err)
	}
	defer rows.Close()
	items := make([]Item, 0)
	for rows.Next() {
		var item Item
		var id int64
		var productID *int64
		if err = rows.Scan(&id, &productID, &item.ProductReference, &item.ProductName, &item.ProductDetail,
			&item.ProductOrigin, &item.ProductUnit, &item.Quantity, &item.UnitPriceCents, &item.VATRate,
			&item.LineHTExactCents, &item.TotalHTCents, &item.TotalVATCents, &item.TotalTTCCents,
			&item.PricingModel, &item.PackageWeightKG); err != nil {
			return nil, fmt.Errorf("scan invoice item: %w", err)
		}
		item.ID = strconv.FormatInt(id, 10)
		if productID != nil {
			item.ProductID = strconv.FormatInt(*productID, 10)
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invoice items: %w", err)
	}
	return items, nil
}

func (reader *Reader) vat(ctx context.Context, invoiceID int64) ([]VATSummary, error) {
	rows, err := reader.db.Query(ctx, `SELECT vat_rate::text,taxable_base_exact_cents::text,
taxable_base_cents::text,vat_amount_cents::text FROM invoice_vat_summaries WHERE invoice_id=$1 ORDER BY vat_rate`, invoiceID)
	if err != nil {
		return nil, fmt.Errorf("read invoice vat: %w", err)
	}
	defer rows.Close()
	result := make([]VATSummary, 0)
	for rows.Next() {
		var group VATSummary
		if err = rows.Scan(&group.Rate, &group.TaxableBaseExactCents, &group.TaxableBaseCents, &group.VATCents); err != nil {
			return nil, fmt.Errorf("scan invoice vat: %w", err)
		}
		result = append(result, group)
	}
	return result, rows.Err()
}

func (reader *Reader) packaging(ctx context.Context, invoiceID int64) ([]InvoicePackagingLine, error) {
	rows, err := reader.db.Query(ctx, `SELECT packaging_type_id,name_snapshot,unit_value_cents_snapshot,
sort_order_snapshot,delivered_quantity,returned_quantity
FROM invoice_packaging_lines WHERE invoice_id=$1 ORDER BY sort_order_snapshot,packaging_type_id`, invoiceID)
	if err != nil {
		return nil, fmt.Errorf("read invoice packaging: %w", err)
	}
	defer rows.Close()
	result := make([]InvoicePackagingLine, 0)
	for rows.Next() {
		var line InvoicePackagingLine
		if err = rows.Scan(&line.PackagingTypeID, &line.Name, &line.UnitValueCents, &line.SortOrder,
			&line.DeliveredQuantity, &line.ReturnedQuantity); err != nil {
			return nil, fmt.Errorf("scan invoice packaging: %w", err)
		}
		result = append(result, line)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invoice packaging: %w", err)
	}
	if err = validatePackagingLines(result); err != nil {
		return nil, err
	}
	return result, nil
}
