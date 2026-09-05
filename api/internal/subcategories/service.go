package subcategories

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

// ErrInvalidSubcategoryName regroupe les noms vides, trop longs ou UTF-8 invalides.
var ErrInvalidSubcategoryName = errors.New("invalid subcategory name")

// SubcategoryRepository décrit seulement la persistance nécessaire au service.
// Les règles métier restent ainsi indépendantes de pgx et de PostgreSQL.
type SubcategoryRepository interface {
	Create(context.Context, int64, string) (Subcategory, error)
	List(context.Context) ([]Subcategory, error)
	Update(context.Context, int64, string, bool) (Subcategory, error)
	Delete(context.Context, int64) error
}

type Service struct{ repository SubcategoryRepository }

func NewService(repository SubcategoryRepository) *Service {
	return &Service{repository: repository}
}

// normalizeSubcategoryName retire uniquement l'espace ASCII U+0020 aux
// extrémités. Les espaces internes, tabulations et NBSP restent inchangés.
func normalizeSubcategoryName(name string) (string, error) {
	normalized := strings.Trim(name, " ")
	if !utf8.ValidString(normalized) || normalized == "" {
		return "", ErrInvalidSubcategoryName
	}
	// RuneCountInString borne les caractères Unicode décodés, pas leurs octets UTF-8.
	if count := utf8.RuneCountInString(normalized); count < 1 || count > 255 {
		return "", ErrInvalidSubcategoryName
	}
	return normalized, nil
}

// Create normalise le nom, puis transmet exactement le contexte et le parent.
// La validité de categoryID et l'état actif du parent ne relèvent pas du service.
func (s *Service) Create(ctx context.Context, categoryID int64, name string) (Subcategory, error) {
	normalized, err := normalizeSubcategoryName(name)
	if err != nil {
		return Subcategory{}, err
	}
	return s.repository.Create(ctx, categoryID, normalized)
}

// List conserve sans tri ni filtrage le résultat ordonné par le repository.
func (s *Service) List(ctx context.Context) ([]Subcategory, error) {
	return s.repository.List(ctx)
}

// Update partage la validation de Create. Aucun categoryID n'est accepté : le
// parent de la sous-catégorie reste immuable dans le contrat V1.
func (s *Service) Update(ctx context.Context, id int64, name string, active bool) (Subcategory, error) {
	normalized, err := normalizeSubcategoryName(name)
	if err != nil {
		return Subcategory{}, err
	}
	return s.repository.Update(ctx, id, normalized, active)
}

// Delete délègue une seule opération. L'id n'est pas validé ici : sa syntaxe
// appartient au futur Handler, et la persistance décide absence ou conflit FK.
func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repository.Delete(ctx, id)
}
