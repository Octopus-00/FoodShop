package orders

import (
	"context"
	"errors"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/promotions"
)

const individualMinimumHTCents int64 = 4000

// CheckoutPricingStore limite cette étape aux deux lectures verrouillées du
// catalogue. Le calculateur ne peut ni écrire le Stock ni créer une commande.
type CheckoutPricingStore interface {
	LockProducts(context.Context, catalogaudience.Audience, []int64) ([]LockedProduct, error)
	LockStocks(context.Context, []int64) ([]LockedStock, error)
}

// PricedCheckout est le résultat déterministe du pricing et du contrôle Stock.
// Il ne contient encore ni livraison, ni idempotence, ni identifiant Order.
type PricedCheckout struct {
	Customer ResolvedCustomer
	Items    []PricedCheckoutItem
	Totals   Totals
}

// PricedCheckoutItem rassemble les snapshots prêts pour le futur OrderItem.
type PricedCheckoutItem struct {
	ProductID        int64
	ProductReference string
	ProductName      string
	ProductDetail    *string
	ProductOrigin    *string
	ProductUnit      string
	Quantity         Quantity
	UnitPrice        UnitPriceCents
	VATRate          VATRate
	LineHTExact      ExactAmount
	LineTotal        Cents
	PricingModel     LinePricingModel
	PackageWeightKG  *string
}

// PriceCheckout verrouille et valide d'abord les Products, choisit leur prix à
// logicalNow, puis verrouille les Stocks. Aucun accès à l'horloge globale ni
// aucune écriture SQL ne se produit dans cette fonction.
func PriceCheckout(
	ctx context.Context,
	store CheckoutPricingStore,
	request ParsedCheckoutRequest,
	customer ResolvedCustomer,
	logicalNow time.Time,
) (PricedCheckout, error) {
	productIDs := checkoutProductIDs(request.Items)
	products, err := store.LockProducts(ctx, catalogaudience.ForOrder(customer.CompanyID), productIDs)
	if err != nil {
		return PricedCheckout{}, err
	}
	if !lockedProductsMatchRequest(products, request.Items) {
		return PricedCheckout{}, errInconsistentCheckoutProducts
	}

	items := make([]PricedCheckoutItem, len(request.Items))
	pricedLines := make([]ExactPricedLine, len(request.Items))
	for index, requested := range request.Items {
		product := products[index]
		if !product.Active {
			return PricedCheckout{}, ErrProductInactive
		}
		item, err := priceLockedProduct(product, requested.Quantity, logicalNow)
		if err != nil {
			return PricedCheckout{}, err
		}
		items[index] = item
		pricedLines[index] = pricedLineFromCheckoutItem(item)
	}

	stocks, err := store.LockStocks(ctx, productIDs)
	if err != nil {
		return PricedCheckout{}, err
	}
	if !lockedStocksMatchRequest(stocks, request.Items) {
		return PricedCheckout{}, errInconsistentCheckoutStocks
	}
	for index, stock := range stocks {
		if !stock.Available.Covers(request.Items[index].Quantity) {
			return PricedCheckout{}, ErrInsufficientStock
		}
	}

	totals, err := CalculateExactTotals(pricedLines)
	if err != nil {
		return PricedCheckout{}, err
	}
	// Le minimum Individual est comparé au HT global déjà arrondi à 0,05 CHF.
	// Une commande Company n'a pas de minimum à cette frontière.
	if customer.CompanyID == nil && !totals.TotalHTCents.AtLeastInt64(individualMinimumHTCents) {
		return PricedCheckout{}, ErrMinimumOrderAmount
	}
	return PricedCheckout{Customer: customer, Items: items, Totals: totals}, nil
}

// priceLockedProduct est l'unique primitive de valorisation d'une ligne. Le
// Checkout, l'édition Admin et la validation finale partagent ainsi exactement
// le même choix de promotion, la même validation de quantité et les mêmes
// règles d'arrondi.
func priceLockedProduct(product LockedProduct, quantity Quantity, logicalNow time.Time) (PricedCheckoutItem, error) {
	return priceLockedProductForModel(product, quantity, LinePricingModelPackageV2, logicalNow)
}

