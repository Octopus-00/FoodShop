package packaging

import (
	"context"
	"errors"
	"testing"
	"time"
)

type ledgerRepositoryStub struct {
	createInput CreateMovementInput
	createErr   error
}

func (stub *ledgerRepositoryStub) ListBalance(context.Context, int64) ([]BalanceItem, error) {
	return []BalanceItem{}, nil
}

func (stub *ledgerRepositoryStub) ListMovements(context.Context, int64) ([]Movement, error) {
	return []Movement{}, nil
}

func (stub *ledgerRepositoryStub) CreateManualMovement(_ context.Context, _, _ int64, input CreateMovementInput) (CreateMovementResult, error) {
	stub.createInput = input
	return CreateMovementResult{}, stub.createErr
}

func TestServiceValidatesManualMovementKinds(t *testing.T) {
	now := time.Now()
	positive, negative, zero := int64(5), int64(-3), int64(0)
	valid := []CreateMovementInput{
		{PackagingTypeID: 1, MovementType: MovementReturn, Quantity: &positive, OccurredAt: now, Reason: " Retour physique "},
		{PackagingTypeID: 1, MovementType: MovementAdjustment, QuantityDelta: &positive, OccurredAt: now, Reason: "Correction"},
		{PackagingTypeID: 1, MovementType: MovementAdjustment, QuantityDelta: &negative, OccurredAt: now, Reason: "Correction"},
		{PackagingTypeID: 1, MovementType: MovementOpeningBalance, QuantityDelta: &negative, OccurredAt: now, Reason: "Solde initial"},
	}
	for _, input := range valid {
		stub := &ledgerRepositoryStub{}
		if _, err := NewService(stub).Create(context.Background(), 9, 7, input); err != nil {
			t.Fatalf("valid input %+v: %v", input, err)
		}
		if stub.createInput.Reason != "Retour physique" && stub.createInput.Reason != input.Reason {
			t.Fatalf("reason=%q", stub.createInput.Reason)
		}
	}
	invalid := []CreateMovementInput{
		{},
		{PackagingTypeID: 1, MovementType: "DELIVERY", Quantity: &positive, OccurredAt: now, Reason: "x"},
		{PackagingTypeID: 1, MovementType: MovementReturn, Quantity: &zero, OccurredAt: now, Reason: "x"},
		{PackagingTypeID: 1, MovementType: MovementReturn, Quantity: &positive, QuantityDelta: &negative, OccurredAt: now, Reason: "x"},
		{PackagingTypeID: 1, MovementType: MovementAdjustment, QuantityDelta: &zero, OccurredAt: now, Reason: "x"},
		{PackagingTypeID: 1, MovementType: MovementOpeningBalance, QuantityDelta: &positive, OccurredAt: now, Reason: " "},
	}
	for _, input := range invalid {
		if _, err := NewService(&ledgerRepositoryStub{}).Create(context.Background(), 9, 7, input); !errors.Is(err, ErrInvalidMovement) {
			t.Fatalf("invalid input %+v: %v", input, err)
		}
	}
}

func TestServiceRejectsInvalidReadIdentifiers(t *testing.T) {
	service := NewService(&ledgerRepositoryStub{})
	if _, err := service.Balance(context.Background(), 0); !errors.Is(err, ErrInvalidMovement) {
		t.Fatalf("balance error=%v", err)
	}
	if _, err := service.History(context.Background(), -1); !errors.Is(err, ErrInvalidMovement) {
		t.Fatalf("history error=%v", err)
	}
}
