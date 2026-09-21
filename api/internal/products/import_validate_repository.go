package products

import (
	"context"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

const importProductsSQL = `SELECT id,reference,updated_at,name,detail,unit::text,
trim_scale(unit_quantity)::text,trim_scale(unit_content_value)::text,
unit_content_unit::text,trim_scale(weight_kg)::text,origin,tax_category_id,
trim_scale(minimum_stock)::text
FROM products WHERE id=ANY($1::bigint[]) ORDER BY id`

const importPublicationsSQL = `SELECT product_id,customer_type::text,category_id,
subcategory_id,price_cents,active
FROM catalog_product_publications
WHERE product_id=ANY($1::bigint[])
ORDER BY product_id,CASE customer_type WHEN 'INDIVIDUAL' THEN 0 WHEN 'COMPANY' THEN 1 ELSE 2 END`

const importTaxCategoriesSQL = `SELECT id,active FROM tax_categories ORDER BY id`

const importTaxonomySQL = `SELECT category.customer_type::text,category.id,subcategory.id,
category.active AND subcategory.active
FROM categories category
JOIN subcategories subcategory ON subcategory.category_id=category.id
AND subcategory.customer_type=category.customer_type
ORDER BY category.customer_type,category.id,subcategory.id`

const importPromotionPricesSQL = `SELECT publication.product_id,publication.customer_type::text,
promotion.promotional_price_cents
FROM catalog_product_promotions promotion
JOIN catalog_product_publications publication ON publication.id=promotion.publication_id
WHERE publication.product_id=ANY($1::bigint[])
UNION ALL
SELECT promotion.product_id,'INDIVIDUAL',promotion.promotional_price_cents
FROM product_promotions promotion
WHERE promotion.product_id=ANY($1::bigint[])`

// LoadProductImportSnapshot effectue cinq lectures bulk dans un snapshot unique.
// Aucun verrou d'écriture ni aucune primitive Exec ne participe au dry-run.
func (r *Repository) LoadProductImportSnapshot(ctx context.Context, ids []int64) (productImportSnapshot, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return productImportSnapshot{}, repositoryError("import validate begin", err)
	}
	defer tx.Rollback(ctx)
	snapshot, err := loadProductImportSnapshot(ctx, tx, ids)
	if err != nil {
		return productImportSnapshot{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return productImportSnapshot{}, repositoryError("import validate commit", err)
	}
	return snapshot, nil
}

func loadProductImportSnapshot(ctx context.Context, db productDBTX, ids []int64) (productImportSnapshot, error) {
	snapshot := productImportSnapshot{
		Products: make(map[int64]productImportCurrent), TaxCategories: make(map[int64]bool),
		Taxonomy: make(map[productImportTaxonomyKey]bool), PromotionPrices: make(map[productImportPublicationKey]int32),
	}
	if err := loadImportProducts(ctx, db, ids, &snapshot); err != nil {
		return productImportSnapshot{}, err
	}
	if err := loadImportPublications(ctx, db, ids, &snapshot); err != nil {
		return productImportSnapshot{}, err
	}
	if err := loadImportTaxCategories(ctx, db, &snapshot); err != nil {
		return productImportSnapshot{}, err
	}
	if err := loadImportTaxonomy(ctx, db, &snapshot); err != nil {
		return productImportSnapshot{}, err
	}
	if err := loadImportPromotionPrices(ctx, db, ids, &snapshot); err != nil {
		return productImportSnapshot{}, err
	}
	return snapshot, nil
}

func loadImportProducts(ctx context.Context, tx productDBTX, ids []int64, snapshot *productImportSnapshot) error {
	rows, err := tx.Query(ctx, importProductsSQL, ids)
	if err != nil {
		return repositoryError("import validate products", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item productImportCurrent
		if err = rows.Scan(&item.ID, &item.Reference, &item.UpdatedAt, &item.Name, &item.Detail, &item.Unit,
			&item.UnitQuantity, &item.UnitContentValue, &item.UnitContentUnit, &item.WeightKg, &item.Origin,
			&item.TaxCategoryID, &item.MinimumStock); err != nil {
			return repositoryError("import validate product scan", err)
		}
		item.Publications = make(map[catalogaudience.Audience]ProductImportPublication)
		snapshot.Products[item.ID] = item
	}
	if err = rows.Err(); err != nil {
		return repositoryError("import validate product rows", err)
	}
	return nil
}

func loadImportPublications(ctx context.Context, tx productDBTX, ids []int64, snapshot *productImportSnapshot) error {
	rows, err := tx.Query(ctx, importPublicationsSQL, ids)
	if err != nil {
		return repositoryError("import validate publications", err)
	}
	defer rows.Close()
	for rows.Next() {
		var productID int64
		var item ProductImportPublication
		if err = rows.Scan(&productID, &item.Audience, &item.CategoryID, &item.SubcategoryID, &item.PriceCents, &item.Active); err != nil {
			return repositoryError("import validate publication scan", err)
		}
		product, exists := snapshot.Products[productID]
		if !exists || !catalogaudience.Valid(item.Audience) {
			return repositoryError("import validate publication consistency", pgx.ErrNoRows)
		}
		product.Publications[item.Audience] = item
		snapshot.Products[productID] = product
	}
	if err = rows.Err(); err != nil {
		return repositoryError("import validate publication rows", err)
	}
	return nil
}

func loadImportTaxCategories(ctx context.Context, tx productDBTX, snapshot *productImportSnapshot) error {
	rows, err := tx.Query(ctx, importTaxCategoriesSQL)
	if err != nil {
		return repositoryError("import validate tax categories", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var active bool
		if err = rows.Scan(&id, &active); err != nil {
			return repositoryError("import validate tax category scan", err)
		}
		snapshot.TaxCategories[id] = active
	}
	if err = rows.Err(); err != nil {
		return repositoryError("import validate tax category rows", err)
	}
	return nil
}

func loadImportTaxonomy(ctx context.Context, tx productDBTX, snapshot *productImportSnapshot) error {
	rows, err := tx.Query(ctx, importTaxonomySQL)
	if err != nil {
		return repositoryError("import validate taxonomy", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key productImportTaxonomyKey
		var active bool
		if err = rows.Scan(&key.Audience, &key.CategoryID, &key.SubcategoryID, &active); err != nil {
			return repositoryError("import validate taxonomy scan", err)
		}
		if !catalogaudience.Valid(key.Audience) {
			return repositoryError("import validate taxonomy consistency", pgx.ErrNoRows)
		}
		snapshot.Taxonomy[key] = active
	}
	if err = rows.Err(); err != nil {
		return repositoryError("import validate taxonomy rows", err)
	}
	return nil
}

func loadImportPromotionPrices(ctx context.Context, tx productDBTX, ids []int64, snapshot *productImportSnapshot) error {
	rows, err := tx.Query(ctx, importPromotionPricesSQL, ids)
	if err != nil {
		return repositoryError("import validate promotions", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key productImportPublicationKey
		var price int32
		if err = rows.Scan(&key.ProductID, &key.Audience, &price); err != nil {
			return repositoryError("import validate promotion scan", err)
		}
		if !catalogaudience.Valid(key.Audience) {
			return repositoryError("import validate promotion consistency", pgx.ErrNoRows)
		}
		if current, exists := snapshot.PromotionPrices[key]; !exists || price > current {
			snapshot.PromotionPrices[key] = price
		}
	}
	if err = rows.Err(); err != nil {
		return repositoryError("import validate promotion rows", err)
	}
	return nil
}
