package orders

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/promotions"
	"github.com/jackc/pgx/v5"
)

// ProductNotFoundError conserve l'identifiant absent tout en restant
// reconnaissable comme ErrProductNotFound avec errors.Is.
type ProductNotFoundError struct{ ProductID int64 }

func (failure ProductNotFoundError) Error() string { return "order product not found" }
func (failure ProductNotFoundError) Unwrap() error { return ErrProductNotFound }

// StockNotFoundError distingue une ligne Stock absente d'une quantité zéro.
type StockNotFoundError struct{ ProductID int64 }

func (failure StockNotFoundError) Error() string { return "order stock not found" }
func (failure StockNotFoundError) Unwrap() error { return ErrStockNotFound }

const lockCatalogProductSQL = `
SELECT product.id, product.tax_category_id
FROM products AS product
JOIN catalog_product_publications AS publication ON publication.product_id = product.id
WHERE product.id = $1 AND publication.customer_type = $2
FOR UPDATE;`

const lockTaxCategorySQL = `
SELECT id
FROM tax_categories
WHERE id = $1
FOR SHARE;`

const loadLockedProductSQL = `
SELECT product.id, product.reference, product.name, product.detail,
       product.origin, product.unit::text, product.weight_kg::text,
       publication.active, publication.price_cents,
       product.tax_category_id, tax.rate::text, tax.active
FROM products AS product
JOIN catalog_product_publications AS publication ON publication.product_id = product.id
JOIN tax_categories AS tax ON tax.id = product.tax_category_id
WHERE product.id = $1 AND publication.customer_type = $2;`

const lockProductPromotionSQL = `
SELECT promotion.id, publication.product_id, promotion.promotional_price_cents,
       promotion.minimum_quantity, promotion.starts_at, promotion.ends_at, promotion.active,
       promotion.created_at, promotion.updated_at
FROM catalog_product_promotions AS promotion
JOIN catalog_product_publications AS publication ON publication.id = promotion.publication_id
WHERE publication.product_id = $1 AND publication.customer_type = $2
FOR SHARE;`

const lockStockSQL = `
SELECT product_id, quantity::text
FROM stocks
WHERE product_id = $1
FOR UPDATE;`

// LockProducts déduplique et trie les IDs. Tous les Products sont verrouillés
// avant les Tax Categories et Promotions afin de conserver un ordre global fixe.
func (store *TransactionStore) LockProducts(
	ctx context.Context,
	audience catalogaudience.Audience,
	productIDs []int64,
) ([]LockedProduct, error) {
	ids := sortedUniqueIDs(productIDs)
	taxIDs := make([]int64, 0, len(ids))
	seenTax := make(map[int64]struct{}, len(ids))
	for _, productID := range ids {
		var lockedID, taxID int64
		err := store.db.QueryRow(ctx, lockCatalogProductSQL, productID, audience).Scan(&lockedID, &taxID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ProductNotFoundError{ProductID: productID}
		}
		if err != nil {
			return nil, newCatalogRepositoryFailure("lock product", err)
		}
		if _, present := seenTax[taxID]; !present {
			seenTax[taxID] = struct{}{}
			taxIDs = append(taxIDs, taxID)
		}
	}

	sort.Slice(taxIDs, func(i, j int) bool { return taxIDs[i] < taxIDs[j] })
	for _, taxID := range taxIDs {
		var lockedID int64
		err := store.db.QueryRow(ctx, lockTaxCategorySQL, taxID).Scan(&lockedID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newCatalogRepositoryFailure("lock tax category", errInconsistentProductTaxCategory)
		}
		if err != nil {
			return nil, newCatalogRepositoryFailure("lock tax category", err)
		}
	}

	products := make([]LockedProduct, 0, len(ids))
	for _, productID := range ids {
		product, err := scanLockedProduct(store.db.QueryRow(ctx, loadLockedProductSQL, productID, audience))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newCatalogRepositoryFailure("load locked product", errInconsistentProductTaxCategory)
		}
		if err != nil {
			return nil, newCatalogRepositoryFailure("load locked product", err)
		}

		promotion, err := scanLockedPromotion(store.db.QueryRow(ctx, lockProductPromotionSQL, productID, audience))
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			product.Promotion = nil
		case err != nil:
			return nil, newCatalogRepositoryFailure("lock product promotion", err)
		default:
			product.Promotion = &promotion
		}
		products = append(products, product)
	}
	return products, nil
}

