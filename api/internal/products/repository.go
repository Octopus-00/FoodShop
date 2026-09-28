package products

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrProductNotFound                    = errors.New("product not found")
	ErrProductReferenceConflict           = errors.New("product reference conflict")
	ErrProductPricePromotionConflict      = errors.New("product price conflicts with configured promotion")
	ErrProductVersionConflict             = errors.New("product version conflict")
	ErrProductCategorySubcategoryMismatch = errors.New("product category and subcategory mismatch")
	ErrTaxCategoryNotFound                = errors.New("tax category not found")
	ErrInvalidImageKey                    = errors.New("invalid image storage key")
)

// DB décrit le pool injecté en production. pgx.Tx fournit ensuite les mêmes
// primitives de requête à l'intérieur des transactions Create et Delete.
type DB interface {
	Begin(context.Context) (pgx.Tx, error)
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// productDBTX est la frontière minimale commune au pool et à pgx.Tx pour les
// mutations Products. Les primitives qui la reçoivent ne gèrent jamais le
// cycle Begin/Commit/Rollback, ce qui permettra leur composition dans une
// transaction multi-produits sans modifier les wrappers actuels.
type productDBTX interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Repository struct{ db DB }

func NewRepository(db DB) *Repository { return &Repository{db: db} }

const productColumns = `
    p.id, p.reference, p.name, p.detail, p.category_id, p.subcategory_id,
    p.price_cents, p.unit, p.unit_quantity, p.unit_content_value,
    p.unit_content_unit, p.weight_kg, p.origin, p.image_path,
    p.tax_category_id, p.minimum_stock, p.active, p.created_at, p.updated_at`

const adminColumns = productColumns + `,
    c.name, sc.name, tc.name, tc.rate, COALESCE(st.quantity, 0)`

const createProductSQL = `INSERT INTO products (
    reference, name, detail, category_id, subcategory_id, price_cents,
    unit, unit_quantity, unit_content_value, unit_content_unit, weight_kg,
    origin, image_path, tax_category_id, minimum_stock, active
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11,
    $12, NULL, $13, $14, $15
)
RETURNING
    id, reference, name, detail, category_id, subcategory_id,
    price_cents, unit, unit_quantity, unit_content_value,
    unit_content_unit, weight_kg, origin, image_path,
    tax_category_id, minimum_stock, active, created_at, updated_at;`

// createGeneratedProductSQL réserve l'ID avec la séquence BIGSERIAL existante,
// puis en dérive une référence stable. NEXTVAL est sûr entre transactions et
// peut laisser un trou après rollback, ce que le contrat métier autorise.
// Au-delà de six chiffres, l'ID complet est conservé afin de ne jamais tronquer
// ni réutiliser une référence.
const createGeneratedProductSQL = `WITH reserved AS (
    SELECT nextval(pg_get_serial_sequence('products', 'id'))::bigint AS id
)
INSERT INTO products (
    id, reference, name, detail, category_id, subcategory_id, price_cents,
    unit, unit_quantity, unit_content_value, unit_content_unit, weight_kg,
    origin, image_path, tax_category_id, minimum_stock, active
)
SELECT
    id, 'P' || CASE WHEN id < 1000000 THEN lpad(id::text, 6, '0') ELSE id::text END,
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11,
    NULL, $12, $13, $14
FROM reserved
ON CONFLICT ((lower(reference))) DO NOTHING
RETURNING
    id, reference, name, detail, category_id, subcategory_id,
    price_cents, unit, unit_quantity, unit_content_value,
    unit_content_unit, weight_kg, origin, image_path,
    tax_category_id, minimum_stock, active, created_at, updated_at;`

func createGeneratedProduct(ctx context.Context, db productDBTX, p CreateParams) (Product, error) {
	args := []any{p.Name, p.Detail, p.CategoryID, p.SubcategoryID, p.PriceCents,
		p.Unit, p.UnitQuantity, p.UnitContentValue, p.UnitContentUnit, p.WeightKg,
		p.Origin, p.TaxCategoryID, p.MinimumStock, p.Active}
	for {
		product, err := scanProduct(db.QueryRow(ctx, createGeneratedProductSQL, args...))
		if errors.Is(err, pgx.ErrNoRows) {
			// Une ancienne référence saisie manuellement peut occuper ce numéro.
			continue
		}
		return product, err
	}
}

const createStockSQL = `INSERT INTO stocks (product_id, quantity)
VALUES ($1, $2);`

const createInitialMovementSQL = `INSERT INTO stock_movements (
    product_id, movement_type, quantity, quantity_before, quantity_after,
    reason, created_by, product_reference, product_name
) VALUES ($1, 'RECEIPT', $2, 0, $2, 'Stock initial', $3, $4, $5);`

// Create conserve produit, stock et mouvement initial dans une seule transaction.
// Une quantité nulle crée le stock courant sans inventer de mouvement historique.
func (r *Repository) Create(ctx context.Context, params CreateParams) (AdminProduct, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminProduct{}, repositoryError("create begin", err)
	}
	defer tx.Rollback(ctx) // Sans effet après Commit ; protège tous les retours anticipés.

	product, err := scanProduct(tx.QueryRow(ctx, createProductSQL, createArgs(params)...))
	if err != nil {
		return AdminProduct{}, mapWriteError("create product", err)
	}
	if _, err = tx.Exec(ctx, createStockSQL, product.ID, params.InitialStock); err != nil {
		return AdminProduct{}, repositoryError("create stock", err)
	}

	// La comparaison numérique reste confiée à PostgreSQL, qui connaît le type
	// NUMERIC exact. Une valeur négative atteindra stocks et sera refusée par son CHECK.
	var positive bool
	if err = tx.QueryRow(ctx, `SELECT $1::numeric > 0;`, params.InitialStock).Scan(&positive); err != nil {
		return AdminProduct{}, repositoryError("create inspect initial stock", err)
	}
	if positive {
		if _, err = tx.Exec(ctx, createInitialMovementSQL, product.ID, params.InitialStock,
			params.CreatedBy, product.Reference, product.Name); err != nil {
			return AdminProduct{}, repositoryError("create initial movement", err)
		}
	}

	created, err := getByID(ctx, tx, product.ID)
	if err != nil {
		return AdminProduct{}, repositoryError("create read", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminProduct{}, repositoryError("create commit", err)
	}
	return created, nil
}

func createArgs(p CreateParams) []any {
	return []any{p.Reference, p.Name, p.Detail, p.CategoryID, p.SubcategoryID,
		p.PriceCents, p.Unit, p.UnitQuantity, p.UnitContentValue, p.UnitContentUnit,
		p.WeightKg, p.Origin, p.TaxCategoryID, p.MinimumStock, p.Active}
}

const getByIDSQL = `SELECT` + adminColumns + `
FROM products AS p
LEFT JOIN categories AS c ON c.id = p.category_id
LEFT JOIN subcategories AS sc ON sc.id = p.subcategory_id
LEFT JOIN tax_categories AS tc ON tc.id = p.tax_category_id
LEFT JOIN stocks AS st ON st.product_id = p.id
WHERE p.id = $1;`

func (r *Repository) GetByID(ctx context.Context, id int64) (AdminProduct, error) {
	product, err := getByID(ctx, r.db, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	}
	if err != nil {
		return AdminProduct{}, repositoryError("get by id", err)
	}
	return product, nil
}

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func getByID(ctx context.Context, db queryRower, id int64) (AdminProduct, error) {
	return scanAdminProduct(db.QueryRow(ctx, getByIDSQL, id))
}

const countSQL = `SELECT COUNT(*)
FROM products AS p
WHERE $1 = ''
   OR LOWER(p.reference) LIKE LOWER($1) || '%' ESCAPE '\'
   OR LOWER(p.name) LIKE '%' || LOWER($1) || '%' ESCAPE '\';`

const listSQL = `SELECT` + adminColumns + `
FROM products AS p
LEFT JOIN categories AS c ON c.id = p.category_id
LEFT JOIN subcategories AS sc ON sc.id = p.subcategory_id
LEFT JOIN tax_categories AS tc ON tc.id = p.tax_category_id
LEFT JOIN stocks AS st ON st.product_id = p.id
WHERE $1 = ''
   OR LOWER(p.reference) LIKE LOWER($1) || '%' ESCAPE '\'
   OR LOWER(p.name) LIKE '%' || LOWER($1) || '%' ESCAPE '\'
ORDER BY p.id ASC
OFFSET $2 LIMIT $3;`

// List applique exactement les paramètres déjà validés par le Service. Le COUNT
// reprend le même filtre ; aucune condition active ne masque les produits inactifs.
func (r *Repository) List(ctx context.Context, params ListParams) (ListResult, error) {
	// LIKE réserve %, _ et le caractère d'échappement. Le contrat de recherche
	// est littéral : ces trois caractères provenant de q perdent donc leur rôle
	// de motif avant d'être transmis séparément du SQL.
	search := escapeLikePattern(params.Search)
	var total int64
	if err := r.db.QueryRow(ctx, countSQL, search).Scan(&total); err != nil {
		return ListResult{}, repositoryError("list count", err)
	}
	offset := (params.Page - 1) * params.Limit
	rows, err := r.db.Query(ctx, listSQL, search, offset, params.Limit)
	if err != nil {
		return ListResult{}, repositoryError("list", err)
	}
	defer rows.Close()

	items := make([]AdminProduct, 0)
	for rows.Next() {
		item, err := scanAdminProduct(rows)
		if err != nil {
			return ListResult{}, repositoryError("list scan", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, repositoryError("list rows", err)
	}
	return ListResult{Items: items, Total: total}, nil
}

func escapeLikePattern(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

const updateSQL = `WITH updated AS (
    UPDATE products
    SET name=$2, detail=$3, category_id=$4, subcategory_id=$5,
        price_cents=$6, unit=$7, unit_quantity=$8, unit_content_value=$9,
        unit_content_unit=$10, weight_kg=$11, origin=$12,
        tax_category_id=$13, minimum_stock=$14, active=$15, updated_at=NOW()
    WHERE id=$1
    RETURNING *
)
SELECT` + adminColumns + `
FROM updated AS p
LEFT JOIN categories AS c ON c.id=p.category_id
LEFT JOIN subcategories AS sc ON sc.id=p.subcategory_id
LEFT JOIN tax_categories AS tc ON tc.id=p.tax_category_id
LEFT JOIN stocks AS st ON st.product_id=p.id;`

const lockProductPriceSQL = `SELECT price_cents
FROM products
WHERE id=$1
FOR UPDATE;`

const getConfiguredPromotionPriceSQL = `SELECT promotional_price_cents
FROM product_promotions
WHERE product_id=$1;`

func (r *Repository) Update(ctx context.Context, id int64, p UpdateParams) (AdminProduct, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminProduct{}, repositoryError("update begin", err)
	}
	defer tx.Rollback(ctx)

	// Product est toujours verrouillé avant Promotion, comme dans le chemin
	// Promotion Upsert. Cet ordre commun évite l'inversion classique de verrous.
	var currentPrice int32
	if err = tx.QueryRow(ctx, lockProductPriceSQL, id).Scan(&currentPrice); errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	} else if err != nil {
		return AdminProduct{}, repositoryError("update lock product", err)
	}
	if p.PriceCents != currentPrice {
		var promotionPrice int32
		err = tx.QueryRow(ctx, getConfiguredPromotionPriceSQL, id).Scan(&promotionPrice)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			// Aucune configuration Promotion : le prix normal reste libre.
		case err != nil:
			return AdminProduct{}, repositoryError("update read promotion", err)
		case p.PriceCents <= promotionPrice:
			// Active et les dates sont volontairement absentes de la lecture : toute
			// configuration persistée protège l'invariant promo < prix normal.
			return AdminProduct{}, ErrProductPricePromotionConflict
		}
	}

	product, err := scanAdminProduct(tx.QueryRow(ctx, updateSQL, id, p.Name, p.Detail,
		p.CategoryID, p.SubcategoryID, p.PriceCents, p.Unit, p.UnitQuantity,
		p.UnitContentValue, p.UnitContentUnit, p.WeightKg, p.Origin,
		p.TaxCategoryID, p.MinimumStock, p.Active))
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	}
	if err != nil {
		return AdminProduct{}, mapWriteError("update", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminProduct{}, repositoryError("update commit", err)
	}
	return product, nil
}

const selectForDeleteSQL = `SELECT image_path
FROM products
WHERE id=$1
FOR UPDATE;`
const deleteProductSQL = `DELETE FROM products WHERE id=$1;`
const createOutboxSQL = `INSERT INTO file_deletion_outbox (storage_key) VALUES ($1);`

const updateImageSQL = `UPDATE products
SET image_path=$2, updated_at=NOW()
WHERE id=$1;`

// ReplaceImage verrouille la ligne afin que deux remplacements observent les
// clés dans un ordre unique. L'ancienne clé et la modification de image_path
// sont inscrites dans la même transaction ; une clé identique ne va jamais dans
// l'Outbox, qui supprimerait alors le fichier encore référencé.
func (r *Repository) ReplaceImage(ctx context.Context, id int64, newKey string) (AdminProduct, error) {
	if newKey == "" || strings.Trim(newKey, " ") != newKey {
		return AdminProduct{}, ErrInvalidImageKey
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminProduct{}, repositoryError("replace image begin", err)
	}
	defer tx.Rollback(ctx)
	var oldKey *string
	if err = tx.QueryRow(ctx, selectForDeleteSQL, id).Scan(&oldKey); errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	} else if err != nil {
		return AdminProduct{}, repositoryError("replace image lock", err)
	}
	if _, err = tx.Exec(ctx, updateImageSQL, id, newKey); err != nil {
		return AdminProduct{}, repositoryError("replace image update", err)
	}
	if oldKey != nil && *oldKey != newKey {
		if _, err = tx.Exec(ctx, createOutboxSQL, *oldKey); err != nil {
			return AdminProduct{}, repositoryError("replace image outbox", err)
		}
	}
	updated, err := getByID(ctx, tx, id)
	if err != nil {
		return AdminProduct{}, repositoryError("replace image read", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminProduct{}, repositoryError("replace image commit", err)
	}
	return updated, nil
}

// RemoveImage est idempotente pour un produit existant sans image. Pour une
// image personnalisée, PostgreSQL passe la colonne à NULL et conserve la tâche
// de suppression dans le même commit ; aucun fichier n'est touché ici.
func (r *Repository) RemoveImage(ctx context.Context, id int64) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return repositoryError("remove image begin", err)
	}
	defer tx.Rollback(ctx)
	var oldKey *string
	if err = tx.QueryRow(ctx, selectForDeleteSQL, id).Scan(&oldKey); errors.Is(err, pgx.ErrNoRows) {
		return ErrProductNotFound
	} else if err != nil {
		return repositoryError("remove image lock", err)
	}
	if oldKey == nil {
		if err = tx.Commit(ctx); err != nil {
			return repositoryError("remove image commit", err)
		}
		return nil
	}
	if _, err = tx.Exec(ctx, updateImageSQL, id, nil); err != nil {
		return repositoryError("remove image update", err)
	}
	if _, err = tx.Exec(ctx, createOutboxSQL, *oldKey); err != nil {
		return repositoryError("remove image outbox", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return repositoryError("remove image commit", err)
	}
	return nil
}

