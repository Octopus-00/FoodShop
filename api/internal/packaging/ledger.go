package packaging

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidMovement     = errors.New("invalid packaging movement")
	ErrCompanyNotFound     = errors.New("packaging company not found")
	ErrCompanyInactive     = errors.New("packaging company inactive")
	ErrPackagingTypeAbsent = errors.New("packaging type not found")
	ErrOpeningBalanceSet   = errors.New("opening balance already exists")
)

type LedgerRepository interface {
	ListBalance(context.Context, int64) ([]BalanceItem, error)
	ListMovements(context.Context, int64) ([]Movement, error)
	CreateManualMovement(context.Context, int64, int64, CreateMovementInput) (CreateMovementResult, error)
}

type LedgerManager interface {
	Balance(context.Context, int64) ([]BalanceItem, error)
	History(context.Context, int64) ([]Movement, error)
	Create(context.Context, int64, int64, CreateMovementInput) (CreateMovementResult, error)
}

type Service struct{ repository LedgerRepository }

func NewService(repository LedgerRepository) *Service { return &Service{repository: repository} }

func (service *Service) Balance(ctx context.Context, companyID int64) ([]BalanceItem, error) {
	if companyID <= 0 {
		return nil, ErrInvalidMovement
	}
	return service.repository.ListBalance(ctx, companyID)
}

func (service *Service) History(ctx context.Context, companyID int64) ([]Movement, error) {
	if companyID <= 0 {
		return nil, ErrInvalidMovement
	}
	return service.repository.ListMovements(ctx, companyID)
}

func (service *Service) Create(ctx context.Context, actorID, companyID int64, input CreateMovementInput) (CreateMovementResult, error) {
	// Ce ledger suit les emballages dus par une Company ; il est indépendant du
	// conditionnement Product PACKAGE_V2. RETURN reçoit une quantité positive à
	// la frontière puis le Repository l'enregistre comme un delta négatif.
	if actorID <= 0 || companyID <= 0 || input.PackagingTypeID <= 0 || input.OccurredAt.IsZero() {
		return CreateMovementResult{}, ErrInvalidMovement
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 {
		return CreateMovementResult{}, ErrInvalidMovement
	}
	input.Reason = reason
	switch input.MovementType {
	case MovementReturn:
		if input.Quantity == nil || *input.Quantity <= 0 || input.QuantityDelta != nil {
			return CreateMovementResult{}, ErrInvalidMovement
		}
	case MovementAdjustment, MovementOpeningBalance:
		if input.QuantityDelta == nil || *input.QuantityDelta == 0 || input.Quantity != nil {
			return CreateMovementResult{}, ErrInvalidMovement
		}
	default:
		return CreateMovementResult{}, ErrInvalidMovement
	}
	return service.repository.CreateManualMovement(ctx, actorID, companyID, input)
}
