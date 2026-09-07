package products

import (
	"context"
	"time"

	"foodshop/api/internal/stock"
)

const adminListWhere = `
WHERE ($1 = '' OR LOWER(p.reference) LIKE '%' || LOWER($1) || '%' ESCAPE '\' OR LOWER(p.name) LIKE '%' || LOWER($1) || '%' ESCAPE '\')
  AND ($2::boolean IS NULL OR p.active = $2)
  AND ($3::bigint IS NULL OR p.category_id = $3)
  AND ($4::bigint IS NULL OR p.subcategory_id = $4)`

const adminListCountSQL = `SELECT COUNT(*) FROM products p ` + adminListWhere

const adminListSQL = `SELECT p.id,p.reference,p.name,p.detail,p.category_id,c.name,c.active,
 p.subcategory_id,sc.name,sc.active,p.price_cents,tc.id,tc.rate::text,p.unit,p.origin,
 s.quantity::text,p.minimum_stock::text,p.active,
 (` + stock.ActiveCriticalPredicateSQL + `),p.image_path IS NOT NULL,
 pp.id IS NOT NULL,
 CASE WHEN pp.id IS NULL THEN 'NONE' WHEN NOT pp.active THEN 'INACTIVE'
      WHEN pp.ends_at IS NOT NULL AND pp.ends_at <= $5 THEN 'EXPIRED'
      WHEN pp.starts_at IS NOT NULL AND pp.starts_at > $5 THEN 'SCHEDULED' ELSE 'EFFECTIVE' END,
 p.updated_at
FROM products p
JOIN categories c ON c.id=p.category_id
JOIN subcategories sc ON sc.id=p.subcategory_id
JOIN tax_categories tc ON tc.id=p.tax_category_id
LEFT JOIN stocks s ON s.product_id=p.id
LEFT JOIN product_promotions pp ON pp.product_id=p.id ` + adminListWhere + `
ORDER BY LOWER(p.name),p.id OFFSET $6 LIMIT $7`

func (r *Repository) ListAdmin(ctx context.Context, input AdminListInput, now time.Time) (AdminProductPage, error) {
	search := escapeLikePattern(input.Search)
	args := []any{search, input.Active, input.CategoryID, input.SubcategoryID}
	var result AdminProductPage
	if err := r.db.QueryRow(ctx, adminListCountSQL, args...).Scan(&result.Total); err != nil {
		return AdminProductPage{}, repositoryError("admin products count", err)
	}
	rows, err := r.db.Query(ctx, adminListSQL, search, input.Active, input.CategoryID, input.SubcategoryID, now, (input.Page-1)*input.Limit, input.Limit)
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

func (r *Repository) ListAdminTaxonomy(ctx context.Context) (AdminTaxonomy, error) {
	result := AdminTaxonomy{Categories: []AdminTaxonomyCategory{}, Subcategories: []AdminTaxonomySubcategory{}}
	rows, err := r.db.Query(ctx, `SELECT id,name,active FROM categories ORDER BY LOWER(name),id`)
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
	rows, err = r.db.Query(ctx, `SELECT id,category_id,name,active FROM subcategories ORDER BY LOWER(name),id`)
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
