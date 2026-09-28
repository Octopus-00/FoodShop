package packaging

import "time"

// Type décrit un emballage consigné configurable. La valeur en centimes reste
// informative : elle n'entre jamais dans les totaux commerciaux d'une commande.
type Type struct {
	ID             int64
	Name           string
	UnitValueCents int32
	Active         bool
	SortOrder      int32
}

// BalanceItem n'est pas un solde persisté : le Repository le recalcule comme
// somme du ledger pour une Company et un type d'emballage.
type BalanceItem struct {
	PackagingTypeID int64
	Name            string
	UnitValueCents  int32
	Active          bool
	SortOrder       int32
	Balance         string
}

type MovementType string

const (
	MovementReturn         MovementType = "RETURN"
	MovementAdjustment     MovementType = "ADJUSTMENT"
	MovementOpeningBalance MovementType = "OPENING_BALANCE"
)

type Movement struct {
	ID                int64
	PackagingTypeID   int64
	PackagingTypeName string
	MovementType      MovementType
	QuantityDelta     string
	OccurredAt        time.Time
	OrderID           *int64
	Reason            *string
	CreatedByUserID   int64
	CreatedAt         time.Time
}

type CreateMovementInput struct {
	PackagingTypeID int64
	MovementType    MovementType
	Quantity        *int64
	QuantityDelta   *int64
	OccurredAt      time.Time
	Reason          string
}

type CreateMovementResult struct {
	Movement Movement
	Balance  string
}
