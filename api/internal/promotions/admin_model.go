package promotions

import "time"

import "foodshop/api/internal/catalogaudience"

const (
	PromotionStatusEffective = "EFFECTIVE"
	PromotionStatusScheduled = "SCHEDULED"
	PromotionStatusExpired   = "EXPIRED"
	PromotionStatusInactive  = "INACTIVE"
)

type AdminPromotion struct {
	Promotion
	ProductReference string
	ProductName      string
	NormalPriceCents int32
	Status           string
}

type AdminListInput struct {
	Audience    catalogaudience.Audience
	Page, Limit int
	Search      string
	Status      string
	Now         time.Time
}

type AdminListResult struct {
	Items []AdminPromotion
	Total int64
}

type AdminCreateInput struct {
	Audience              catalogaudience.Audience
	ProductID             int64
	PromotionalPriceCents int32
	Active                bool
	StartsAt, EndsAt      *time.Time
}

type AdminUpdateInput struct {
	Audience              catalogaudience.Audience
	PromotionalPriceCents int32
	Active                bool
	StartsAt, EndsAt      *time.Time
}