func priceLockedProductForModel(product LockedProduct, quantity Quantity, pricingModel LinePricingModel, logicalNow time.Time) (PricedCheckoutItem, error) {
	if pricingModel == "" {
		pricingModel = LinePricingModelLegacy
	}
	if pricingModel == LinePricingModelLegacy {
		if err := ValidateQuantityForUnit(quantity, product.Unit); err != nil {
			return PricedCheckoutItem{}, err
		}
	} else if pricingModel != LinePricingModelPackageV2 {
		return PricedCheckoutItem{}, ErrUnsupportedProductUnit
	} else if err := ValidatePackageV2Quantity(quantity, product.Unit); err != nil {
		return PricedCheckoutItem{}, err
	}
	var effective promotions.EffectivePriceResult
	// La promotion fournit uniquement le prix unitaire effectif. Le modèle de
	// ligne décide ensuite si ce prix valorise une quantité LEGACY ou des
	// conditionnements PACKAGE_V2, avec seuil quantitatif dans ce seul modèle.
	if pricingModel == LinePricingModelPackageV2 {
		effective = promotions.EffectivePriceForQuantity(int32(product.NormalPrice), product.Active, product.Promotion, quantity, logicalNow)
	} else {
		effective = promotions.EffectivePrice(int32(product.NormalPrice), product.Active, product.Promotion, logicalNow)
	}
	unitPrice, err := NewUnitPriceCents(effective.PriceCents)
	if err != nil {
		return PricedCheckoutItem{}, err
	}
	var packageWeightKG *string
	var lineExact ExactAmount
	if pricingModel == LinePricingModelLegacy {
		lineExact, err = ExactLineAmount(quantity, unitPrice)
	} else {
		if product.Unit == "KG" && product.WeightKG != nil {
			packageWeightKG = copyOptionalString(product.WeightKG)
		}
		lineExact, err = ExactPackageV2LineAmount(quantity, product.Unit, packageWeightKG, unitPrice)
	}
	if err != nil {
		return PricedCheckoutItem{}, err
	}
	lineTotal, err := RoundToCents(lineExact)
	if err != nil {
		return PricedCheckoutItem{}, err
	}
	return PricedCheckoutItem{
		ProductID: product.ID, ProductReference: product.Reference,
		ProductName: product.Name, ProductDetail: copyOptionalString(product.Detail),
		ProductOrigin: copyOptionalString(product.Origin), ProductUnit: product.Unit,
		Quantity: quantity, UnitPrice: unitPrice, VATRate: product.VATRate,
		LineHTExact: lineExact, LineTotal: lineTotal, PricingModel: pricingModel,
		PackageWeightKG: packageWeightKG,
	}, nil
}

func pricedLineFromCheckoutItem(item PricedCheckoutItem) ExactPricedLine {
	return ExactPricedLine{LineHTExact: item.LineHTExact, VATRate: item.VATRate}
}

func checkoutProductIDs(items []ParsedCheckoutItem) []int64 {
	ids := make([]int64, len(items))
	for index, item := range items {
		ids[index] = item.ProductID
	}
	return ids
}

func lockedProductsMatchRequest(products []LockedProduct, items []ParsedCheckoutItem) bool {
	if len(products) != len(items) {
		return false
	}
	for index := range items {
		if products[index].ID != items[index].ProductID {
			return false
		}
	}
	return true
}

func lockedStocksMatchRequest(stocks []LockedStock, items []ParsedCheckoutItem) bool {
	if len(stocks) != len(items) {
		return false
	}
	for index := range items {
		if stocks[index].ProductID != items[index].ProductID {
			return false
		}
	}
	return true
}

func copyOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

var (
	errInconsistentCheckoutProducts = errors.New("inconsistent checkout products")
	errInconsistentCheckoutStocks   = errors.New("inconsistent checkout stocks")
)
