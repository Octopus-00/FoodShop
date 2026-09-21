package products

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

type storedProductImportV2Result struct {
	Summary    productImportSummaryV2           `json:"summary"`
	Operations []storedProductImportV2Operation `json:"operations"`
}

type storedProductImportV2Operation struct {
	DocumentIndex int      `json:"document_index"`
	Operation     string   `json:"operation"`
	ID            string   `json:"id"`
	Reference     string   `json:"reference"`
	Fields        []string `json:"fields,omitempty"`
}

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

// ApplyProductImportV2 possède l'unique frontière transactionnelle du PUT V2.
// Le verrou d'idempotence, la revalidation, toutes les mutations et le résultat
// durable sont ainsi commités ou rollbackés ensemble.
func (r *Repository) ApplyProductImportV2(ctx context.Context, command ProductImportV2Command) (ProductImportPlan, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadWrite})
	if err != nil {
		return ProductImportPlan{}, repositoryError("import products V2 begin", err)
	}
	defer tx.Rollback(ctx)

	if err = lockProductImportExecution(ctx, tx, command.AdminUserID, command.IdempotencyKey); err != nil {
		return ProductImportPlan{}, err
	}
	lookup, err := getProductImportExecution(ctx, tx, command.AdminUserID, command.IdempotencyKey, command.RequestSHA256)
	if err != nil {
		return ProductImportPlan{}, err
	}
	switch lookup.Decision {
	case productImportExecutionConflict:
		return ProductImportPlan{}, ErrProductImportIdempotencyConflict
	case productImportExecutionReplay:
		if lookup.Execution.SchemaVersion != 2 {
			return ProductImportPlan{}, repositoryError("import products V2 replay schema", errInvalidProductImportExecution)
		}
		plan, replayErr := replayProductImportV2(command.Document, lookup.Execution.ResultJSON)
		if replayErr != nil {
			return ProductImportPlan{}, replayErr
		}
		if err = tx.Commit(ctx); err != nil {
			return ProductImportPlan{}, repositoryError("import products V2 replay commit", err)
		}
		return plan, nil
	}

	ids := sortedUniqueProductImportV2UpdateIDs(command.Document.Products)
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
	plan := buildProductImportPlan(command.Document, snapshot)
	if !plan.Valid {
		return plan, nil
	}

	if err = applyProductImportV2Updates(ctx, tx, command.Document, snapshot, plan, ids); err != nil {
		return ProductImportPlan{}, err
	}
	created := make(map[int]AdminProduct, plan.Summary.Created)
	for index, desired := range command.Document.Products {
		if desired.Operation != productImportOperationCreate {
			continue
		}
		product, createErr := createImportedProductV2(ctx, tx, desired, command.AdminUserID)
		if createErr != nil {
			return ProductImportPlan{}, createErr
		}
		created[index] = product
	}
	completeProductImportV2CreateOperations(&plan, command.Document, created)
	resultJSON, err := marshalProductImportV2Result(command.Document, plan)
	if err != nil {
		return ProductImportPlan{}, err
	}
	if _, err = insertProductImportExecution(ctx, tx, productImportExecution{
		AdminUserID: command.AdminUserID, IdempotencyKey: command.IdempotencyKey, RequestSHA256: command.RequestSHA256,
		SchemaVersion: 2, ResultJSON: resultJSON,
	}); err != nil {
		return ProductImportPlan{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ProductImportPlan{}, repositoryError("import products V2 commit", err)
	}
	return plan, nil
}

func sortedUniqueProductImportV2UpdateIDs(products []ProductImportProduct) []int64 {
	updates := make([]ProductImportProduct, 0, len(products))
	for _, product := range products {
		if product.Operation == productImportOperationUpdate {
			updates = append(updates, product)
		}
	}
	return sortedUniqueProductImportIDs(updates)
}

func applyProductImportV2Updates(ctx context.Context, tx pgx.Tx, document ProductImportDocument, snapshot productImportSnapshot, plan ProductImportPlan, ids []int64) error {
	desiredByID := make(map[int64]ProductImportProduct, len(ids))
	for _, desired := range document.Products {
		if desired.Operation == productImportOperationUpdate {
			desiredByID[desired.ID] = desired
		}
	}
	changed := make(map[int64]struct{}, plan.Summary.Updated)
	for _, operation := range plan.Operations {
		if operation.Operation != productImportOperationUpdate {
			continue
		}
		id, ok := parseProductID(operation.ID)
		if !ok {
			return repositoryError("import products V2 update plan", errInvalidProductImportExecution)
		}
		changed[id] = struct{}{}
	}
	for _, id := range ids {
		if _, exists := changed[id]; !exists {
			continue
		}
		if err := applyImportedProduct(ctx, tx, desiredByID[id], snapshot.Products[id]); err != nil {
			return err
		}
	}
	return nil
}

