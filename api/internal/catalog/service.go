package catalog

import (
	"context"
	"fmt"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/promotions"
)

// CatalogRepository décrit seulement les trois lectures dont le Service a
// besoin. *Repository satisfait implicitement cette interface.
type CatalogRepository interface {
	ListCategories(context.Context, catalogaudience.Audience, Language) ([]Category, error)
	ListProducts(context.Context, catalogaudience.Audience, ProductFilter) (ProductPage, error)
	FindVisibleProductImagePath(context.Context, catalogaudience.Audience, int64) (*string, error)
}

// Clock reste propre au cas d'usage Catalogue. Réutiliser sessions.Clock
// introduirait une dépendance vers l'authentification sans relation métier.
type Clock func() time.Time

type Service struct {
	repository CatalogRepository
	clock      Clock
}

func NewService(repository CatalogRepository, clock Clock) *Service {
	if clock == nil {
		clock = time.Now
	}
	return &Service{repository: repository, clock: clock}
}

// CatalogPrice sépare les prix unitaires HT des montants TTC arrondis. Cents
// peut dépasser int32 : une TVA élevée ne doit jamais provoquer de réduction
// silencieuse après un prix persistant pourtant valide.
type CatalogPrice struct {
	NormalNet      orders.UnitPriceCents
	EffectiveNet   orders.UnitPriceCents
	NormalGross    orders.Cents
	EffectiveGross orders.Cents
	VATRate        orders.VATRate
	IsPromotional  bool
}

// CatalogPromotionOffer décrit une offre conditionnée visible au Catalogue,
// sans la confondre avec le prix actuellement applicable sans quantité.
type CatalogPromotionOffer struct {
	MinimumQuantity int32
	FinalNet        orders.UnitPriceCents
	FinalGross      orders.Cents
}

type CatalogProduct struct {
	ID               int64
	Reference        string
	Name             string
	Detail           *string
	CategoryID       int64
	SubcategoryID    int64
	Price            CatalogPrice
	PromotionOffer   *CatalogPromotionOffer
	Unit             string
	UnitQuantity     *string
	UnitContentValue *string
	UnitContentUnit  *string
	WeightKg         *string
	Origin           *string
	Available        bool
	HasImage         bool
	ImageRevision    *string
}

type CatalogProductPage struct {
	Items []CatalogProduct
	Page  int
	Limit int
	Total int64
}

// ListCategories transmet explicitement la langue de la requête : aucune
// préférence mutable n'est partagée entre les lectures concurrentes.
func (s *Service) ListCategories(ctx context.Context, audience catalogaudience.Audience, language Language) ([]Category, error) {
	categories, err := s.repository.ListCategories(ctx, audience, language)
	if err != nil {
		return nil, serviceError("list categories", err)
	}
	return categories, nil
}

// ListProducts capture l'instant au début du cas d'usage. Toutes les promotions
// de la page sont ainsi évaluées avec la même référence, même si une borne est
// franchie pendant la requête PostgreSQL ou la construction de la projection.
func (s *Service) ListProducts(ctx context.Context, audience catalogaudience.Audience, filter ProductFilter) (CatalogProductPage, error) {
	now := s.clock()
	page, err := s.repository.ListProducts(ctx, audience, filter)
	if err != nil {
		return CatalogProductPage{}, serviceError("list products", err)
	}
	items := make([]CatalogProduct, 0, len(page.Items))
	for _, product := range page.Items {
		projected, err := projectProduct(product, now)
		if err != nil {
			return CatalogProductPage{}, serviceError("project product", err)
		}
		items = append(items, projected)
	}
	return CatalogProductPage{Items: items, Page: filter.Page, Limit: filter.Limit, Total: page.Total}, nil
}

// FindVisibleProductImagePath conserve la direction Handler -> Service ->
// Repository. Le stockage et la lecture des octets restent hors de ce Service.
func (s *Service) FindVisibleProductImagePath(ctx context.Context, audience catalogaudience.Audience, productID int64) (*string, error) {
	path, err := s.repository.FindVisibleProductImagePath(ctx, audience, productID)
	if err != nil {
		return nil, serviceError("find visible product image", err)
	}
	return path, nil
}

