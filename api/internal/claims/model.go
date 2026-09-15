package claims

import (
	"time"

	"foodshop/api/internal/orders"
)

type ClaimReason string

const (
	ClaimReasonMissingProduct ClaimReason = "MISSING_PRODUCT"
	ClaimReasonWrongProduct   ClaimReason = "WRONG_PRODUCT"
	ClaimReasonQualityProblem ClaimReason = "QUALITY_PROBLEM"
	ClaimReasonWeightProblem  ClaimReason = "WEIGHT_PROBLEM"
	ClaimReasonDamagedProduct ClaimReason = "DAMAGED_PRODUCT"
	ClaimReasonOther          ClaimReason = "OTHER"
)

func (reason ClaimReason) Valid() bool {
	switch reason {
	case ClaimReasonMissingProduct, ClaimReasonWrongProduct, ClaimReasonQualityProblem,
		ClaimReasonWeightProblem, ClaimReasonDamagedProduct, ClaimReasonOther:
		return true
	default:
		return false
	}
}

type ClaimStatus string

const (
	ClaimStatusOpen     ClaimStatus = "OPEN"
	ClaimStatusAccepted ClaimStatus = "ACCEPTED"
	ClaimStatusRefused  ClaimStatus = "REFUSED"
)

func (status ClaimStatus) Valid() bool {
	switch status {
	case ClaimStatusOpen, ClaimStatusAccepted, ClaimStatusRefused:
		return true
	default:
		return false
	}
}

type ClaimEventType string

const (
	ClaimEventCreated  ClaimEventType = "CREATED"
	ClaimEventAccepted ClaimEventType = "ACCEPTED"
	ClaimEventRefused  ClaimEventType = "REFUSED"
)

type ClaimOutcomeType string

const (
	ClaimOutcomeCreditNote  ClaimOutcomeType = "CREDIT_NOTE"
	ClaimOutcomeReplacement ClaimOutcomeType = "REPLACEMENT"
)

func (outcomeType ClaimOutcomeType) Valid() bool {
	switch outcomeType {
	case ClaimOutcomeCreditNote, ClaimOutcomeReplacement:
		return true
	default:
		return false
	}
}

type Claim struct {
	ID                    int64
	OrderID               int64
	OrderItemID           int64
	Reason                ClaimReason
	Description           *string
	Status                ClaimStatus
	ClaimedQuantity       orders.Quantity
	CreatedByAdminUserID  int64
	CreatedAt             time.Time
	UpdatedAt             time.Time
	ResolvedAt            *time.Time
	ResolvedByAdminUserID *int64
	DecisionComment       *string
}

type ClaimEvent struct {
	ID                   int64
	ClaimID              int64
	EventType            ClaimEventType
	CreatedByAdminUserID int64
	CreatedAt            time.Time
}

type ClaimOutcome struct {
	ID                   int64
	ClaimID              int64
	OutcomeType          ClaimOutcomeType
	CreatedAt            time.Time
	CreatedByAdminUserID int64
}

type CreditNote struct {
	ID                   int64
	ClaimOutcomeID       int64
	SourceInvoiceID      int64
	OwnerUserID          *int64
	OwnerCompanyID       *int64
	InitialAmount        orders.Cents
	RemainingAmount      orders.Cents
	CreatedByAdminUserID int64
	CreatedAt            time.Time
}

type ClaimSummary struct {
	Claim            Claim
	OrderNumber      string
	CustomerUserID   int64
	CompanyID        *int64
	CreatedByUserID  int64
	CustomerNumber   *string
	CustomerName     *string
	CustomerEmail    *string
	CustomerPhone    *string
	ProductReference string
	ProductName      string
	ProductUnit      string
	OrderedQuantity  orders.Quantity
}

type ClaimOrderItemSnapshot struct {
	ProductReference string
	ProductName      string
	ProductDetail    *string
	ProductOrigin    *string
	ProductUnit      string
	OrderedQuantity  orders.Quantity
	UnitPriceCents   orders.UnitPriceCents
	VATRate          orders.VATRate
	LineHTExactCents string
	LineTotalCents   string
}

type ClaimDetail struct {
	Summary    ClaimSummary
	Item       ClaimOrderItemSnapshot
	Events     []ClaimEvent
	Outcome    *ClaimOutcome
	CreditNote *CreditNote
}

type CreateClaimCommand struct {
	AdminUserID     int64
	OrderID         int64
	OrderItemID     int64
	ClaimedQuantity string
	Reason          ClaimReason
	Description     *string
}

type AcceptClaimCommand struct {
	AdminUserID     int64
	ClaimID         int64
	OutcomeType     ClaimOutcomeType
	DecisionComment *string
}

type RefuseClaimCommand struct {
	AdminUserID     int64
	ClaimID         int64
	DecisionComment *string
}

type ClaimFilter struct {
	Page    int
	Limit   int
	Status  *ClaimStatus
	OrderID *int64
}

type ClaimPage struct {
	Items []ClaimSummary
	Page  int
	Limit int
	Total int64
}
