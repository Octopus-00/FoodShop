package stock

import (
	"context"
	"errors"
)

var (
	ErrProductNotFound     = errors.New("stock product not found")
	ErrStockConflict       = errors.New("stock adjustment conflict")
	ErrInvalidMovementType = errors.New("invalid stock movement type")
	ErrInvalidDirection    = errors.New("invalid stock movement direction")
)

type Service struct{ repository AdjustmentRepository }

func NewService(repository AdjustmentRepository) *Service { return &Service{repository: repository} }

func (service *Service) AdjustStock(ctx context.Context, adminUserID, productID int64, quantityText string, expectedText *string, movementType string) (Item, error) {
	// L'API reçoit le nouveau stock courant, pas un delta. Le type choisi impose
	// ensuite le sens du changement ; SALE et REPLACEMENT restent réservés aux
	// workflows Orders/Claims qui portent leurs propres sources historiques.
	if !validManualMovementType(movementType) {
		return Item{}, ErrInvalidMovementType
	}
	quantity, err := ParseQuantity(quantityText)
	if err != nil {
		return Item{}, err
	}
	var expected *Quantity
	if expectedText != nil {
		parsed, err := ParseQuantity(*expectedText)
		if err != nil {
			return Item{}, err
		}
		expected = &parsed
	}
	return service.repository.Adjust(ctx, AdjustmentCommand{AdminUserID: adminUserID, ProductID: productID, Quantity: quantity, ExpectedQuantity: expected, MovementType: movementType})
}

func validManualMovementType(value string) bool {
	switch value {
	case MovementReceipt, MovementAdjustment, MovementLoss, MovementReturn:
		return true
	default:
		return false
	}
}
