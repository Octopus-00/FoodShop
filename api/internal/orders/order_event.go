package orders

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidOrderEvent = errors.New("invalid order event")

// OrderEventInput est la commande typée transmise au Repository. Item reste nil
// pour les six événements historiques et porte un snapshot pour les éditions.
type OrderEventInput struct {
	EventType OrderEventType
	Item      *OrderEventItemChange
}

func NewItemAddedEventInput(orderItemID, productID int64, reference, name string, after Quantity) (OrderEventInput, error) {
	input := OrderEventInput{EventType: OrderEventItemAdded, Item: &OrderEventItemChange{
		OrderItemID: orderItemID, ProductID: productID, ProductReference: reference,
		ProductName: name, QuantityAfter: copyQuantity(after),
	}}
	return input, validateOrderEventInput(input)
}

func NewItemUpdatedEventInput(orderItemID, productID int64, reference, name string, before, after Quantity) (OrderEventInput, error) {
	input := OrderEventInput{EventType: OrderEventItemUpdated, Item: &OrderEventItemChange{
		OrderItemID: orderItemID, ProductID: productID, ProductReference: reference,
		ProductName: name, QuantityBefore: copyQuantity(before), QuantityAfter: copyQuantity(after),
	}}
	return input, validateOrderEventInput(input)
}

func NewItemRemovedEventInput(orderItemID, productID int64, reference, name string, before Quantity) (OrderEventInput, error) {
	input := OrderEventInput{EventType: OrderEventItemRemoved, Item: &OrderEventItemChange{
		OrderItemID: orderItemID, ProductID: productID, ProductReference: reference,
		ProductName: name, QuantityBefore: copyQuantity(before),
	}}
	return input, validateOrderEventInput(input)
}

func ValidateOrderEventInput(input OrderEventInput) error {
	return validateOrderEventInput(input)
}

func validateOrderEventInput(input OrderEventInput) error {
	if !input.EventType.IsValid() {
		return ErrInvalidOrderEvent
	}
	if input.EventType != OrderEventItemAdded && input.EventType != OrderEventItemUpdated && input.EventType != OrderEventItemRemoved {
		if input.Item != nil {
			return ErrInvalidOrderEvent
		}
		return nil
	}
	item := input.Item
	if item == nil || item.OrderItemID <= 0 || item.ProductID <= 0 ||
		strings.TrimSpace(item.ProductReference) == "" || strings.TrimSpace(item.ProductName) == "" ||
		utf8.RuneCountInString(item.ProductReference) > 50 || utf8.RuneCountInString(item.ProductName) > 255 {
		return ErrInvalidOrderEvent
	}
	if item.QuantityBefore != nil && !validEventQuantity(*item.QuantityBefore) {
		return ErrInvalidOrderEvent
	}
	if item.QuantityAfter != nil && !validEventQuantity(*item.QuantityAfter) {
		return ErrInvalidOrderEvent
	}
	switch input.EventType {
	case OrderEventItemAdded:
		if item.QuantityBefore != nil || item.QuantityAfter == nil {
			return ErrInvalidOrderEvent
		}
	case OrderEventItemUpdated:
		if item.QuantityBefore == nil || item.QuantityAfter == nil || item.QuantityBefore.milliUnits == item.QuantityAfter.milliUnits {
			return ErrInvalidOrderEvent
		}
	case OrderEventItemRemoved:
		if item.QuantityBefore == nil || item.QuantityAfter != nil {
			return ErrInvalidOrderEvent
		}
	}
	return nil
}

func validEventQuantity(quantity Quantity) bool {
	return quantity.milliUnits > 0 && quantity.milliUnits <= maxWholeUnits*milliUnitsPerUnit+999
}

func copyQuantity(quantity Quantity) *Quantity {
	copy := quantity
	return &copy
}