// Delete verrouille le produit, capture sa clé d'image et enregistre l'événement
// Outbox dans la même transaction. La FK des Orders PENDING peut encore refuser
// la suppression ; les Orders historiques rendues indépendantes par snapshots
// ne sont pas relues depuis ce Product. Aucun accès au filesystem n'a lieu ici.
func (r *Repository) Delete(ctx context.Context, id int64) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return repositoryError("delete begin", err)
	}
	defer tx.Rollback(ctx)

	var imagePath *string
	if err = tx.QueryRow(ctx, selectForDeleteSQL, id).Scan(&imagePath); errors.Is(err, pgx.ErrNoRows) {
		return ErrProductNotFound
	} else if err != nil {
		return repositoryError("delete lock", err)
	}
	if _, err = tx.Exec(ctx, deleteProductSQL, id); err != nil {
		return repositoryError("delete product", err)
	}
	if imagePath != nil {
		if _, err = tx.Exec(ctx, createOutboxSQL, *imagePath); err != nil {
			return repositoryError("delete outbox", err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return repositoryError("delete commit", err)
	}
	return nil
}

const getTaxCategorySQL = `SELECT id, name, rate, active
FROM tax_categories
WHERE id=$1;`

func (r *Repository) GetTaxCategoryByID(ctx context.Context, id int64) (TaxCategory, error) {
	var category TaxCategory
	err := r.db.QueryRow(ctx, getTaxCategorySQL, id).Scan(
		&category.ID, &category.Name, &category.Rate, &category.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return TaxCategory{}, ErrTaxCategoryNotFound
	}
	if err != nil {
		return TaxCategory{}, repositoryError("get tax category", err)
	}
	return category, nil
}

type scanner interface{ Scan(...any) error }

func scanProduct(row scanner) (Product, error) {
	var p Product
	err := row.Scan(&p.ID, &p.Reference, &p.Name, &p.Detail, &p.CategoryID,
		&p.SubcategoryID, &p.PriceCents, &p.Unit, &p.UnitQuantity,
		&p.UnitContentValue, &p.UnitContentUnit, &p.WeightKg, &p.Origin,
		&p.ImagePath, &p.TaxCategoryID, &p.MinimumStock, &p.Active,
		&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return Product{}, err
	}
	return p, nil
}

func scanAdminProduct(row scanner) (AdminProduct, error) {
	var p AdminProduct
	var categoryName, subcategoryName, taxName, taxRate, stock *string
	err := row.Scan(&p.ID, &p.Reference, &p.Name, &p.Detail, &p.CategoryID,
		&p.SubcategoryID, &p.PriceCents, &p.Unit, &p.UnitQuantity,
		&p.UnitContentValue, &p.UnitContentUnit, &p.WeightKg, &p.Origin,
		&p.ImagePath, &p.TaxCategoryID, &p.MinimumStock, &p.Active,
		&p.CreatedAt, &p.UpdatedAt, &categoryName, &subcategoryName,
		&taxName, &taxRate, &stock)
	if err != nil {
		return AdminProduct{}, err
	}
	// LEFT JOIN évite de transformer un état relationnel anormal en faux NotFound.
	if categoryName == nil || subcategoryName == nil || taxName == nil || taxRate == nil || stock == nil {
		return AdminProduct{}, errors.New("incomplete product persistence state")
	}
	p.CategoryName, p.SubcategoryName = *categoryName, *subcategoryName
	p.TaxCategoryName, p.TaxRate, p.CurrentStock = *taxName, *taxRate, *stock
	return p, nil
}

func mapWriteError(operation string, cause error) error {
	// PostgreSQL reste l'autorité des invariants concurrents. Le couple SQLSTATE
	// et nom de contrainte classe précisément la violation en erreur métier ; le
	// texte libre du pilote n'entre jamais dans le contrat public. L'index de
	// référence impose notamment l'unicité sans distinction de casse.
	for _, mapping := range []struct {
		code, constraint string
		kind             error
	}{
		{"23505", "products_reference_ci_uidx", ErrProductReferenceConflict},
		{"23503", "fk_product_category_subcategory", ErrProductCategorySubcategoryMismatch},
		{"23503", "fk_product_tax_category", ErrTaxCategoryNotFound},
		{"23514", "chk_product_promotion_below_product_price", ErrProductPricePromotionConflict},
	} {
		if isConstraint(cause, mapping.code, mapping.constraint) {
			return semanticError(operation, mapping.kind, cause)
		}
	}
	return repositoryError(operation, cause)
}

func isConstraint(err error, code, name string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == name
}

type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database operation failed" }
func (e databaseCause) Unwrap() error { return e.cause }

type semanticCause struct{ kind, cause error }

func (e semanticCause) Error() string   { return e.kind.Error() }
func (e semanticCause) Unwrap() []error { return []error{e.kind, e.cause} }

func repositoryError(operation string, cause error) error {
	return fmt.Errorf("products: %s: %w", operation, databaseCause{cause: cause})
}
func semanticError(operation string, kind, cause error) error {
	return fmt.Errorf("products: %s: %w", operation, semanticCause{kind: kind, cause: cause})
}
