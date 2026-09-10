package categories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidCategoryName    = errors.New("invalid category name")
	ErrInvalidCategoryVersion = errors.New("invalid category version")
)

type CategoryRepository interface {
	Create(context.Context, string, bool) (Category, error)
	List(context.Context) ([]Category, error)
	Update(context.Context, int64, string, bool, time.Time) (Category, error)
	Delete(context.Context, int64, time.Time) error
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

func (s *Service) Create(ctx context.Context, name string, active bool) (Category, error) {
	normalized, err := normalizeCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	value, err := s.repo.Create(ctx, normalized, active)
	if err != nil {
		return Category{}, serviceError("create", err)
	}
	return value, nil
}

func (s *Service) List(ctx context.Context) ([]Category, error) {
	values, err := s.repo.List(ctx)
	if err != nil {
		return nil, serviceError("list", err)
	}
	return values, nil
}

func (s *Service) Update(ctx context.Context, id int64, name string, active bool, expected time.Time) (Category, error) {
	if expected.IsZero() {
		return Category{}, ErrInvalidCategoryVersion
	}
	normalized, err := normalizeCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	value, err := s.repo.Update(ctx, id, normalized, active, expected)
	if err != nil {
		return Category{}, serviceError("update", err)
	}
	return value, nil
}

func (s *Service) Delete(ctx context.Context, id int64, expected time.Time) error {
	if expected.IsZero() {
		return ErrInvalidCategoryVersion
	}
	if err := s.repo.Delete(ctx, id, expected); err != nil {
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
