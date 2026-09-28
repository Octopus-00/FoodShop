package products

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

var ErrPublicationExists = errors.New("catalog publication already exists")

type PublishExistingInput struct {
	CategoryID, SubcategoryID int64
	PriceCents                int32
	Active                    bool
}

type UnpublishedProduct struct {
	ID, TaxCategoryID             int64
	Reference, Name, MinimumStock string
	ImageAvailable                bool
	StockQuantity                 *string
}

type adminPublicationRepository interface {
	CreateAdminForAudience(context.Context, catalogaudience.Audience, CreateParams) (AdminProduct, error)
	GetAdminForAudience(context.Context, catalogaudience.Audience, int64) (AdminProduct, error)
	UpdateAdminForAudience(context.Context, catalogaudience.Audience, int64, AdminUpdateParams) (AdminProduct, error)
	SetAdminActiveForAudience(context.Context, catalogaudience.Audience, int64, bool, time.Time) (AdminActiveResult, error)
	ListUnpublished(context.Context, catalogaudience.Audience, string) ([]UnpublishedProduct, error)
	PublishExisting(context.Context, catalogaudience.Audience, int64, PublishExistingInput) (AdminProduct, error)
}

func (s *Service) CreateAdminProductForAudience(ctx context.Context, audience catalogaudience.Audience, input CreateInput) (AdminProduct, error) {
	if !catalogaudience.Valid(audience) {
		return AdminProduct{}, invalid("customer_type", "is invalid")
	}
	p, err := validateCreateProductWithoutReference(audience, input)
	if err != nil {
		return AdminProduct{}, err
	}
	// Le formulaire Admin ne choisit pas le stock initial. Comme avant le
	// cutover, une nouvelle identité physique commence avec un stock exact nul.
	p.InitialStock = "0"
	if err = s.validateActiveCategoryPairForAudience(ctx, audience, p.CategoryID, p.SubcategoryID); err != nil {
		return AdminProduct{}, err
	}
	tax, err := s.repository.GetTaxCategoryByID(ctx, p.TaxCategoryID)
	if err != nil {
		return AdminProduct{}, mapServiceError("create admin tax category", err)
	}
	if !tax.Active {
		return AdminProduct{}, ErrTaxCategoryInactive
	}
	repository, ok := s.repository.(adminPublicationRepository)
	if !ok {
		return AdminProduct{}, serviceError("admin publication dependencies", errors.New("admin publication repository unavailable"))
	}
	result, err := repository.CreateAdminForAudience(ctx, audience, p)
	if err != nil {
		return AdminProduct{}, mapServiceError("create admin publication", err)
	}
	return result, nil
}

// validateCreateProductWithoutReference valide les données choisies par
// l'Admin. La référence est réservée par PostgreSQL dans la transaction de
// création et ne fait donc pas partie de l'entrée HTTP.
func validateCreateProductWithoutReference(audience catalogaudience.Audience, input CreateInput) (CreateParams, error) {
	common, err := normalizeProductMutation(productMutationFromFields(audience, input.Name, input.Detail, input.CategoryID, input.SubcategoryID, input.PriceCents,
		input.Unit, input.UnitQuantity, input.UnitContentValue, input.UnitContentUnit, input.WeightKg,
		input.Origin, input.TaxCategoryID, input.MinimumStock, input.Active))
	if err != nil {
		return CreateParams{}, err
	}
	return CreateParams{Name: common.Name, Detail: common.Detail,
		CategoryID: common.CategoryID, SubcategoryID: common.SubcategoryID, PriceCents: common.PriceCents,
		Unit: common.Unit, UnitQuantity: common.UnitQuantity, UnitContentValue: common.UnitContentValue,
		UnitContentUnit: common.UnitContentUnit, WeightKg: common.WeightKg, Origin: common.Origin,
		TaxCategoryID: common.TaxCategoryID, MinimumStock: common.MinimumStock, Active: common.Active,
		CreatedBy: input.CreatedBy}, nil
}

func (s *Service) GetAdminProductForAudience(ctx context.Context, audience catalogaudience.Audience, id int64) (AdminProduct, error) {
	if !catalogaudience.Valid(audience) || id <= 0 {
		return AdminProduct{}, invalid("request", "is invalid")
	}
	repository, ok := s.repository.(adminPublicationRepository)
	if !ok {
		return AdminProduct{}, serviceError("admin publication dependencies", errors.New("admin publication repository unavailable"))
	}
	result, err := repository.GetAdminForAudience(ctx, audience, id)
	if err != nil {
		return AdminProduct{}, mapServiceError("get admin publication", err)
	}
	return result, nil
}

