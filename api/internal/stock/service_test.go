package stock

import (
	"context"
	"errors"
	"testing"
)

type adjustmentRepositoryFunc func(context.Context, AdjustmentCommand) (Item, error)

func (function adjustmentRepositoryFunc) Adjust(ctx context.Context, command AdjustmentCommand) (Item, error) {
	return function(ctx, command)
}

func TestServiceParsesExactAdjustment(t *testing.T) {
	expected := "10"
	service := NewService(adjustmentRepositoryFunc(func(_ context.Context, command AdjustmentCommand) (Item, error) {
		if command.AdminUserID != 7 || command.ProductID != 9 || command.Quantity.PostgreSQLString() != "2.500" || command.ExpectedQuantity == nil || command.ExpectedQuantity.PostgreSQLString() != "10.000" || command.MovementType != MovementLoss {
			t.Fatalf("command=%+v", command)
		}
		return Item{ProductID: 9}, nil
	}))
	if _, err := service.AdjustStock(context.Background(), 7, 9, "2.500", &expected, MovementLoss); err != nil {
		t.Fatal(err)
	}
}

func TestServiceRejectsInvalidManualMovementType(t *testing.T) {
	service := NewService(adjustmentRepositoryFunc(func(context.Context, AdjustmentCommand) (Item, error) {
		t.Fatal("repository called")
		return Item{}, nil
	}))
	for _, movementType := range []string{"", MovementSale, MovementReplacement, "anything", "Réception"} {
		if _, err := service.AdjustStock(context.Background(), 1, 1, "1", nil, movementType); !errors.Is(err, ErrInvalidMovementType) {
			t.Fatalf("movement=%q err=%v", movementType, err)
		}
	}
}

func TestServiceRejectsInvalidAdjustmentBeforeRepository(t *testing.T) {
	service := NewService(adjustmentRepositoryFunc(func(context.Context, AdjustmentCommand) (Item, error) {
		t.Fatal("repository called")
		return Item{}, nil
	}))
	for _, input := range []string{"-1", "1.2345", "1e2", "1,5", "1000000000"} {
		if _, err := service.AdjustStock(context.Background(), 1, 1, input, nil, MovementAdjustment); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}
