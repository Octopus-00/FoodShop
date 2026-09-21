package products

import (
	"context"
	"sort"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

const lockImportProductsSQL = `SELECT id FROM products
WHERE id=ANY($1::bigint[])
ORDER BY id ASC
FOR UPDATE`

const lockImportPublicationsSQL = `SELECT product_id,customer_type::text
FROM catalog_product_publications
WHERE product_id=ANY($1::bigint[])
ORDER BY product_id ASC,
CASE customer_type WHEN 'INDIVIDUAL' THEN 0 WHEN 'COMPANY' THEN 1 ELSE 2 END
FOR UPDATE`

const applyImportProductSQL = `UPDATE products SET
name=$2,detail=$3,unit=$4,unit_quantity=$5,unit_content_value=$6,
unit_content_unit=$7,weight_kg=$8,origin=$9,tax_category_id=$10,minimum_stock=$11,
updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE id=$1
RETURNING updated_at`

const applyImportPublicationSQL = `UPDATE catalog_product_publications SET
category_id=$3,subcategory_id=$4,price_cents=$5,active=$6,updated_at=$7
WHERE product_id=$1 AND customer_type=$2`

// ApplyProductImport utilise READ COMMITTED avec tous les verrous Product pris
// avant le snapshot. Une transaction concurrente qui attend un Product relit
// ainsi son état committé après le verrou, ce qui transforme un conflit en plan
// stale déterministe au lieu de conserver un snapshot antérieur à l'attente.
func (r *Repository) ApplyProductImport(ctx context.Context, document ProductImportDocument) (ProductImportPlan, error) {
	ids := sortedUniqueProductImportIDs(document.Products)
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadWrite})
	if err != nil {
		return ProductImportPlan{}, repositoryError("import products begin", err)
	}
	defer tx.Rollback(ctx)

	if err = lockImportProducts(ctx, tx, ids); err != nil {
		return ProductImportPlan{}, err
	}
	if err = lockImportPublications(ctx, tx, ids); err != nil {
		return ProductImportPlan{}, err
	}
	snapshot, err := loadProductImportSnapshot(ctx, tx, ids)
	if err != nil {
		return ProductImportPlan{}, err
	}
	plan := buildProductImportPlan(document, snapshot)
	if !plan.Valid {
		return plan, nil
	}

	desiredByID := make(map[int64]ProductImportProduct, len(document.Products))
	for _, desired := range document.Products {
		desiredByID[desired.ID] = desired
	}
	changedReferences := make(map[string]struct{}, len(plan.Changes))
	for _, change := range plan.Changes {
		changedReferences[change.Reference] = struct{}{}
	}
	for _, id := range ids {
		if _, exists := changedReferences[desiredByID[id].Reference]; !exists {
			continue
		}
		if err = applyImportedProduct(ctx, tx, desiredByID[id], snapshot.Products[id]); err != nil {
			return ProductImportPlan{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return ProductImportPlan{}, repositoryError("import products commit", err)
	}
	return plan, nil
}

func sortedUniqueProductImportIDs(products []ProductImportProduct) []int64 {
	seen := make(map[int64]struct{}, len(products))
	ids := make([]int64, 0, len(products))
	for _, product := range products {
		if _, exists := seen[product.ID]; exists {
			continue
		}
		seen[product.ID] = struct{}{}
		ids = append(ids, product.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func lockImportProducts(ctx context.Context, tx pgx.Tx, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, lockImportProductsSQL, ids)
	if err != nil {
		return repositoryError("import products lock products", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return repositoryError("import products lock product scan", err)
		}
	}
	if err = rows.Err(); err != nil {
		return repositoryError("import products lock product rows", err)
	}
	return nil
}

func lockImportPublications(ctx context.Context, tx pgx.Tx, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, lockImportPublicationsSQL, ids)
	if err != nil {
		return repositoryError("import products lock publications", err)
	}
	defer rows.Close()
	for rows.Next() {
		var productID int64
		var audience catalogaudience.Audience
		if err = rows.Scan(&productID, &audience); err != nil {
			return repositoryError("import products lock publication scan", err)
		}
	}
	if err = rows.Err(); err != nil {
		return repositoryError("import products lock publication rows", err)
	}
	return nil
}

func applyImportedProduct(ctx context.Context, tx pgx.Tx, desired ProductImportProduct, current productImportCurrent) error {
	normalized, err := normalizeImportedProduct(desired)
	if err != nil {
		return repositoryError("import products normalized plan", err)
	}
	var changedAt time.Time
	if err = tx.QueryRow(ctx, applyImportProductSQL, desired.ID, normalized.Name, normalized.Detail,
		normalized.Unit, normalized.UnitQuantity, normalized.UnitContentValue, normalized.UnitContentUnit,
		normalized.WeightKg, normalized.Origin, normalized.TaxCategoryID, normalized.MinimumStock).Scan(&changedAt); err != nil {
		return mapWriteError("import products apply core", err)
	}

	publications := append([]ProductImportPublication(nil), desired.Publications...)
	sort.Slice(publications, func(i, j int) bool {
		return audienceOrder(publications[i].Audience) < audienceOrder(publications[j].Audience)
	})
	for _, publication := range publications {
		if publication == current.Publications[publication.Audience] {
			continue
		}
		if _, err = tx.Exec(ctx, applyImportPublicationSQL, desired.ID, publication.Audience,
			publication.CategoryID, publication.SubcategoryID, publication.PriceCents, publication.Active, changedAt); err != nil {
			return mapPublicationWriteError("import products apply publication", err)
		}
	}
	return nil
}

func normalizeImportedProduct(desired ProductImportProduct) (UpdateParams, error) {
	publication := ProductImportPublication{Audience: catalogaudience.Individual, CategoryID: 1, SubcategoryID: 1, PriceCents: 1}
	if len(desired.Publications) > 0 {
		publication = desired.Publications[0]
	}
	return normalizeProductMutation(productMutationFromFields(publication.Audience, desired.Name, desired.Detail,
		publication.CategoryID, publication.SubcategoryID, publication.PriceCents, desired.Unit, desired.UnitQuantity,
		desired.UnitContentValue, desired.UnitContentUnit, desired.WeightKg, desired.Origin, desired.TaxCategoryID,
		desired.MinimumStock, publication.Active))
}

func audienceOrder(audience catalogaudience.Audience) int {
	if audience == catalogaudience.Individual {
		return 0
	}
	return 1
}
