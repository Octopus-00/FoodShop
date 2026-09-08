package users

import (
	"context"
	"errors"
	"time"
)

var (
	ErrAdminUserAlreadyActive   = errors.New("admin user already active")
	ErrAdminUserAlreadyInactive = errors.New("admin user already inactive")
	ErrCannotDeactivateSelf     = errors.New("cannot deactivate self")
	ErrLastActiveAdmin          = errors.New("last active admin")
)

type AdminActivationRepository interface {
	SetAdminUserActive(context.Context, int64, time.Time, bool) error
}

type AdminActivationService struct{ repository AdminActivationRepository }

func NewAdminActivationService(repository AdminActivationRepository) *AdminActivationService {
	return &AdminActivationService{repository: repository}
}

func (s *AdminActivationService) Deactivate(ctx context.Context, actor AdminCreateActor, targetID int64, expected time.Time) error {
	if actor.UserID <= 0 || actor.Role != RoleAdmin {
		return ErrAdminUserForbidden
	}
	if targetID <= 0 || expected.IsZero() {
		return ErrInvalidAdminUser
	}
	if actor.UserID == targetID {
		return ErrCannotDeactivateSelf
	}
	err := s.repository.SetAdminUserActive(ctx, targetID, expected, false)
	if err == nil {
		return nil
	}
	return mapAdminDetailError("deactivate", err)
}

func (s *AdminActivationService) Activate(ctx context.Context, actor AdminCreateActor, targetID int64, expected time.Time) error {
	if actor.UserID <= 0 || actor.Role != RoleAdmin {
		return ErrAdminUserForbidden
	}
	if targetID <= 0 || expected.IsZero() {
		return ErrInvalidAdminUser
	}
	err := s.repository.SetAdminUserActive(ctx, targetID, expected, true)
	if err == nil {
		return nil
	}
	return mapAdminDetailError("activate", err)
}
