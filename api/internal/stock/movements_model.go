package stock

import (
	"context"
	"time"
)

const (
	MovementReceipt     = "RECEIPT"
	MovementSale        = "SALE"
	MovementAdjustment  = "ADJUSTMENT"
	MovementLoss        = "LOSS"
	MovementReturn      = "RETURN"
	MovementReplacement = "REPLACEMENT"
)

type MovementOrder struct {
	ID          int64
	OrderNumber string
}

// Movement est le journal historique d'une variation, distinct du Stock courant.
// SALE et REPLACEMENT sont créés par leurs workflows métier ; les autres types
// peuvent provenir d'un ajustement Admin selon les règles du Service Stock.
type Movement struct {
	ID                                      int64
	ProductID, CreatedBy, OrderItemID       *int64
	ProductReference, ProductName           string
	MovementType                            string
	Quantity, QuantityBefore, QuantityAfter string
	Reason, ActorName, ActorEmail           *string
	CreatedAt                               time.Time
	Order                                   *MovementOrder
}

type MovementQuery struct {
	Page, Limit int
	Type        string
	ProductID   *int64
	Search      string
}

type MovementPage struct {
	Items       []Movement
	Page, Limit int
	Total       int64
}

type MovementReader interface {
	ListMovements(context.Context, MovementQuery) (MovementPage, error)
}

func validMovementType(value string) bool {
	switch value {
	case "", MovementReceipt, MovementSale, MovementAdjustment, MovementLoss, MovementReturn, MovementReplacement:
		return true
	default:
		return false
	}
}
