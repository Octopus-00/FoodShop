package catalog

import (
	"context"
	"errors"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
)

const maxCartValidationItems = 150

var ErrInvalidCartValidation = errors.New("invalid cart validation")

type CartValidationItem struct {
	ProductID int64
	Quantity  orders.Quantity
}

type CartValidationResult struct {
	Items                 []CatalogProduct
	UnavailableProductIDs []int64
}

type cartValidationRepository interface {
	FindCartProducts(context.Context, catalogaudience.Audience, []CartValidationItem) ([]Product, error)
}

// ValidateCart capture un instant unique et projette les mêmes prix effectifs
// que ListProducts. Les IDs absents de la publication visible sont rendus comme
// indisponibles sans révéler s'ils existent dans une autre audience.
// Cette revalidation décrit l'état courant du panier : elle ne crée aucune Order
// et ne réserve ni ne décrémente le stock. Le Checkout contrôle lui aussi la
// disponibilité sans la consommer ; seule la validation Admin la décrémente.
func (s *Service) ValidateCart(
	ctx context.Context,
	audience catalogaudience.Audience,
	requested []CartValidationItem,
) (CartValidationResult, error) {
	if len(requested) == 0 || len(requested) > maxCartValidationItems {
		return CartValidationResult{}, ErrInvalidCartValidation
	}
	seen := make(map[int64]struct{}, len(requested))
	for _, item := range requested {
		if item.ProductID <= 0 {
			return CartValidationResult{}, ErrInvalidCartValidation
		}
		if _, duplicate := seen[item.ProductID]; duplicate {
			return CartValidationResult{}, ErrInvalidCartValidation
		}
		seen[item.ProductID] = struct{}{}
		if err := orders.ValidatePackageV2Count(item.Quantity); err != nil {
			return CartValidationResult{}, ErrInvalidCartValidation
		}
	}

	now := s.clock()
	repository, ok := s.repository.(cartValidationRepository)
	if !ok {
		return CartValidationResult{}, serviceError("validate cart", errors.New("cart validation repository unavailable"))
	}
	products, err := repository.FindCartProducts(ctx, audience, requested)
	if err != nil {
		return CartValidationResult{}, serviceError("validate cart", err)
	}
	byID := make(map[int64]Product, len(products))
	for _, product := range products {
		if _, duplicate := byID[product.ID]; duplicate {
			return CartValidationResult{}, serviceError("validate cart", errors.New("duplicate cart product"))
		}
		byID[product.ID] = product
	}

	result := CartValidationResult{
		Items:                 make([]CatalogProduct, 0, len(products)),
		UnavailableProductIDs: make([]int64, 0, len(requested)-len(products)),
	}
	for _, item := range requested {
		product, found := byID[item.ProductID]
		if !found {
			result.UnavailableProductIDs = append(result.UnavailableProductIDs, item.ProductID)
			continue
		}
		if err := orders.ValidatePackageV2Product(item.Quantity, product.Unit, product.WeightKg); err != nil {
			return CartValidationResult{}, ErrInvalidCartValidation
		}
		projected, err := projectProductForQuantity(product, item.Quantity, now)
		if err != nil {
			return CartValidationResult{}, serviceError("project cart product", err)
		}
		result.Items = append(result.Items, projected)
	}
	return result, nil
}
