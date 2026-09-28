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
	ErrInvalidSubcategoryOrder   = errors.New("invalid subcategory order")
	ErrSubcategoryOrderConflict  = errors.New("subcategory order conflict")
)

type SubcategoryRepository interface {
	Create(context.Context, catalogaudience.Audience, int64, string, bool) (Subcategory, error)
	List(context.Context, catalogaudience.Audience) ([]Subcategory, error)
	Update(context.Context, catalogaudience.Audience, int64, int64, string, bool, time.Time) (Subcategory, error)
	Delete(context.Context, catalogaudience.Audience, int64, time.Time) error
	Reorder(context.Context, catalogaudience.Audience, int64, []int64) ([]Subcategory, error)
}

func (s *Service) Reorder(ctx context.Context, audience catalogaudience.Audience, categoryID int64, ids []int64) ([]Subcategory, error) {
	// La liste remplace l'ordre persistant complet des enfants de ce parent dans
	// cette audience ; elle ne réordonne jamais les sous-catégories d'un autre parent.
	if categoryID <= 0 || len(ids) == 0 {
		return nil, ErrInvalidSubcategoryOrder
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, ErrInvalidSubcategoryOrder
		}
		if _, exists := seen[id]; exists {
			return nil, ErrInvalidSubcategoryOrder
		}
		seen[id] = struct{}{}
	}
	return s.repository.Reorder(ctx, audience, categoryID, ids)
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
