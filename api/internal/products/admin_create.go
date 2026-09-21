package products

import (
	"context"
	"errors"

	"foodshop/api/internal/catalogaudience"
)

type adminCreateRepository interface {
	CreateAdmin(context.Context, CreateParams) (AdminProduct, error)
	ListAdminTaxCategories(context.Context) ([]TaxCategory, error)
}

func (s *Service) CreateAdminProduct(ctx context.Context, input CreateInput) (AdminProduct, error) {
	p, err := validateCreateProductOnly(input)
	if err != nil {
		return AdminProduct{}, err
	}
	if err = s.validateActiveCategoryPair(ctx, p.CategoryID, p.SubcategoryID); err != nil {
		return AdminProduct{}, err
	}
	tax, err := s.repository.GetTaxCategoryByID(ctx, p.TaxCategoryID)
	if err != nil {
		return AdminProduct{}, mapServiceError("create admin tax category", err)
	}
	if !tax.Active {
		return AdminProduct{}, ErrTaxCategoryInactive
	}
	repository, ok := s.repository.(adminCreateRepository)
	if !ok {
		return AdminProduct{}, serviceError("create admin dependencies", errors.New("admin create repository unavailable"))
	}
	result, err := repository.CreateAdmin(ctx, p)
	if err != nil {
		return AdminProduct{}, mapServiceError("create admin", err)
	}
	return result, nil
}

func validateCreateProductOnly(input CreateInput) (CreateParams, error) {
	reference, err := requiredText("reference", input.Reference, 50)
	if err != nil {
		return CreateParams{}, err
	}
	common, err := normalizeProductMutation(productMutationFromFields(catalogaudience.Individual, input.Name, input.Detail, input.CategoryID, input.SubcategoryID, input.PriceCents,
		input.Unit, input.UnitQuantity, input.UnitContentValue, input.UnitContentUnit, input.WeightKg,
		input.Origin, input.TaxCategoryID, input.MinimumStock, input.Active))
	if err != nil {
		return CreateParams{}, err
	}
	return CreateParams{Reference: reference, Name: common.Name, Detail: common.Detail,
		CategoryID: common.CategoryID, SubcategoryID: common.SubcategoryID, PriceCents: common.PriceCents,
		Unit: common.Unit, UnitQuantity: common.UnitQuantity, UnitContentValue: common.UnitContentValue,
		UnitContentUnit: common.UnitContentUnit, WeightKg: common.WeightKg, Origin: common.Origin,
		TaxCategoryID: common.TaxCategoryID, MinimumStock: common.MinimumStock, Active: common.Active}, nil
}

func (s *Service) validateActiveCategoryPair(ctx context.Context, categoryID, subcategoryID int64) error {
	return s.validateActiveCategoryPairForAudience(ctx, catalogaudience.Individual, categoryID, subcategoryID)
}

func (s *Service) validateActiveCategoryPairForAudience(ctx context.Context, audience catalogaudience.Audience, categoryID, subcategoryID int64) error {
	if categoryID <= 0 || subcategoryID <= 0 {
		return s.validateCategoryPair(ctx, categoryID, subcategoryID)
	}
	categoriesList, err := s.categories.List(ctx, audience)
	if err != nil {
		return serviceError("list categories", err)
	}
	foundCategory := false
	for _, category := range categoriesList {
		if category.ID == categoryID {
			foundCategory = true
			if !category.Active {
				return invalid("category_id", "must reference an active category")
			}
			break
		}
	}
	if !foundCategory {
		return ErrCategoryNotFound
	}
	subcategoriesList, err := s.subcategories.List(ctx, audience)
	if err != nil {
		return serviceError("list subcategories", err)
	}
	for _, subcategory := range subcategoriesList {
		if subcategory.ID == subcategoryID {
			if subcategory.CategoryID != categoryID {
				return ErrCategorySubcategoryMismatch
			}
			if !subcategory.Active {
				return invalid("subcategory_id", "must reference an active subcategory")
			}
			return nil
		}
	}
	return ErrSubcategoryNotFound
}

func (s *Service) ListAdminTaxCategories(ctx context.Context) ([]TaxCategory, error) {
	repository, ok := s.repository.(adminCreateRepository)
	if !ok {
		return nil, serviceError("admin tax dependencies", errors.New("admin create repository unavailable"))
	}
	result, err := repository.ListAdminTaxCategories(ctx)
	if err != nil {
		return nil, serviceError("admin tax categories", err)
	}
	return result, nil
}

func (r *Repository) CreateAdmin(ctx context.Context, params CreateParams) (AdminProduct, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminProduct{}, repositoryError("create admin begin", err)
	}
	defer tx.Rollback(ctx)
	product, err := scanProduct(tx.QueryRow(ctx, createProductSQL, createArgs(params)...))
	if err != nil {
		return AdminProduct{}, mapWriteError("create admin product", err)
	}
	created, err := getByID(ctx, tx, product.ID)
	if err != nil {
		return AdminProduct{}, repositoryError("create admin read", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminProduct{}, repositoryError("create admin commit", err)
	}
	return created, nil
}

func (r *Repository) ListAdminTaxCategories(ctx context.Context) ([]TaxCategory, error) {
	rows, err := r.db.Query(ctx, `SELECT id,name,rate::text,active FROM tax_categories ORDER BY LOWER(name),id`)
	if err != nil {
		return nil, repositoryError("admin tax categories", err)
	}
	defer rows.Close()
	result := []TaxCategory{}
	for rows.Next() {
		var item TaxCategory
		if err := rows.Scan(&item.ID, &item.Name, &item.Rate, &item.Active); err != nil {
			return nil, repositoryError("admin tax category scan", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, repositoryError("admin tax category rows", err)
	}
	return result, nil
}
