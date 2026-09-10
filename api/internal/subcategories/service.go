package subcategories

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
)

var (
	ErrInvalidSubcategoryName    = errors.New("invalid subcategory name")
	ErrInvalidSubcategoryVersion = errors.New("invalid subcategory version")
)

type SubcategoryRepository interface {
	Create(context.Context, catalogaudience.Audience, int64, string, bool) (Subcategory, error)
	List(context.Context, catalogaudience.Audience) ([]Subcategory, error)
	Update(context.Context, catalogaudience.Audience, int64, int64, string, bool, time.Time) (Subcategory, error)
	Delete(context.Context, catalogaudience.Audience, int64, time.Time) error
}
type Service struct{ repository SubcategoryRepository }

func NewService(repository SubcategoryRepository) *Service { return &Service{repository} }
func normalizeSubcategoryName(name string) (string, error) {
	normalized := strings.Trim(name, " ")
	if !utf8.ValidString(normalized) || normalized == "" || utf8.RuneCountInString(normalized) > 255 {
		return "", ErrInvalidSubcategoryName
	}
	return normalized, nil
}
func (s *Service) Create(ctx context.Context, audience catalogaudience.Audience, categoryID int64, name string, active bool) (Subcategory, error) {
	normalized, err := normalizeSubcategoryName(name)
	if err != nil {
		return Subcategory{}, err
	}
	return s.repository.Create(ctx, audience, categoryID, normalized, active)
}
func (s *Service) List(ctx context.Context, audience catalogaudience.Audience) ([]Subcategory, error) {
	return s.repository.List(ctx, audience)
}
func (s *Service) Update(ctx context.Context, audience catalogaudience.Audience, id, categoryID int64, name string, active bool, expected time.Time) (Subcategory, error) {
	if expected.IsZero() {
		return Subcategory{}, ErrInvalidSubcategoryVersion
	}
	normalized, err := normalizeSubcategoryName(name)
	if err != nil {
		return Subcategory{}, err
	}
	return s.repository.Update(ctx, audience, id, categoryID, normalized, active, expected)
}
func (s *Service) Delete(ctx context.Context, audience catalogaudience.Audience, id int64, expected time.Time) error {
	if expected.IsZero() {
		return ErrInvalidSubcategoryVersion
	}
	return s.repository.Delete(ctx, audience, id, expected)
}
