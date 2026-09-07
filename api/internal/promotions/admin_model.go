package promotions

import "time"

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
	ProductID             int64
	PromotionalPriceCents int32
	Active                bool
	StartsAt, EndsAt      *time.Time
}

type AdminUpdateInput struct {
	PromotionalPriceCents int32
	Active                bool
	StartsAt, EndsAt      *time.Time
}
