package products

import (
	"context"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

// AdminProductCounterDB est la frontière SQL minimale du compteur partagé par
// la liste Products et la synthèse opérationnelle Admin.
type AdminProductCounterDB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

const adminListWhere = `
WHERE publication.customer_type = $1
  AND ($2 = '' OR LOWER(p.reference) LIKE '%' || LOWER($2) || '%' ESCAPE '\' OR LOWER(p.name) LIKE '%' || LOWER($2) || '%' ESCAPE '\')
  AND ($3::boolean IS NULL OR publication.active = $3)
  AND ($4::bigint IS NULL OR publication.category_id = $4)
  AND ($5::bigint IS NULL OR publication.subcategory_id = $5)`

const adminListCountSQL = `SELECT COUNT(*) FROM products p
JOIN catalog_product_publications publication ON publication.product_id=p.id ` + adminListWhere

const adminListSQL = `SELECT p.id,p.reference,p.name,p.detail,publication.category_id,c.name,c.active,
 publication.subcategory_id,sc.name,sc.active,publication.price_cents,tc.id,tc.rate::text,p.unit,p.origin,
 s.quantity::text,p.minimum_stock::text,publication.active,
 (publication.active=TRUE AND (s.product_id IS NULL OR s.quantity <= p.minimum_stock)),p.image_path IS NOT NULL,
 promotion.id IS NOT NULL,
 CASE WHEN promotion.id IS NULL THEN 'NONE' WHEN NOT promotion.active THEN 'INACTIVE'
      WHEN promotion.ends_at IS NOT NULL AND promotion.ends_at <= $6 THEN 'EXPIRED'
      WHEN promotion.starts_at IS NOT NULL AND promotion.starts_at > $6 THEN 'SCHEDULED' ELSE 'EFFECTIVE' END,
 p.updated_at
FROM products p
JOIN catalog_product_publications publication ON publication.product_id=p.id
JOIN categories c ON c.id=publication.category_id AND c.customer_type=publication.customer_type
JOIN subcategories sc ON sc.id=publication.subcategory_id AND sc.customer_type=publication.customer_type
JOIN tax_categories tc ON tc.id=p.tax_category_id
LEFT JOIN stocks s ON s.product_id=p.id
LEFT JOIN catalog_product_promotions promotion ON promotion.publication_id=publication.id ` + adminListWhere + `
ORDER BY LOWER(p.name),p.id OFFSET $7 LIMIT $8`

// CountAdminProducts applique exactement les filtres de la page Products. En
// particulier, active désigne publication.active et jamais products.active.
func CountAdminProducts(ctx context.Context, db AdminProductCounterDB, input AdminListInput) (int64, error) {
	if input.Audience == "" {
		input.Audience = catalogaudience.Individual
	}
	search := escapeLikePattern(input.Search)
	var total int64
	if err := db.QueryRow(ctx, adminListCountSQL, input.Audience, search, input.Active, input.CategoryID, input.SubcategoryID).Scan(&total); err != nil {
		return 0, repositoryError("admin products count", err)
	}
	return total, nil
}

func (r *Repository) ListAdmin(ctx context.Context, input AdminListInput, now time.Time) (AdminProductPage, error) {
	if input.Audience == "" {
		input.Audience = catalogaudience.Individual
	}
	search := escapeLikePattern(input.Search)
	var result AdminProductPage
	var err error
	if result.Total, err = CountAdminProducts(ctx, r.db, input); err != nil {
		return AdminProductPage{}, err
	}
	rows, err := r.db.Query(ctx, adminListSQL, input.Audience, search, input.Active, input.CategoryID, input.SubcategoryID, now, (input.Page-1)*input.Limit, input.Limit)
	if err != nil {
		return AdminProductPage{}, repositoryError("admin products list", err)
	}
	defer rows.Close()
	result.Items = []AdminProductSummary{}
	for rows.Next() {
		var item AdminProductSummary
		if err := rows.Scan(&item.ID, &item.Reference, &item.Name, &item.Detail, &item.CategoryID, &item.CategoryName, &item.CategoryActive,
			&item.SubcategoryID, &item.SubcategoryName, &item.SubcategoryActive, &item.PriceCents, &item.TaxCategoryID, &item.TaxRate,
			&item.Unit, &item.Origin, &item.StockQuantity, &item.MinimumStock, &item.Active, &item.Critical, &item.ImageAvailable,
			&item.PromotionExists, &item.PromotionStatus, &item.UpdatedAt); err != nil {
			return AdminProductPage{}, repositoryError("admin products scan", err)
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return AdminProductPage{}, repositoryError("admin products rows", err)
	}
	return result, nil
}

func (r *Repository) ListAdminTaxonomy(ctx context.Context, audience catalogaudience.Audience) (AdminTaxonomy, error) {
	result := AdminTaxonomy{Categories: []AdminTaxonomyCategory{}, Subcategories: []AdminTaxonomySubcategory{}}
	rows, err := r.db.Query(ctx, `SELECT id,name,active FROM categories WHERE customer_type=$1 ORDER BY LOWER(name),id`, audience)
	if err != nil {
		return AdminTaxonomy{}, repositoryError("admin taxonomy categories", err)
	}
	for rows.Next() {
		var x AdminTaxonomyCategory
		if err := rows.Scan(&x.ID, &x.Name, &x.Active); err != nil {
			rows.Close()
			return AdminTaxonomy{}, repositoryError("admin taxonomy category scan", err)
		}
		result.Categories = append(result.Categories, x)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return AdminTaxonomy{}, repositoryError("admin taxonomy category rows", err)
	}
	rows.Close()
	rows, err = r.db.Query(ctx, `SELECT id,category_id,name,active FROM subcategories WHERE customer_type=$1 ORDER BY LOWER(name),id`, audience)
	if err != nil {
		return AdminTaxonomy{}, repositoryError("admin taxonomy subcategories", err)
	}
	defer rows.Close()
	for rows.Next() {
		var x AdminTaxonomySubcategory
		if err := rows.Scan(&x.ID, &x.CategoryID, &x.Name, &x.Active); err != nil {
			return AdminTaxonomy{}, repositoryError("admin taxonomy subcategory scan", err)
		}
		result.Subcategories = append(result.Subcategories, x)
	}
	if err := rows.Err(); err != nil {
		return AdminTaxonomy{}, repositoryError("admin taxonomy subcategory rows", err)
	}
	return result, nil
}
