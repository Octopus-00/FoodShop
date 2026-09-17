package promotions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"foodshop/api/internal/products"
)

// ErrInvalidPromotion regroupe les entrées métier structurellement invalides.
// ValidationError précise le champ concerné sans imposer un contrat HTTP.
var ErrInvalidPromotion = errors.New("invalid promotion")

type ValidationError struct{ Field, Reason string }

func (e ValidationError) Error() string { return e.Field + ": " + e.Reason }
func (e ValidationError) Unwrap() error { return ErrInvalidPromotion }

// PromotionRepository et ProductReader limitent les dépendances du Service aux
// seules lectures et écritures dont il a besoin. Aucun détail pgx ne remonte ici.
type PromotionRepository interface {
	GetByProductID(context.Context, int64) (Promotion, error)
	Upsert(context.Context, int64, int32, *int32, *time.Time, *time.Time, bool) (Promotion, error)
	DeleteByProductID(context.Context, int64) error
}

type ProductReader interface {
	GetByID(context.Context, int64) (products.AdminProduct, error)
}

type Service struct {
	repository PromotionRepository
	products   ProductReader
	now        func() time.Time
}

func NewService(repository PromotionRepository, products ProductReader) *Service {
	return newServiceWithClock(repository, products, time.Now)
}

// newServiceWithClock garde l'horloge contrôlable dans les tests sans exposer
// une abstraction publique plus complexe que nécessaire.
func newServiceWithClock(repository PromotionRepository, products ProductReader, now func() time.Time) *Service {
	return &Service{repository: repository, products: products, now: now}
}

type UpsertInput struct {
	ProductID             int64
	PromotionalPriceCents int32
	MinimumQuantity       *int32
	StartsAt              *time.Time
	EndsAt                *time.Time
	Active                bool
}

// PromotionState sépare le fait persistant Promotion du fait calculé Effective.
// Active exprime une configuration ; Effective tient aussi compte du Product,
// des dates et de l'instant courant et ne doit donc jamais être stocké.
type PromotionState struct {
	Promotion Promotion
	Effective bool
}

func (s *Service) GetByProductID(ctx context.Context, productID int64) (PromotionState, error) {
	if err := validateProductID(productID); err != nil {
		return PromotionState{}, err
	}
	product, err := s.products.GetByID(ctx, productID)
	if err != nil {
		return PromotionState{}, mapServiceError("get product", err)
	}
	promotion, err := s.repository.GetByProductID(ctx, productID)
	if err != nil {
		return PromotionState{}, mapServiceError("get promotion", err)
	}
	now := s.now() // Un instant logique unique évite un résultat incohérent aux bornes.
	return PromotionState{Promotion: promotion, Effective: isEffective(product.Active, promotion, now)}, nil
}

func (s *Service) Upsert(ctx context.Context, input UpsertInput) (PromotionState, error) {
	if err := validateUpsert(input); err != nil {
		return PromotionState{}, err
	}
	product, err := s.products.GetByID(ctx, input.ProductID)
	if err != nil {
		return PromotionState{}, mapServiceError("upsert get product", err)
	}
	if input.PromotionalPriceCents >= product.PriceCents {
		return PromotionState{}, ErrPromotionPriceConflict
	}

	// Cette vérification rapide améliore le retour métier, mais ne remplace pas le
	// verrou Product et le trigger : eux seuls arbitrent un changement concurrent.
	promotion, err := s.repository.Upsert(ctx, input.ProductID, input.PromotionalPriceCents,
		input.MinimumQuantity, input.StartsAt, input.EndsAt, input.Active)
	if err != nil {
		return PromotionState{}, mapServiceError("upsert", err)
	}
	now := s.now() // La réponse entière est évaluée au même instant logique.
	// Une promotion peut être préparée pour un Product inactif ; elle est alors
	// persistée mais non effective. V1 utilise le snapshot lu avant la transaction.
	return PromotionState{Promotion: promotion, Effective: isEffective(product.Active, promotion, now)}, nil
}

// DeleteByProductID ne fait aucun SELECT préalable : le Repository vérifie déjà
// le Product et rend l'absence de promotion idempotente.
func (s *Service) DeleteByProductID(ctx context.Context, productID int64) error {
	if err := validateProductID(productID); err != nil {
		return err
	}
	if err := s.repository.DeleteByProductID(ctx, productID); err != nil {
		return mapServiceError("delete", err)
	}
	return nil
}

func validateProductID(productID int64) error {
	if productID <= 0 {
		return ValidationError{Field: "product_id", Reason: "must be greater than zero"}
	}
	return nil
}

func validateUpsert(input UpsertInput) error {
	if err := validateProductID(input.ProductID); err != nil {
		return err
	}
	if input.PromotionalPriceCents <= 0 {
		return ValidationError{Field: "promotional_price_cents", Reason: "must be greater than zero"}
	}
	if input.MinimumQuantity != nil && *input.MinimumQuantity <= 0 {
		return ValidationError{Field: "minimum_quantity", Reason: "must be greater than zero"}
	}
	if input.StartsAt != nil && input.EndsAt != nil && !input.EndsAt.After(*input.StartsAt) {
		return ValidationError{Field: "ends_at", Reason: "must be after starts_at"}
	}
	return nil
}

// serviceCause masque les détails techniques tout en conservant la cause pour
// errors.Is/errors.As et le diagnostic interne.
type serviceCause struct{ cause error }

func (e serviceCause) Error() string { return "internal failure" }
func (e serviceCause) Unwrap() error { return e.cause }

func serviceError(operation string, cause error) error {
	return fmt.Errorf("promotions service: %s: %w", operation, serviceCause{cause: cause})
}

func mapServiceError(operation string, err error) error {
	switch {
	case errors.Is(err, products.ErrProductNotFound), errors.Is(err, ErrProductNotFound):
		return ErrProductNotFound
	case errors.Is(err, ErrPromotionNotFound):
		return ErrPromotionNotFound
	case errors.Is(err, ErrPromotionPriceConflict):
		return ErrPromotionPriceConflict
	default:
		return serviceError(operation, err)
	}
}
