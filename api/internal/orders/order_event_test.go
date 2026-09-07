package orders

import (
	"errors"
	"testing"
)

func TestOrderEventInputConstructors(t *testing.T) {
	before, _ := ParseQuantity("2.000")
	after, _ := ParseQuantity("2.500")
	addedInput, addedErr := NewItemAddedEventInput(1, 2, "REF", "Produit", after)
	updatedInput, updatedErr := NewItemUpdatedEventInput(1, 2, "REF", "Produit", before, after)
	removedInput, removedErr := NewItemRemovedEventInput(1, 2, "REF", "Produit", before)
	tests := []struct {
		name  string
		input OrderEventInput
	}{
		{"added", mustItemEventInput(t, addedInput, addedErr)},
		{"updated", mustItemEventInput(t, updatedInput, updatedErr)},
		{"removed", mustItemEventInput(t, removedInput, removedErr)},
		{"historical", OrderEventInput{EventType: OrderEventCreated}},
	}
	for _, test := range tests {
		if err := ValidateOrderEventInput(test.input); err != nil {
			t.Fatalf("%s refusé: %v", test.name, err)
		}
	}
}

func TestOrderEventInputRejectsIncoherentPayloads(t *testing.T) {
	before, _ := ParseQuantity("2.000")
	after, _ := ParseQuantity("2.500")
	base := OrderEventItemChange{OrderItemID: 1, ProductID: 2, ProductReference: "REF", ProductName: "Produit"}
	tests := []OrderEventInput{
		{EventType: OrderEventItemAdded},
		{EventType: OrderEventItemAdded, Item: &OrderEventItemChange{OrderItemID: 1, ProductID: 2, ProductReference: "", ProductName: "Produit", QuantityAfter: &after}},
		{EventType: OrderEventItemAdded, Item: &OrderEventItemChange{OrderItemID: 1, ProductID: 2, ProductReference: "REF", ProductName: "Produit", QuantityBefore: &before, QuantityAfter: &after}},
		{EventType: OrderEventItemUpdated, Item: &base},
		{EventType: OrderEventItemUpdated, Item: &OrderEventItemChange{OrderItemID: 1, ProductID: 2, ProductReference: "REF", ProductName: "Produit", QuantityBefore: &before, QuantityAfter: &before}},
		{EventType: OrderEventItemRemoved, Item: &OrderEventItemChange{OrderItemID: 1, ProductID: 2, ProductReference: "REF", ProductName: "Produit", QuantityBefore: &before, QuantityAfter: &after}},
		{EventType: OrderEventCreated, Item: &base},
		{EventType: OrderEventType("UNKNOWN")},
	}
	for index, input := range tests {
		if err := ValidateOrderEventInput(input); !errors.Is(err, ErrInvalidOrderEvent) {
			t.Fatalf("cas %d accepté: %v", index, err)
		}
	}
}

func mustItemEventInput(t *testing.T, input OrderEventInput, err error) OrderEventInput {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return input
}
