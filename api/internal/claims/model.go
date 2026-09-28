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

// Claim est le dossier métier ouvert sur une quantité d'un OrderItem historique.
// Elle commence en OPEN et ne constitue encore ni un Credit Note ni un Replacement.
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

// La décision clôt la Claim en ACCEPTED ou REFUSED ; un ClaimOutcome décrit
// seulement la matérialisation choisie pour une acceptation.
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

type ReplacementStatus string

const (
	ReplacementStatusPending   ReplacementStatus = "PENDING"
	ReplacementStatusPrepared  ReplacementStatus = "PREPARED"
	ReplacementStatusDelivered ReplacementStatus = "DELIVERED"
)

func (status ReplacementStatus) Valid() bool {
	switch status {
	case ReplacementStatusPending, ReplacementStatusPrepared, ReplacementStatusDelivered:
		return true
	default:
		return false
	}
}

type ReplacementEventType string

const (
	ReplacementEventCreated   ReplacementEventType = "CREATED"
	ReplacementEventPrepared  ReplacementEventType = "PREPARED"
	ReplacementEventDelivered ReplacementEventType = "DELIVERED"
)

type ReplacementEvent struct {
	ID            int64
	ReplacementID int64
	EventType     ReplacementEventType
	AdminUserID   int64
	CreatedAt     time.Time
}

// Replacement est l'outcome logistique autonome d'une Claim acceptée. Il
// conserve l'identité issue de l'OrderItem et suit PENDING -> PREPARED ->
// DELIVERED sans modifier le statut terminal ACCEPTED de la Claim.
type Replacement struct {
	ID                     int64
	ClaimOutcomeID         int64
	ProductID              *int64
	ProductReference       string
	ProductName            string
	ProductUnit            string
	Quantity               orders.Quantity
	DeliveryAddress        string
	DeliveryPostalCode     string
	DeliveryLocality       string
	DeliveryCountry        string
	Status                 ReplacementStatus
	PlannedDeliveryDate    *time.Time
	CreatedByAdminUserID   int64
	CreatedAt              time.Time
	UpdatedAt              time.Time
	PreparedByAdminUserID  *int64
	PreparedAt             *time.Time
	DeliveredByAdminUserID *int64
	DeliveredAt            *time.Time
	Events                 []ReplacementEvent
}

type PrepareReplacementCommand struct {
	AdminUserID   int64
	ReplacementID int64
}

type DeliverReplacementCommand struct {
	AdminUserID   int64
	ReplacementID int64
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
	Summary     ClaimSummary
	Item        ClaimOrderItemSnapshot
	Events      []ClaimEvent
	Outcome     *ClaimOutcome
	CreditNote  *CreditNote
	Replacement *Replacement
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
	Page        int
	Limit       int
	Status      *ClaimStatus
	OrderID     *int64
	OrderNumber *string
}

type ClaimPage struct {
	Items []ClaimSummary
	Page  int
	Limit int
	Total int64
}
