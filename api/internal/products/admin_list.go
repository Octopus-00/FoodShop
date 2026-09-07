package products

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type AdminListInput struct {
	Search                    string
	Page, Limit               int
	Active                    *bool
	CategoryID, SubcategoryID *int64
}

type AdminProductSummary struct {
	ID, CategoryID, SubcategoryID, TaxCategoryID int64
	Reference, Name, Unit, MinimumStock, TaxRate string
	Detail, Origin, StockQuantity                *string
	CategoryName, SubcategoryName                string
	CategoryActive, SubcategoryActive, Active    bool
	PriceCents                                   int32
	Critical, ImageAvailable, PromotionExists    bool
	PromotionStatus                              string
	UpdatedAt                                    time.Time
}

type AdminProductPage struct {
	Items []AdminProductSummary
	Total int64
}

type AdminTaxonomyCategory struct {
	ID     int64
	Name   string
	Active bool
}

type AdminTaxonomySubcategory struct {
	ID, CategoryID int64
	Name           string
	Active         bool
}

type AdminTaxonomy struct {
	Categories    []AdminTaxonomyCategory
	Subcategories []AdminTaxonomySubcategory
}

type adminListRepository interface {
	ListAdmin(context.Context, AdminListInput, time.Time) (AdminProductPage, error)
	ListAdminTaxonomy(context.Context) (AdminTaxonomy, error)
}

func (s *Service) ListAdmin(ctx context.Context, input AdminListInput, now time.Time) (AdminProductPage, error) {
	if input.Page == 0 {
		input.Page = 1
	}
	if input.Limit == 0 {
		input.Limit = 40
	}
	input.Search = strings.TrimSpace(input.Search)
	if input.Page < 1 || input.Limit < 1 || input.Limit > 100 || utf8.RuneCountInString(input.Search) > 100 ||
		(input.CategoryID != nil && *input.CategoryID <= 0) || (input.SubcategoryID != nil && *input.SubcategoryID <= 0) {
		return AdminProductPage{}, invalid("query", "is invalid")
	}
	repository, ok := s.repository.(adminListRepository)
	if !ok {
		return AdminProductPage{}, serviceError("admin list dependencies", errors.New("admin list repository unavailable"))
	}
	result, err := repository.ListAdmin(ctx, input, now)
	if err != nil {
		return AdminProductPage{}, serviceError("admin list", err)
	}
	return result, nil
}

func (s *Service) ListAdminTaxonomy(ctx context.Context) (AdminTaxonomy, error) {
	repository, ok := s.repository.(adminListRepository)
	if !ok {
		return AdminTaxonomy{}, serviceError("admin taxonomy dependencies", errors.New("admin list repository unavailable"))
	}
	result, err := repository.ListAdminTaxonomy(ctx)
	if err != nil {
		return AdminTaxonomy{}, serviceError("admin taxonomy", err)
	}
	return result, nil
}
