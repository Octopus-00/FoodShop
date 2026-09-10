package catalog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/promotions"
	"github.com/jackc/pgx/v5"
)

var (
	ErrVisibleProductNotFound = errors.New("visible catalog product not found")
	ErrInvalidProductFilter   = errors.New("invalid catalog product filter")
)

// DB correspond aux primitives du pool pgx utilisées par ces lectures.
type DB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type Repository struct{ db DB }

func NewRepository(db DB) *Repository { return &Repository{db: db} }

const listCategoriesSQL = `SELECT
    c.id, c.name, sc.id, sc.name
FROM categories AS c
LEFT JOIN subcategories AS sc
    ON sc.category_id = c.id
   AND sc.customer_type = c.customer_type
   AND sc.active = TRUE
WHERE c.customer_type = $1
  AND c.active = TRUE
ORDER BY LOWER(c.name) ASC, c.id ASC,
         LOWER(sc.name) ASC NULLS LAST, sc.id ASC NULLS LAST;`

// ListCategories utilise un JOIN unique : une catégorie active sans enfant reste
// présente, puis le regroupement Go élimine la répétition produite par le JOIN.
func (r *Repository) ListCategories(ctx context.Context, audience catalogaudience.Audience) ([]Category, error) {
	rows, err := r.db.Query(ctx, listCategoriesSQL, audience)
	if err != nil {
		return nil, repositoryError("list categories", err)
	}
	defer rows.Close()

	categories := make([]Category, 0)
	for rows.Next() {
		var categoryID int64
		var categoryName string
		var subcategoryID *int64
		var subcategoryName *string
		if err := rows.Scan(&categoryID, &categoryName, &subcategoryID, &subcategoryName); err != nil {
			return nil, repositoryError("scan category", err)
		}
		if len(categories) == 0 || categories[len(categories)-1].ID != categoryID {
			categories = append(categories, Category{ID: categoryID, Name: categoryName, Subcategories: make([]Subcategory, 0)})
		}
		if subcategoryID != nil && subcategoryName != nil {
			last := &categories[len(categories)-1]
			last.Subcategories = append(last.Subcategories, Subcategory{ID: *subcategoryID, Name: *subcategoryName})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, repositoryError("iterate categories", err)
	}
	return categories, nil
}

const visibleProductWhere = `
WHERE publication.customer_type = $1
  AND publication.active = TRUE
  AND c.active = TRUE
  AND sc.active = TRUE
  AND ($2::bigint IS NULL OR publication.category_id = $2)
  AND ($3::bigint IS NULL OR publication.subcategory_id = $3)
  AND (
      $4 = ''
      OR LOWER(p.reference) LIKE LOWER($4) || '%' ESCAPE '\'
      OR LOWER(p.name) LIKE '%' || LOWER($4) || '%' ESCAPE '\'
      OR LOWER(COALESCE(p.detail, '')) LIKE '%' || LOWER($4) || '%' ESCAPE '\'
      OR LOWER(COALESCE(p.origin, '')) LIKE '%' || LOWER($4) || '%' ESCAPE '\'
  )`

const countProductsSQL = `SELECT COUNT(*)
FROM products AS p
JOIN catalog_product_publications AS publication ON publication.product_id = p.id
JOIN categories AS c ON c.id = publication.category_id
JOIN subcategories AS sc
  ON sc.id = publication.subcategory_id
 AND sc.category_id = publication.category_id
 AND sc.customer_type = publication.customer_type
` + visibleProductWhere + `;`

const listProductsSQL = `SELECT
    p.id, p.reference, p.name, p.detail, publication.category_id, publication.subcategory_id,
    publication.price_cents, p.unit::text, p.unit_quantity::text,
    p.unit_content_value::text, p.unit_content_unit::text,
    p.weight_kg::text, p.origin, tc.rate::text,
    COALESCE(st.quantity > 0, FALSE),
    pp.id, pp.promotional_price_cents, pp.starts_at, pp.ends_at, pp.active,
    pp.created_at, pp.updated_at
FROM products AS p
JOIN catalog_product_publications AS publication ON publication.product_id = p.id
JOIN categories AS c ON c.id = publication.category_id
JOIN subcategories AS sc
  ON sc.id = publication.subcategory_id
 AND sc.category_id = publication.category_id
 AND sc.customer_type = publication.customer_type
JOIN tax_categories AS tc ON tc.id = p.tax_category_id
LEFT JOIN stocks AS st ON st.product_id = p.id
LEFT JOIN catalog_product_promotions AS pp ON pp.publication_id = publication.id
` + visibleProductWhere + `
ORDER BY LOWER(p.name) ASC, p.id ASC
OFFSET $5 LIMIT $6;`

// ListProducts exécute un COUNT puis une lecture paginée. Sous concurrence, ces
// deux requêtes peuvent observer deux snapshots Read Committed légèrement
// différents ; cette tolérance est intentionnelle pour un compteur de catalogue.
func (r *Repository) ListProducts(ctx context.Context, audience catalogaudience.Audience, filter ProductFilter) (ProductPage, error) {
	offset, err := productOffset(filter.Page, filter.Limit)
	if err != nil {
		return ProductPage{}, err
	}
	query := escapeLikePattern(filter.Query)
	args := []any{audience, filter.CategoryID, filter.SubcategoryID, query}

	var total int64
	if err := r.db.QueryRow(ctx, countProductsSQL, args...).Scan(&total); err != nil {
		return ProductPage{}, repositoryError("count products", err)
	}
	rows, err := r.db.Query(ctx, listProductsSQL, audience, filter.CategoryID, filter.SubcategoryID, query, offset, filter.Limit)
	if err != nil {
		return ProductPage{}, repositoryError("list products", err)
	}
	defer rows.Close()

	items := make([]Product, 0)
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			return ProductPage{}, repositoryError("scan product", err)
		}
		items = append(items, product)
	}
	if err := rows.Err(); err != nil {
		return ProductPage{}, repositoryError("iterate products", err)
	}
	return ProductPage{Items: items, Total: total}, nil
}

