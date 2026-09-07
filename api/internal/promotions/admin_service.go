package promotions

import (
	"context"
	"errors"
	"strings"
	"time"
)

type AdminRepository interface {
	ListAdmin(context.Context, AdminListInput) (AdminListResult, error)
	CreateAdmin(context.Context, AdminCreateInput) (Promotion, error)
	UpdateAdmin(context.Context, int64, AdminUpdateInput) (Promotion, error)
	DisableAdmin(context.Context, int64) error
	GetAdmin(context.Context, int64) (AdminPromotion, error)
	GetByProductID(context.Context, int64) (Promotion, error)
}

type AdminService struct {
	repository AdminRepository
	products   ProductReader
	now        func() time.Time
}

func NewAdminService(repository AdminRepository, products ProductReader) *AdminService {
	return &AdminService{repository: repository, products: products, now: time.Now}
}

func (s *AdminService) List(ctx context.Context, input AdminListInput) (AdminListResult, error) {
	if input.Page == 0 {
		input.Page = 1
	}
	if input.Limit == 0 {
		input.Limit = 40
	}
	if input.Page < 1 || input.Limit < 1 || input.Limit > 100 || len([]rune(input.Search)) > 100 || !validPromotionStatus(input.Status) {
		return AdminListResult{}, ErrInvalidPromotion
	}
	input.Now = s.now()
	return s.repository.ListAdmin(ctx, input)
}

func (s *AdminService) Create(ctx context.Context, input AdminCreateInput) (AdminPromotion, error) {
	if err := validateUpsert(UpsertInput{ProductID: input.ProductID,
		PromotionalPriceCents: input.PromotionalPriceCents, StartsAt: input.StartsAt,
		EndsAt: input.EndsAt, Active: input.Active}); err != nil {
		return AdminPromotion{}, err
	}
	product, err := s.products.GetByID(ctx, input.ProductID)
	if err != nil {
		return AdminPromotion{}, mapServiceError("admin create product", err)
	}
	if !product.Active {
		return AdminPromotion{}, ErrProductNotFound
	}
	if input.PromotionalPriceCents >= product.PriceCents {
		return AdminPromotion{}, ErrPromotionPriceConflict
	}
	p, err := s.repository.CreateAdmin(ctx, input)
	if err != nil {
		return AdminPromotion{}, mapAdminError(err)
	}
	return projectAdminPromotion(p, product.Reference, product.Name, product.PriceCents, s.now()), nil
}

func (s *AdminService) Update(ctx context.Context, id int64, input AdminUpdateInput) (AdminPromotion, error) {
	if id <= 0 {
		return AdminPromotion{}, ErrInvalidPromotion
	}
	if input.PromotionalPriceCents <= 0 || input.StartsAt != nil && input.EndsAt != nil && !input.EndsAt.After(*input.StartsAt) {
		return AdminPromotion{}, ErrInvalidPromotion
	}
	// La promotion existante détermine le produit : product_id reste immuable.
	current, err := s.repository.GetAdmin(ctx, id)
	if err != nil {
		return AdminPromotion{}, mapAdminError(err)
	}
	if input.PromotionalPriceCents >= current.NormalPriceCents {
		return AdminPromotion{}, ErrPromotionPriceConflict
	}
	p, err := s.repository.UpdateAdmin(ctx, id, input)
	if err != nil {
		return AdminPromotion{}, mapAdminError(err)
	}
	return projectAdminPromotion(p, current.ProductReference, current.ProductName, current.NormalPriceCents, s.now()), nil
}

func (s *AdminService) Disable(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalidPromotion
	}
	return mapAdminError(s.repository.DisableAdmin(ctx, id))
}

func validPromotionStatus(value string) bool {
	switch strings.ToUpper(value) {
	case "", PromotionStatusEffective, PromotionStatusScheduled, PromotionStatusExpired, PromotionStatusInactive:
		return true
	}
	return false
}
func mapAdminError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrPromotionExists) || errors.Is(err, ErrPromotionNotFound) || errors.Is(err, ErrPromotionPriceConflict) {
		return err
	}
	return serviceError("admin", err)
}
func projectAdminPromotion(p Promotion, ref, name string, normal int32, now time.Time) AdminPromotion {
	status := PromotionStatusEffective
	if !p.Active {
		status = PromotionStatusInactive
	} else if p.EndsAt != nil && !now.Before(*p.EndsAt) {
		status = PromotionStatusExpired
	} else if p.StartsAt != nil && now.Before(*p.StartsAt) {
		status = PromotionStatusScheduled
	}
	return AdminPromotion{Promotion: p, ProductReference: ref, ProductName: name, NormalPriceCents: normal, Status: status}
}
