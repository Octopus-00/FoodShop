package promotions

import (
	"context"
	"errors"
	"strings"
	"time"

	"foodshop/api/internal/catalogaudience"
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

type audienceAdminRepository interface {
	ListAdminForAudience(context.Context, AdminListInput) (AdminListResult, error)
	CreateAdminForAudience(context.Context, AdminCreateInput) (AdminPromotion, error)
	UpdateAdminForAudience(context.Context, catalogaudience.Audience, int64, AdminUpdateInput) (AdminPromotion, error)
	DisableAdminForAudience(context.Context, catalogaudience.Audience, int64) error
}

func NewAdminService(repository AdminRepository, products ProductReader) *AdminService {
	return &AdminService{repository: repository, products: products, now: time.Now}
}

func (s *AdminService) ListForAudience(ctx context.Context, audience catalogaudience.Audience, input AdminListInput) (AdminListResult, error) {
	input.Audience = audience
	return s.List(ctx, input)
}

func (s *AdminService) CreateForAudience(ctx context.Context, audience catalogaudience.Audience, input AdminCreateInput) (AdminPromotion, error) {
	input.Audience = audience
	return s.Create(ctx, input)
}

func (s *AdminService) UpdateForAudience(ctx context.Context, audience catalogaudience.Audience, id int64, input AdminUpdateInput) (AdminPromotion, error) {
	input.Audience = audience
	return s.Update(ctx, id, input)
}

func (s *AdminService) List(ctx context.Context, input AdminListInput) (AdminListResult, error) {
	if input.Audience != "" && !catalogaudience.Valid(input.Audience) {
		return AdminListResult{}, ErrInvalidPromotion
	}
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
	if input.Audience != "" {
		if repository, ok := s.repository.(audienceAdminRepository); ok {
			return repository.ListAdminForAudience(ctx, input)
		}
	}
	return s.repository.ListAdmin(ctx, input)
}

func (s *AdminService) Create(ctx context.Context, input AdminCreateInput) (AdminPromotion, error) {
	if err := validateUpsert(UpsertInput{ProductID: input.ProductID,
		PromotionalPriceCents: input.PromotionalPriceCents, MinimumQuantity: input.MinimumQuantity, StartsAt: input.StartsAt,
		EndsAt: input.EndsAt, Active: input.Active}); err != nil {
		return AdminPromotion{}, err
	}
	if input.Audience != "" {
		if !catalogaudience.Valid(input.Audience) {
			return AdminPromotion{}, ErrInvalidPromotion
		}
		repository, ok := s.repository.(audienceAdminRepository)
		if !ok {
			return AdminPromotion{}, serviceError("admin audience", errors.New("audience repository unavailable"))
		}
		item, err := repository.CreateAdminForAudience(ctx, input)
		if err != nil {
			return AdminPromotion{}, mapAdminError(err)
		}
		return projectAdminPromotion(item.Promotion, item.ProductReference, item.ProductName, item.NormalPriceCents, s.now()), nil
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
	if input.PromotionalPriceCents <= 0 || input.MinimumQuantity != nil && *input.MinimumQuantity <= 0 ||
		input.StartsAt != nil && input.EndsAt != nil && !input.EndsAt.After(*input.StartsAt) {
		return AdminPromotion{}, ErrInvalidPromotion
	}
	if input.Audience != "" {
		if !catalogaudience.Valid(input.Audience) {
			return AdminPromotion{}, ErrInvalidPromotion
		}
		repository, ok := s.repository.(audienceAdminRepository)
		if !ok {
			return AdminPromotion{}, serviceError("admin audience", errors.New("audience repository unavailable"))
		}
		item, err := repository.UpdateAdminForAudience(ctx, input.Audience, id, input)
		if err != nil {
			return AdminPromotion{}, mapAdminError(err)
		}
		return projectAdminPromotion(item.Promotion, item.ProductReference, item.ProductName, item.NormalPriceCents, s.now()), nil
	}
	// La promotion existante détermine le produit : product_id reste immuable.
	current, err := s.repository.GetAdmin(ctx, id)
	if err != nil {
		return AdminPromotion{}, mapAdminError(err)
	}
	if input.PromotionalPriceCents >= current.NormalPriceCents {
		return AdminPromotion{}, ErrPromotionPriceConflict
	}
	if !input.MinimumQuantityPresent && input.MinimumQuantity == nil {
		input.MinimumQuantity = current.MinimumQuantity
	}
	p, err := s.repository.UpdateAdmin(ctx, id, input)
	if err != nil {
		return AdminPromotion{}, mapAdminError(err)
	}
	return projectAdminPromotion(p, current.ProductReference, current.ProductName, current.NormalPriceCents, s.now()), nil
}

func (s *AdminService) DisableForAudience(ctx context.Context, audience catalogaudience.Audience, id int64) error {
	if !catalogaudience.Valid(audience) || id <= 0 {
		return ErrInvalidPromotion
	}
	repository, ok := s.repository.(audienceAdminRepository)
	if !ok {
		return serviceError("admin audience", errors.New("audience repository unavailable"))
	}
	return mapAdminError(repository.DisableAdminForAudience(ctx, audience, id))
}

func (s *AdminService) Disable(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalidPromotion
	}
	return mapAdminError(s.repository.DisableAdmin(ctx, id))
}

func validPromotionStatus(value string) bool {
	switch strings.ToUpper(value) {
	case "", PromotionStatusNone, PromotionStatusEffective, PromotionStatusScheduled, PromotionStatusExpired, PromotionStatusInactive:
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
	// active décrit la configuration persistée ; Status décrit son effet temporel
	// à now. Cette projection ne modifie donc jamais la Promotion en l'expirant.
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