func (s *Service) UpdateAdminProductForAudience(ctx context.Context, audience catalogaudience.Audience, id int64, input AdminUpdateInput) (AdminProduct, error) {
	if !catalogaudience.Valid(audience) || id <= 0 || input.ExpectedUpdatedAt.IsZero() {
		return AdminProduct{}, invalid("request", "is invalid")
	}
	repository, ok := s.repository.(adminPublicationRepository)
	if !ok {
		return AdminProduct{}, serviceError("admin publication dependencies", errors.New("admin publication repository unavailable"))
	}
	current, err := repository.GetAdminForAudience(ctx, audience, id)
	if err != nil {
		return AdminProduct{}, mapServiceError("admin publication get", err)
	}
	common, err := normalizeProductMutation(productMutationFromFields(audience, input.Name, input.Detail, input.CategoryID, input.SubcategoryID, input.PriceCents,
		input.Unit, input.UnitQuantity, input.UnitContentValue, input.UnitContentUnit, input.WeightKg,
		input.Origin, input.TaxCategoryID, input.MinimumStock, current.Active))
	if err != nil {
		return AdminProduct{}, err
	}
	if common.CategoryID != current.CategoryID || common.SubcategoryID != current.SubcategoryID {
		if err = s.validateActiveCategoryPairForAudience(ctx, audience, common.CategoryID, common.SubcategoryID); err != nil {
			return AdminProduct{}, err
		}
	}
	if common.TaxCategoryID != current.TaxCategoryID {
		tax, lookupErr := s.repository.GetTaxCategoryByID(ctx, common.TaxCategoryID)
		if lookupErr != nil {
			return AdminProduct{}, mapServiceError("admin publication tax", lookupErr)
		}
		if !tax.Active {
			return AdminProduct{}, ErrTaxCategoryInactive
		}
	}
	result, err := repository.UpdateAdminForAudience(ctx, audience, id, AdminUpdateParams{UpdateParams: common, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		return AdminProduct{}, mapServiceError("update admin publication", err)
	}
	return result, nil
}

func (s *Service) SetAdminProductActiveForAudience(ctx context.Context, audience catalogaudience.Audience, id int64, active bool, expected time.Time) (AdminActiveResult, error) {
	if !catalogaudience.Valid(audience) || id <= 0 || expected.IsZero() {
		return AdminActiveResult{}, invalid("request", "is invalid")
	}
	repository, ok := s.repository.(adminPublicationRepository)
	if !ok {
		return AdminActiveResult{}, serviceError("admin publication dependencies", errors.New("admin publication repository unavailable"))
	}
	result, err := repository.SetAdminActiveForAudience(ctx, audience, id, active, expected)
	if err != nil {
		return AdminActiveResult{}, mapServiceError("admin publication active", err)
	}
	return result, nil
}

func (s *Service) ListUnpublishedProducts(ctx context.Context, audience catalogaudience.Audience, search string) ([]UnpublishedProduct, error) {
	search = strings.TrimSpace(search)
	if !catalogaudience.Valid(audience) || !utf8.ValidString(search) || utf8.RuneCountInString(search) < 2 || utf8.RuneCountInString(search) > 100 {
		return nil, invalid("query", "is invalid")
	}
	repository, ok := s.repository.(adminPublicationRepository)
	if !ok {
		return nil, serviceError("admin publication dependencies", errors.New("admin publication repository unavailable"))
	}
	result, err := repository.ListUnpublished(ctx, audience, search)
	if err != nil {
		return nil, serviceError("list unpublished", err)
	}
	return result, nil
}

func (s *Service) PublishExistingProduct(ctx context.Context, audience catalogaudience.Audience, productID int64, input PublishExistingInput) (AdminProduct, error) {
	if !catalogaudience.Valid(audience) || productID <= 0 || input.PriceCents <= 0 {
		return AdminProduct{}, invalid("request", "is invalid")
	}
	if err := s.validateActiveCategoryPairForAudience(ctx, audience, input.CategoryID, input.SubcategoryID); err != nil {
		return AdminProduct{}, err
	}
	repository, ok := s.repository.(adminPublicationRepository)
	if !ok {
		return AdminProduct{}, serviceError("admin publication dependencies", errors.New("admin publication repository unavailable"))
	}
	result, err := repository.PublishExisting(ctx, audience, productID, input)
	if err != nil {
		return AdminProduct{}, mapServiceError("publish existing", err)
	}
	return result, nil
}

const adminPublicationColumns = `p.id,p.reference,p.name,p.detail,publication.category_id,publication.subcategory_id,
 publication.price_cents,p.unit,p.unit_quantity,p.unit_content_value,p.unit_content_unit,p.weight_kg,p.origin,p.image_path,
 p.tax_category_id,p.minimum_stock,publication.active,p.created_at,p.updated_at,c.name,sc.name,tc.name,tc.rate,COALESCE(stock.quantity,0)`

const getAdminPublicationSQL = `SELECT ` + adminPublicationColumns + `
FROM products p
JOIN catalog_product_publications publication ON publication.product_id=p.id AND publication.customer_type=$2
JOIN categories c ON c.id=publication.category_id AND c.customer_type=publication.customer_type
JOIN subcategories sc ON sc.id=publication.subcategory_id AND sc.customer_type=publication.customer_type
JOIN tax_categories tc ON tc.id=p.tax_category_id
LEFT JOIN stocks stock ON stock.product_id=p.id
WHERE p.id=$1`

func getAdminPublication(ctx context.Context, db queryRower, audience catalogaudience.Audience, id int64) (AdminProduct, error) {
	return scanAdminProduct(db.QueryRow(ctx, getAdminPublicationSQL, id, audience))
}

func (r *Repository) GetAdminForAudience(ctx context.Context, audience catalogaudience.Audience, id int64) (AdminProduct, error) {
	result, err := getAdminPublication(ctx, r.db, audience, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	}
	if err != nil {
		return AdminProduct{}, repositoryError("get admin publication", err)
	}
	return result, nil
}

func (r *Repository) CreateAdminForAudience(ctx context.Context, audience catalogaudience.Audience, params CreateParams) (AdminProduct, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminProduct{}, repositoryError("create audience begin", err)
	}
	defer tx.Rollback(ctx)
	result, err := createAdminForAudience(ctx, tx, audience, params)
	if err != nil {
		return AdminProduct{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminProduct{}, repositoryError("create audience commit", err)
	}
	return result, nil
}

// createAdminForAudience exécute la mutation sur la frontière transactionnelle
// fournie. Le wrapper public conserve seul la responsabilité du cycle de vie de
// la transaction.
func createAdminForAudience(ctx context.Context, db productDBTX, audience catalogaudience.Audience, params CreateParams) (AdminProduct, error) {
	// La ligne Product conserve encore les colonnes de taxonomie INDIVIDUAL de
	// compatibilité. Une création COMPANY utilise donc une paire passerelle pour
	// créer l'identité physique, puis ne conserve que la Publication demandée.
	legacy := params
	if audience == catalogaudience.Company {
		if err := db.QueryRow(ctx, `SELECT subcategory.category_id,subcategory.id FROM subcategories subcategory
JOIN categories category ON category.id=subcategory.category_id AND category.customer_type=subcategory.customer_type
WHERE subcategory.customer_type='INDIVIDUAL' ORDER BY category.id,subcategory.id LIMIT 1`).Scan(&legacy.CategoryID, &legacy.SubcategoryID); err != nil {
			return AdminProduct{}, repositoryError("create audience legacy taxonomy", err)
		}
	}
	product, err := createGeneratedProduct(ctx, db, legacy)
	if err != nil {
		return AdminProduct{}, mapWriteError("create audience product", err)
	}
	if _, err = db.Exec(ctx, createStockSQL, product.ID, params.InitialStock); err != nil {
		return AdminProduct{}, repositoryError("create audience stock", err)
	}
	var positive bool
	if err = db.QueryRow(ctx, `SELECT $1::numeric > 0`, params.InitialStock).Scan(&positive); err != nil {
		return AdminProduct{}, repositoryError("create audience inspect initial stock", err)
	}
	if positive {
		if _, err = db.Exec(ctx, createInitialMovementSQL, product.ID, params.InitialStock, params.CreatedBy, product.Reference, product.Name); err != nil {
			return AdminProduct{}, repositoryError("create audience initial movement", err)
		}
	}
	if audience == catalogaudience.Company {
		if _, err = db.Exec(ctx, `DELETE FROM catalog_product_publications WHERE product_id=$1 AND customer_type='INDIVIDUAL'`, product.ID); err != nil {
			return AdminProduct{}, repositoryError("create audience remove bridge publication", err)
		}
		if _, err = db.Exec(ctx, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active,created_at,updated_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, product.ID, audience, params.CategoryID, params.SubcategoryID, params.PriceCents, params.Active, product.CreatedAt, product.UpdatedAt); err != nil {
			return AdminProduct{}, mapPublicationWriteError("create audience publication", err)
		}
	}
	result, err := getAdminPublication(ctx, db, audience, product.ID)
	if err != nil {
		return AdminProduct{}, repositoryError("create audience read", err)
	}
	return result, nil
}

func (r *Repository) UpdateAdminForAudience(ctx context.Context, audience catalogaudience.Audience, id int64, params AdminUpdateParams) (AdminProduct, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminProduct{}, repositoryError("update audience begin", err)
	}
	defer tx.Rollback(ctx)
	result, err := updateAdminForAudience(ctx, tx, audience, id, params)
	if err != nil {
		return AdminProduct{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminProduct{}, repositoryError("update audience commit", err)
	}
	return result, nil
}

// updateAdminForAudience conserve l'ordre Product puis Publication et suppose
// que l'appelant possède la transaction qui lui est fournie.
func updateAdminForAudience(ctx context.Context, db productDBTX, audience catalogaudience.Audience, id int64, params AdminUpdateParams) (AdminProduct, error) {
	var current time.Time
	if err := db.QueryRow(ctx, `SELECT updated_at FROM products WHERE id=$1 FOR UPDATE`, id).Scan(&current); errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	} else if err != nil {
		return AdminProduct{}, repositoryError("update audience lock product", err)
	}
	if !current.Equal(params.ExpectedUpdatedAt) {
		return AdminProduct{}, ErrProductVersionConflict
	}
	var publicationID int64
	if err := db.QueryRow(ctx, `SELECT id FROM catalog_product_publications WHERE product_id=$1 AND customer_type=$2 FOR UPDATE`, id, audience).Scan(&publicationID); errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	} else if err != nil {
		return AdminProduct{}, repositoryError("update audience lock publication", err)
	}
	var changedAt time.Time
	if err := db.QueryRow(ctx, `UPDATE products SET name=$2,detail=$3,unit=$4,unit_quantity=$5,unit_content_value=$6,
unit_content_unit=$7,weight_kg=$8,origin=$9,tax_category_id=$10,minimum_stock=$11,
updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=$1 RETURNING updated_at`, id, params.Name, params.Detail,
		params.Unit, params.UnitQuantity, params.UnitContentValue, params.UnitContentUnit, params.WeightKg, params.Origin,
		params.TaxCategoryID, params.MinimumStock).Scan(&changedAt); err != nil {
		return AdminProduct{}, mapWriteError("update audience product", err)
	}
	if _, err := db.Exec(ctx, `UPDATE catalog_product_publications SET category_id=$2,subcategory_id=$3,price_cents=$4,updated_at=$5 WHERE id=$1`,
		publicationID, params.CategoryID, params.SubcategoryID, params.PriceCents, changedAt); err != nil {
		return AdminProduct{}, mapPublicationWriteError("update audience publication", err)
	}
	result, err := getAdminPublication(ctx, db, audience, id)
	if err != nil {
		return AdminProduct{}, repositoryError("update audience read", err)
	}
	return result, nil
}

