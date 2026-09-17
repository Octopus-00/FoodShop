package promotions

import "time"

import "foodshop/api/internal/catalogaudience"

const (
	PromotionStatusNone      = "NONE"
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

// AdminPromotionListItem represents one publication in the catalog managed by
// the Admin. Promotion is nil when the publication has no configured
// promotion yet.
type AdminPromotionListItem struct {
	ProductID                     int64
	ProductReference, ProductName string
	CategoryName, SubcategoryName string
	NormalPriceCents              int32
	Promotion                     *Promotion
	Status                        string
}

type AdminListInput struct {
	Audience    catalogaudience.Audience
	Page, Limit int
	Search      string
	Status      string
	Now         time.Time
}

type AdminListResult struct {
	Items []AdminPromotionListItem
	Total int64
}

type AdminCreateInput struct {
	Audience              catalogaudience.Audience
	ProductID             int64
	PromotionalPriceCents int32
	MinimumQuantity       *int32
	Active                bool
	StartsAt, EndsAt      *time.Time
}

type AdminUpdateInput struct {
	Audience               catalogaudience.Audience
	PromotionalPriceCents  int32
	MinimumQuantity        *int32
	MinimumQuantityPresent bool
	Active                 bool
	StartsAt, EndsAt       *time.Time
}