// FindVisibleProductImagePath vérifie la même visibilité que la liste et ne lit
// aucun fichier. nil signifie que le futur Service image devra servir le fallback.
func (r *Repository) FindVisibleProductImagePath(ctx context.Context, audience catalogaudience.Audience, productID int64) (*string, error) {
	const query = `SELECT p.image_path
FROM products AS p
JOIN catalog_product_publications AS publication ON publication.product_id = p.id
JOIN categories AS c ON c.id = publication.category_id
JOIN subcategories AS sc
  ON sc.id = publication.subcategory_id
 AND sc.category_id = publication.category_id
 AND sc.customer_type = publication.customer_type
WHERE p.id = $1 AND publication.customer_type = $2
  AND publication.active = TRUE AND c.active = TRUE AND sc.active = TRUE;`
	var imagePath *string
	err := r.db.QueryRow(ctx, query, productID, audience).Scan(&imagePath)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrVisibleProductNotFound
	}
	if err != nil {
		return nil, repositoryError("find visible product image", err)
	}
	return imagePath, nil
}

type scanner interface{ Scan(...any) error }

func scanProduct(row scanner) (Product, error) {
	var product Product
	var taxRate string
	var promotionID *int64
	var promotionPrice *int32
	var promotionStarts, promotionEnds, promotionCreated, promotionUpdated *time.Time
	var promotionActive *bool
	if err := row.Scan(
		&product.ID, &product.Reference, &product.Name, &product.Detail,
		&product.CategoryID, &product.SubcategoryID, &product.PriceCents,
		&product.Unit, &product.UnitQuantity, &product.UnitContentValue,
		&product.UnitContentUnit, &product.WeightKg, &product.Origin, &taxRate,
		&product.HasPositiveStock, &promotionID, &promotionPrice,
		&promotionStarts, &promotionEnds, &promotionActive,
		&promotionCreated, &promotionUpdated,
	); err != nil {
		return Product{}, err
	}
	rate, err := orders.ParseVATRate(taxRate)
	if err != nil {
		return Product{}, fmt.Errorf("invalid persisted VAT rate: %w", err)
	}
	product.TaxRate = rate
	if promotionID != nil {
		if promotionPrice == nil || promotionActive == nil || promotionCreated == nil || promotionUpdated == nil {
			return Product{}, errors.New("incomplete persisted promotion")
		}
		product.Promotion = &promotions.Promotion{
			ID: *promotionID, ProductID: product.ID,
			PromotionalPriceCents: *promotionPrice,
			StartsAt:              promotionStarts, EndsAt: promotionEnds, Active: *promotionActive,
			CreatedAt: *promotionCreated, UpdatedAt: *promotionUpdated,
		}
	}
	return product, nil
}

func escapeLikePattern(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func productOffset(page, limit int) (int64, error) {
	if page < 1 || limit < 1 || limit > 100 {
		return 0, ErrInvalidProductFilter
	}
	p, l := int64(page-1), int64(limit)
	if p > math.MaxInt64/l {
		return 0, ErrInvalidProductFilter
	}
	return p * l, nil
}

type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database operation failed" }
func (e databaseCause) Unwrap() error { return e.cause }

func repositoryError(operation string, cause error) error {
	return fmt.Errorf("catalog: %s: %w", operation, databaseCause{cause: cause})
}