func (r *Repository) SetAdminActiveForAudience(ctx context.Context, audience catalogaudience.Audience, id int64, active bool, expected time.Time) (AdminActiveResult, error) {
	// L'état modifié appartient à la Publication ciblée. Le Product commun et
	// toute Publication de l'autre audience conservent leur propre visibilité.
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminActiveResult{}, repositoryError("active audience begin", err)
	}
	defer tx.Rollback(ctx)
	var current time.Time
	if err = tx.QueryRow(ctx, `SELECT updated_at FROM products WHERE id=$1 FOR UPDATE`, id).Scan(&current); errors.Is(err, pgx.ErrNoRows) {
		return AdminActiveResult{}, ErrProductNotFound
	} else if err != nil {
		return AdminActiveResult{}, repositoryError("active audience lock product", err)
	}
	if !current.Equal(expected) {
		return AdminActiveResult{}, ErrProductVersionConflict
	}
	var publicationID int64
	var currentActive bool
	if err = tx.QueryRow(ctx, `SELECT id,active FROM catalog_product_publications WHERE product_id=$1 AND customer_type=$2 FOR UPDATE`, id, audience).Scan(&publicationID, &currentActive); errors.Is(err, pgx.ErrNoRows) {
		return AdminActiveResult{}, ErrProductNotFound
	} else if err != nil {
		return AdminActiveResult{}, repositoryError("active audience lock publication", err)
	}
	if currentActive == active {
		return AdminActiveResult{}, ErrProductStateConflict
	}
	var result AdminActiveResult
	result.ID, result.Active = id, active
	if err = tx.QueryRow(ctx, `UPDATE products SET updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=$1 RETURNING updated_at`, id).Scan(&result.UpdatedAt); err != nil {
		return AdminActiveResult{}, repositoryError("active audience version", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE catalog_product_publications SET active=$2,updated_at=$3 WHERE id=$1`, publicationID, active, result.UpdatedAt); err != nil {
		return AdminActiveResult{}, repositoryError("active audience publication", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminActiveResult{}, repositoryError("active audience commit", err)
	}
	return result, nil
}

func (r *Repository) ListUnpublished(ctx context.Context, audience catalogaudience.Audience, search string) ([]UnpublishedProduct, error) {
	rows, err := r.db.Query(ctx, `SELECT p.id,p.tax_category_id,p.reference,p.name,p.minimum_stock::text,p.image_path IS NOT NULL,stock.quantity::text
FROM products p LEFT JOIN stocks stock ON stock.product_id=p.id
WHERE NOT EXISTS(SELECT 1 FROM catalog_product_publications publication WHERE publication.product_id=p.id AND publication.customer_type=$1)
AND (LOWER(p.reference) LIKE '%'||LOWER($2)||'%' ESCAPE '\' OR LOWER(p.name) LIKE '%'||LOWER($2)||'%' ESCAPE '\')
ORDER BY LOWER(p.name),p.id LIMIT 20`, audience, escapeLikePattern(search))
	if err != nil {
		return nil, repositoryError("list unpublished", err)
	}
	defer rows.Close()
	result := []UnpublishedProduct{}
	for rows.Next() {
		var item UnpublishedProduct
		if err = rows.Scan(&item.ID, &item.TaxCategoryID, &item.Reference, &item.Name, &item.MinimumStock, &item.ImageAvailable, &item.StockQuantity); err != nil {
			return nil, repositoryError("list unpublished scan", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *Repository) PublishExisting(ctx context.Context, audience catalogaudience.Audience, productID int64, input PublishExistingInput) (AdminProduct, error) {
	// Publier un Product existant ajoute uniquement sa vue commerciale pour cette
	// audience : identité, image et stock communs ne sont ni copiés ni recréés.
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminProduct{}, repositoryError("publish begin", err)
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT TRUE FROM products WHERE id=$1 FOR UPDATE`, productID).Scan(&exists); errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	} else if err != nil {
		return AdminProduct{}, repositoryError("publish lock", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active)
VALUES($1,$2,$3,$4,$5,$6)`, productID, audience, input.CategoryID, input.SubcategoryID, input.PriceCents, input.Active); err != nil {
		return AdminProduct{}, mapPublicationWriteError("publish", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE products SET updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=$1`, productID); err != nil {
		return AdminProduct{}, repositoryError("publish version", err)
	}
	result, err := getAdminPublication(ctx, tx, audience, productID)
	if err != nil {
		return AdminProduct{}, repositoryError("publish read", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminProduct{}, repositoryError("publish commit", err)
	}
	return result, nil
}

func mapPublicationWriteError(operation string, err error) error {
	if isConstraint(err, "23505", "uq_catalog_product_publications_product_customer_type") {
		return semanticError(operation, ErrPublicationExists, err)
	}
	if isConstraint(err, "23514", "chk_catalog_product_promotion_below_publication_price") {
		return semanticError(operation, ErrProductPricePromotionConflict, err)
	}
	if isConstraint(err, "23503", "fk_catalog_product_publication_taxonomy") {
		return semanticError(operation, ErrProductCategorySubcategoryMismatch, err)
	}
	return repositoryError(operation, err)
}
