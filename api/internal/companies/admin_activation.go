package companies

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrCompanyAlreadyActive   = errors.New("company already active")
	ErrCompanyAlreadyInactive = errors.New("company already inactive")
)

type ActivationRepository interface {
	SetCompanyActive(context.Context, int64, time.Time, bool) error
}

type ActivationService struct{ repository ActivationRepository }

func NewActivationService(repository ActivationRepository) *ActivationService {
	return &ActivationService{repository: repository}
}

func (s *ActivationService) Deactivate(ctx context.Context, actor AdminActor, id int64, expected time.Time) error {
	return s.change(ctx, actor, id, expected, false)
}

func (s *ActivationService) Activate(ctx context.Context, actor AdminActor, id int64, expected time.Time) error {
	return s.change(ctx, actor, id, expected, true)
}

func (s *ActivationService) change(ctx context.Context, actor AdminActor, id int64, expected time.Time, active bool) error {
	if actor.UserID <= 0 || actor.Role != "ADMIN" {
		return ErrCompanyCreationForbidden
	}
	if id <= 0 || expected.IsZero() {
		return ErrInvalidCompany
	}
	err := s.repository.SetCompanyActive(ctx, id, expected, active)
	if err == nil || errors.Is(err, ErrCompanyNotFound) || errors.Is(err, ErrCompanyStale) ||
		errors.Is(err, ErrCompanyAlreadyActive) || errors.Is(err, ErrCompanyAlreadyInactive) {
		return err
	}
	return fmt.Errorf("companies: change active state: %w", err)
}
