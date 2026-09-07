package stock

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrProductNotFound = errors.New("stock product not found")
	ErrStockConflict   = errors.New("stock adjustment conflict")
	ErrInvalidReason   = errors.New("invalid stock adjustment reason")
)

type Service struct{ repository AdjustmentRepository }

func NewService(repository AdjustmentRepository) *Service { return &Service{repository: repository} }

func (service *Service) AdjustStock(ctx context.Context, adminUserID, productID int64, quantityText string, expectedText *string, reason string) (Item, error) {
	if strings.TrimSpace(reason) != reason || len([]rune(reason)) < 1 || len([]rune(reason)) > 255 {
		return Item{}, ErrInvalidReason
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
	return service.repository.Adjust(ctx, AdjustmentCommand{AdminUserID: adminUserID, ProductID: productID, Quantity: quantity, ExpectedQuantity: expected, Reason: reason})
}
