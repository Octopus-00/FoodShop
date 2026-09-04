package categories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrInvalidCategoryName regroupe les noms vides, trop longs ou UTF-8 invalides.
// Le futur handler pourra les traduire en une même erreur HTTP 400.
var ErrInvalidCategoryName = errors.New("invalid category name")

// CategoryRepository décrit seulement les opérations de persistance nécessaires
// au service. Il ne révèle aucun type pgx ni détail de contrainte PostgreSQL.
type CategoryRepository interface {
	Create(context.Context, string) (Category, error)
	List(context.Context) ([]Category, error)
	Update(context.Context, int64, string, bool) (Category, error)
	Delete(context.Context, int64) error
}

type Service struct{ repo CategoryRepository }

// NewService injecte le repository sans ouvrir ni fermer de connexion.
func NewService(repo CategoryRepository) *Service { return &Service{repo: repo} }

// normalizeCategoryName applique les règles métier avant toute persistance.
// Trim(..., " ") retire uniquement l'espace ASCII U+0020, contrairement à
// TrimSpace qui modifierait aussi tabulations, NBSP et autres espaces Unicode.
func normalizeCategoryName(name string) (string, error) {
	normalized := strings.Trim(name, " ")
	// Une string Go peut contenir des octets invalides : la vérifier avant
	// RuneCountInString évite de les compter implicitement comme RuneError.
	if !utf8.ValidString(normalized) || normalized == "" {
		return "", ErrInvalidCategoryName
	}
	if count := utf8.RuneCountInString(normalized); count < 1 || count > 255 {
		return "", ErrInvalidCategoryName
	}
	return normalized, nil
}

// Create normalise puis valide le nom avant de le transmettre au repository.
// active n'est pas un paramètre : PostgreSQL fournit TRUE lors de la création.
func (s *Service) Create(ctx context.Context, name string) (Category, error) {
	normalized, err := normalizeCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	category, err := s.repo.Create(ctx, normalized)
	if err != nil {
		return Category{}, serviceError("create", err)
	}
	return category, nil
}

// List conserve l'ordre et les catégories actives ou inactives fournis par le
// repository. Une slice vide non nil traverse donc le service sans changement.
func (s *Service) List(ctx context.Context) ([]Category, error) {
	categories, err := s.repo.List(ctx)
	if err != nil {
		return nil, serviceError("list", err)
	}
	return categories, nil
}

// Update partage exactement la validation de Create. L'id et active sont transmis
// tels quels ; une désactivation ne cascade jamais vers sous-catégories ou produits.
func (s *Service) Update(ctx context.Context, id int64, name string, active bool) (Category, error) {
	normalized, err := normalizeCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	category, err := s.repo.Update(ctx, id, normalized, active)
	if err != nil {
		return Category{}, serviceError("update", err)
	}
	return category, nil
}

// Delete délègue une seule suppression. Le repository et PostgreSQL connaissent
// les FK ; le service ne fait ni SELECT préalable ni suppression automatique.
func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return serviceError("delete", err)
	}
	return nil
}

// serviceCause masque le texte d'une dépendance tout en préservant sa cause pour
// errors.Is/errors.As, notamment les erreurs métier déclarées dans ce package.
type serviceCause struct{ cause error }

func (e serviceCause) Error() string { return "internal failure" }
func (e serviceCause) Unwrap() error { return e.cause }

func serviceError(operation string, cause error) error {
	return fmt.Errorf("categories service: %s: %w", operation, serviceCause{cause: cause})
}
