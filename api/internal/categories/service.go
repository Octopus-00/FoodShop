package categories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
)

var (
	ErrInvalidCategoryName    = errors.New("invalid category name")
	ErrInvalidCategoryVersion = errors.New("invalid category version")
	ErrInvalidCategoryOrder   = errors.New("invalid category order")
	ErrCategoryOrderConflict  = errors.New("category order conflict")
)

type CategoryRepository interface {
	Create(context.Context, catalogaudience.Audience, string, bool) (Category, error)
	List(context.Context, catalogaudience.Audience) ([]Category, error)
	Update(context.Context, catalogaudience.Audience, int64, string, bool, time.Time) (Category, error)
	Delete(context.Context, catalogaudience.Audience, int64, time.Time) error
	Reorder(context.Context, catalogaudience.Audience, []int64) ([]Category, error)
}

func (s *Service) Reorder(ctx context.Context, audience catalogaudience.Audience, ids []int64) ([]Category, error) {
	// La liste représente l'ordre complet persistant de cette audience, pas un tri
	// local du client. Doublons et omissions seront refusés avant le remplacement.
	if len(ids) == 0 {
		return nil, ErrInvalidCategoryOrder
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, ErrInvalidCategoryOrder
		}
		if _, exists := seen[id]; exists {
			return nil, ErrInvalidCategoryOrder
		}
		seen[id] = struct{}{}
	}
	values, err := s.repo.Reorder(ctx, audience, ids)
	if err != nil {
		return nil, serviceError("reorder", err)
	}
	return values, nil
}

type Service struct{ repo CategoryRepository }

func NewService(repo CategoryRepository) *Service { return &Service{repo: repo} }

func normalizeCategoryName(name string) (string, error) {
	normalized := strings.Trim(name, " ")
	if !utf8.ValidString(normalized) || normalized == "" || utf8.RuneCountInString(normalized) > 255 {
		return "", ErrInvalidCategoryName
	}
	return normalized, nil
}

func (s *Service) Create(ctx context.Context, audience catalogaudience.Audience, name string, active bool) (Category, error) {
	normalized, err := normalizeCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	value, err := s.repo.Create(ctx, audience, normalized, active)
	if err != nil {
		return Category{}, serviceError("create", err)
	}
	return value, nil
}

func (s *Service) List(ctx context.Context, audience catalogaudience.Audience) ([]Category, error) {
	values, err := s.repo.List(ctx, audience)
	if err != nil {
		return nil, serviceError("list", err)
	}
	return values, nil
}

func (s *Service) Update(ctx context.Context, audience catalogaudience.Audience, id int64, name string, active bool, expected time.Time) (Category, error) {
	if expected.IsZero() {
		return Category{}, ErrInvalidCategoryVersion
	}
	normalized, err := normalizeCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	value, err := s.repo.Update(ctx, audience, id, normalized, active, expected)
	if err != nil {
		return Category{}, serviceError("update", err)
	}
	return value, nil
}

func (s *Service) Delete(ctx context.Context, audience catalogaudience.Audience, id int64, expected time.Time) error {
	if expected.IsZero() {
		return ErrInvalidCategoryVersion
	}
	if err := s.repo.Delete(ctx, audience, id, expected); err != nil {
		return serviceError("delete", err)
	}
	return nil
}

type serviceCause struct{ cause error }

func (e serviceCause) Error() string { return "internal failure" }
func (e serviceCause) Unwrap() error { return e.cause }

func serviceError(operation string, cause error) error {
	return fmt.Errorf("categories service: %s: %w", operation, serviceCause{cause: cause})
}