func createImportedProductV2(ctx context.Context, tx pgx.Tx, desired ProductImportProduct, adminUserID int64) (AdminProduct, error) {
	publications := append([]ProductImportPublication(nil), desired.Publications...)
	sort.Slice(publications, func(i, j int) bool {
		return audienceOrder(publications[i].Audience) < audienceOrder(publications[j].Audience)
	})
	desired.Publications = publications
	normalized, err := normalizeImportedProduct(desired)
	if err != nil {
		return AdminProduct{}, repositoryError("import products V2 normalize create", err)
	}
	createdBy := adminUserID
	params := CreateParams{
		Name: normalized.Name, Detail: normalized.Detail, CategoryID: normalized.CategoryID, SubcategoryID: normalized.SubcategoryID,
		PriceCents: normalized.PriceCents, Unit: normalized.Unit, UnitQuantity: normalized.UnitQuantity,
		UnitContentValue: normalized.UnitContentValue, UnitContentUnit: normalized.UnitContentUnit, WeightKg: normalized.WeightKg,
		Origin: normalized.Origin, TaxCategoryID: normalized.TaxCategoryID, MinimumStock: normalized.MinimumStock,
		Active: normalized.Active, InitialStock: "0", CreatedBy: &createdBy,
	}
	created, err := createAdminForAudience(ctx, tx, publications[0].Audience, params)
	if err != nil {
		return AdminProduct{}, err
	}
	for _, publication := range publications[1:] {
		if _, err = tx.Exec(ctx, `INSERT INTO catalog_product_publications
            (product_id,customer_type,category_id,subcategory_id,price_cents,active,created_at,updated_at)
            VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, created.ID, publication.Audience, publication.CategoryID,
			publication.SubcategoryID, publication.PriceCents, publication.Active, created.CreatedAt, created.UpdatedAt); err != nil {
			return AdminProduct{}, mapPublicationWriteError("import products V2 publish create", err)
		}
	}
	return created, nil
}

func completeProductImportV2CreateOperations(plan *ProductImportPlan, document ProductImportDocument, created map[int]AdminProduct) {
	byImportID := make(map[string]AdminProduct, len(created))
	for index, product := range created {
		byImportID[document.Products[index].ImportID] = product
	}
	for index := range plan.Operations {
		if plan.Operations[index].Operation != productImportOperationCreate {
			continue
		}
		product := byImportID[plan.Operations[index].ImportID]
		plan.Operations[index].ID = formatProductID(product.ID)
		plan.Operations[index].Reference = product.Reference
	}
}

func marshalProductImportV2Result(document ProductImportDocument, plan ProductImportPlan) (json.RawMessage, error) {
	stored := storedProductImportV2Result{
		Summary:    productImportSummaryV2{Total: plan.Summary.Total, Created: plan.Summary.Created, Updated: plan.Summary.Updated, Unchanged: plan.Summary.Unchanged},
		Operations: make([]storedProductImportV2Operation, 0, len(plan.Operations)),
	}
	for index, desired := range document.Products {
		for _, operation := range plan.Operations {
			matches := desired.Operation == operation.Operation && ((operation.Operation == productImportOperationCreate && desired.ImportID == operation.ImportID) ||
				(operation.Operation == productImportOperationUpdate && formatProductID(desired.ID) == operation.ID))
			if matches {
				stored.Operations = append(stored.Operations, storedProductImportV2Operation{DocumentIndex: index, Operation: operation.Operation,
					ID: operation.ID, Reference: operation.Reference, Fields: append([]string(nil), operation.Fields...)})
				break
			}
		}
	}
	value, err := json.Marshal(stored)
	if err != nil {
		return nil, repositoryError("import products V2 result marshal", err)
	}
	return value, nil
}

func replayProductImportV2(document ProductImportDocument, resultJSON json.RawMessage) (ProductImportPlan, error) {
	var stored storedProductImportV2Result
	if err := json.Unmarshal(resultJSON, &stored); err != nil {
		return ProductImportPlan{}, repositoryError("import products V2 result decode", err)
	}
	plan := ProductImportPlan{SchemaVersion: 2,
		Summary:    ProductImportSummary{Total: stored.Summary.Total, Created: stored.Summary.Created, Updated: stored.Summary.Updated, Unchanged: stored.Summary.Unchanged},
		Operations: make([]ProductImportOperation, 0, len(stored.Operations)), Errors: []ProductImportError{}, Valid: true,
	}
	for _, operation := range stored.Operations {
		if operation.DocumentIndex < 0 || operation.DocumentIndex >= len(document.Products) {
			return ProductImportPlan{}, repositoryError("import products V2 result index", errInvalidProductImportExecution)
		}
		desired := document.Products[operation.DocumentIndex]
		if desired.Operation != operation.Operation {
			return ProductImportPlan{}, repositoryError("import products V2 result operation", errInvalidProductImportExecution)
		}
		item := ProductImportOperation{Operation: operation.Operation, ID: operation.ID, Reference: operation.Reference,
			Fields: append([]string(nil), operation.Fields...)}
		if operation.Operation == productImportOperationCreate {
			item.ImportID, item.Name = desired.ImportID, strings.Trim(desired.Name, " ")
			for _, publication := range desired.Publications {
				item.CustomerTypes = append(item.CustomerTypes, publication.Audience)
			}
			sort.Slice(item.CustomerTypes, func(i, j int) bool {
				return audienceOrder(item.CustomerTypes[i]) < audienceOrder(item.CustomerTypes[j])
			})
		} else if operation.Operation != productImportOperationUpdate {
			return ProductImportPlan{}, repositoryError("import products V2 result operation", errInvalidProductImportExecution)
		}
		plan.Operations = append(plan.Operations, item)
	}
	if plan.Summary.Total != len(document.Products) || plan.Summary.Created+plan.Summary.Updated+plan.Summary.Unchanged != plan.Summary.Total {
		return ProductImportPlan{}, repositoryError("import products V2 result summary", errInvalidProductImportExecution)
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
