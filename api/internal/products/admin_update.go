package products

import (
	"context"
	"errors"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

type AdminUpdateInput struct {
	Name                                                              string
	Detail                                                            *string
	CategoryID, SubcategoryID                                         int64
	PriceCents                                                        int32
	Unit                                                              string
	UnitQuantity, UnitContentValue, UnitContentUnit, WeightKg, Origin *string
	TaxCategoryID                                                     int64
	MinimumStock                                                      string
	ExpectedUpdatedAt                                                 time.Time
}

type AdminUpdateParams struct {
	UpdateParams
	ExpectedUpdatedAt time.Time
}

type adminUpdateRepository interface {
	UpdateAdmin(context.Context, int64, AdminUpdateParams) (AdminProduct, error)
}

func (s *Service) UpdateAdminProduct(ctx context.Context, id int64, input AdminUpdateInput) (AdminProduct, error) {
	if id <= 0 || input.ExpectedUpdatedAt.IsZero() {
		return AdminProduct{}, invalid("id", "and expected_updated_at must be valid")
	}
	current, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return AdminProduct{}, mapServiceError("admin update get", err)
	}
	common, err := normalizeProductMutation(productMutationFromFields(catalogaudience.Individual, input.Name, input.Detail, input.CategoryID, input.SubcategoryID, input.PriceCents,
		input.Unit, input.UnitQuantity, input.UnitContentValue, input.UnitContentUnit, input.WeightKg,
		input.Origin, input.TaxCategoryID, input.MinimumStock, current.Active))
	if err != nil {
		return AdminProduct{}, err
	}
	// Une relation historique inactive peut être conservée. Toute nouvelle paire
	// doit en revanche être active et cohérente.
	if common.CategoryID != current.CategoryID || common.SubcategoryID != current.SubcategoryID {
		if err = s.validateActiveCategoryPair(ctx, common.CategoryID, common.SubcategoryID); err != nil {
			return AdminProduct{}, err
		}
	}
	if common.TaxCategoryID != current.TaxCategoryID {
		tax, lookupErr := s.repository.GetTaxCategoryByID(ctx, common.TaxCategoryID)
		if lookupErr != nil {
			return AdminProduct{}, mapServiceError("admin update tax", lookupErr)
		}
		if !tax.Active {
			return AdminProduct{}, ErrTaxCategoryInactive
		}
	}
	repository, ok := s.repository.(adminUpdateRepository)
	if !ok {
		return AdminProduct{}, serviceError("admin update dependencies", errors.New("admin update repository unavailable"))
	}
	result, err := repository.UpdateAdmin(ctx, id, AdminUpdateParams{UpdateParams: common, ExpectedUpdatedAt: input.ExpectedUpdatedAt})
	if err != nil {
		return AdminProduct{}, mapServiceError("admin update", err)
	}
	return result, nil
}

const updateAdminSQL = `UPDATE products
SET name=$2,detail=$3,category_id=$4,subcategory_id=$5,
    price_cents=$6,unit=$7,unit_quantity=$8,unit_content_value=$9,
    unit_content_unit=$10,weight_kg=$11,origin=$12,tax_category_id=$13,
    minimum_stock=$14,updated_at=NOW()
WHERE id=$1;`

func (r *Repository) UpdateAdmin(ctx context.Context, id int64, p AdminUpdateParams) (AdminProduct, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminProduct{}, repositoryError("admin update begin", err)
	}
	defer tx.Rollback(ctx)
	var currentPrice int32
	var updatedAt time.Time
	if err = tx.QueryRow(ctx, `SELECT price_cents,updated_at FROM products WHERE id=$1 FOR UPDATE`, id).Scan(&currentPrice, &updatedAt); errors.Is(err, pgx.ErrNoRows) {
		return AdminProduct{}, ErrProductNotFound
	} else if err != nil {
		return AdminProduct{}, repositoryError("admin update lock", err)
	}
	if !updatedAt.Equal(p.ExpectedUpdatedAt) {
		return AdminProduct{}, ErrProductVersionConflict
	}
	if p.PriceCents != currentPrice {
		var promotionPrice int32
		err = tx.QueryRow(ctx, getConfiguredPromotionPriceSQL, id).Scan(&promotionPrice)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return AdminProduct{}, repositoryError("admin update promotion", err)
		}
		if err == nil && p.PriceCents <= promotionPrice {
			return AdminProduct{}, ErrProductPricePromotionConflict
		}
	}
	if _, err = tx.Exec(ctx, updateAdminSQL, id, p.Name, p.Detail, p.CategoryID, p.SubcategoryID, p.PriceCents, p.Unit, p.UnitQuantity, p.UnitContentValue, p.UnitContentUnit, p.WeightKg, p.Origin, p.TaxCategoryID, p.MinimumStock); err != nil {
		return AdminProduct{}, mapWriteError("admin update", err)
	}
	result, err := getByID(ctx, tx, id)
	if err != nil {
		return AdminProduct{}, repositoryError("admin update read", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminProduct{}, repositoryError("admin update commit", err)
	}
	return result, nil
}