func projectProduct(product Product, now time.Time) (CatalogProduct, error) {
	offer, err := projectPromotionOffer(product, now)
	if err != nil {
		return CatalogProduct{}, err
	}
	return projectProductWithEffectivePrice(product, promotions.EffectivePrice(product.PriceCents, true, product.Promotion, now), offer)
}

func projectProductForQuantity(product Product, quantity orders.Quantity, now time.Time) (CatalogProduct, error) {
	offer, err := projectPromotionOffer(product, now)
	if err != nil {
		return CatalogProduct{}, err
	}
	return projectProductWithEffectivePrice(product, promotions.EffectivePriceForQuantity(product.PriceCents, true, product.Promotion, quantity, now), offer)
}

func projectProductWithEffectivePrice(product Product, effective promotions.EffectivePriceResult, offer *CatalogPromotionOffer) (CatalogProduct, error) {
	normalNet, err := orders.NewUnitPriceCents(product.PriceCents)
	if err != nil {
		return CatalogProduct{}, err
	}
	effectiveNet, err := orders.NewUnitPriceCents(effective.PriceCents)
	if err != nil {
		return CatalogProduct{}, err
	}
	normalGross, err := grossUnitPrice(normalNet, product.TaxRate)
	if err != nil {
		return CatalogProduct{}, err
	}
	effectiveGross, err := grossUnitPrice(effectiveNet, product.TaxRate)
	if err != nil {
		return CatalogProduct{}, err
	}
	return CatalogProduct{
		ID: product.ID, Reference: product.Reference, Name: product.Name,
		Detail: cloneString(product.Detail), CategoryID: product.CategoryID,
		SubcategoryID: product.SubcategoryID,
		Price: CatalogPrice{NormalNet: normalNet, EffectiveNet: effectiveNet,
			NormalGross: normalGross, EffectiveGross: effectiveGross,
			VATRate: product.TaxRate, IsPromotional: effective.PromotionApplied},
		PromotionOffer: offer,
		Unit:           product.Unit, UnitQuantity: cloneString(product.UnitQuantity),
		UnitContentValue: cloneString(product.UnitContentValue),
		UnitContentUnit:  cloneString(product.UnitContentUnit),
		WeightKg:         cloneString(product.WeightKg), Origin: cloneString(product.Origin),
		Available: product.HasPositiveStock, HasImage: product.HasImage,
		ImageRevision: imageRevision(product.ImagePath),
	}, nil
}

func projectPromotionOffer(product Product, now time.Time) (*CatalogPromotionOffer, error) {
	promotion := product.Promotion
	if promotion == nil || promotion.MinimumQuantity == nil || *promotion.MinimumQuantity <= 0 {
		return nil, nil
	}
	quantity, err := orders.ParseQuantity(fmt.Sprint(*promotion.MinimumQuantity))
	if err != nil {
		return nil, err
	}
	effective := promotions.EffectivePriceForQuantity(product.PriceCents, true, promotion, quantity, now)
	if !effective.PromotionApplied {
		return nil, nil
	}
	finalNet, err := orders.NewUnitPriceCents(effective.PriceCents)
	if err != nil {
		return nil, err
	}
	finalGross, err := grossUnitPrice(finalNet, product.TaxRate)
	if err != nil {
		return nil, err
	}
	return &CatalogPromotionOffer{MinimumQuantity: *promotion.MinimumQuantity, FinalNet: finalNet, FinalGross: finalGross}, nil
}

// grossUnitPrice passe par le calcul unitaire officiel Orders. Ce TTC reste
// informatif : l'arrondi espèces concerne uniquement le total HT de l'Order.
func grossUnitPrice(net orders.UnitPriceCents, rate orders.VATRate) (orders.Cents, error) {
	return orders.GrossUnitPrice(net, rate)
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func serviceError(operation string, cause error) error {
	return fmt.Errorf("catalog service: %s: %w", operation, cause)
}