// LockStocks verrouille les lignes existantes dans l'ordre croissant des IDs.
// L'absence est une erreur distincte ; elle n'est jamais convertie en stock zéro.
func (store *TransactionStore) LockStocks(
	ctx context.Context,
	productIDs []int64,
) ([]LockedStock, error) {
	ids := sortedUniqueIDs(productIDs)
	stocks := make([]LockedStock, 0, len(ids))
	for _, productID := range ids {
		var lockedProductID int64
		var quantityText string
		err := store.db.QueryRow(ctx, lockStockSQL, productID).Scan(&lockedProductID, &quantityText)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, StockNotFoundError{ProductID: productID}
		}
		if err != nil {
			return nil, newCatalogRepositoryFailure("lock stock", err)
		}
		quantity, err := parseStockMilliUnits(quantityText)
		if err != nil {
			return nil, newCatalogRepositoryFailure("parse stock quantity", err)
		}
		stocks = append(stocks, LockedStock{ProductID: lockedProductID, Available: quantity})
	}
	return stocks, nil
}

func sortedUniqueIDs(input []int64) []int64 {
	seen := make(map[int64]struct{}, len(input))
	result := make([]int64, 0, len(input))
	for _, id := range input {
		if _, present := seen[id]; present {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

// parseStockMilliUnits réutilise ParseQuantity pour toute valeur positive et
// ajoute seulement le zéro autorisé par stocks, sans float ni arrondi.
func parseStockMilliUnits(value string) (StockMilliUnits, error) {
	quantity, err := ParseQuantity(value)
	if err == nil {
		return StockMilliUnits(quantity.milliUnits), nil
	}
	if errors.Is(err, ErrNonPositiveQuantity) && isExactZeroQuantity(value) {
		return 0, nil
	}
	return 0, err
}

func isExactZeroQuantity(value string) bool {
	if value == "" || strings.TrimSpace(value) != value || strings.HasPrefix(value, "-") {
		return false
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" || (len(parts) == 2 && (parts[1] == "" || len(parts[1]) > 3)) {
		return false
	}
	for _, part := range parts {
		for _, character := range part {
			if character != '0' {
				return false
			}
		}
	}
	return true
}

func scanLockedProduct(row pgx.Row) (LockedProduct, error) {
	var product LockedProduct
	var normalPrice int32
	var vatRateText string
	err := row.Scan(
		&product.ID, &product.Reference, &product.Name, &product.Detail,
		&product.Origin, &product.Unit, &product.WeightKG, &product.Active, &normalPrice,
		&product.TaxCategoryID, &vatRateText, &product.TaxCategoryActive,
	)
	if err != nil {
		return LockedProduct{}, err
	}
	product.NormalPrice = UnitPriceCents(normalPrice)
	product.VATRate, err = ParseVATRate(vatRateText)
	return product, err
}

func scanLockedPromotion(row pgx.Row) (promotions.Promotion, error) {
	var promotion promotions.Promotion
	err := row.Scan(
		&promotion.ID, &promotion.ProductID, &promotion.PromotionalPriceCents,
		&promotion.MinimumQuantity, &promotion.StartsAt, &promotion.EndsAt, &promotion.Active,
		&promotion.CreatedAt, &promotion.UpdatedAt,
	)
	return promotion, err
}

var errInconsistentProductTaxCategory = errors.New("inconsistent product tax category")

type catalogRepositoryFailure struct {
	operation string
	cause     error
}

func (failure catalogRepositoryFailure) Error() string {
	return fmt.Sprintf("orders catalog repository: %s failed", failure.operation)
}

func (failure catalogRepositoryFailure) Unwrap() error { return failure.cause }

func newCatalogRepositoryFailure(operation string, cause error) error {
	return catalogRepositoryFailure{operation: operation, cause: cause}
}
