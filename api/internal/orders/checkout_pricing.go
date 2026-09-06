package orders

import (
	"context"
	"errors"
	"time"

	"foodshop/api/internal/promotions"
)

const individualMinimumHTCents int64 = 4000

// CheckoutPricingStore limite cette étape aux deux lectures verrouillées du
// catalogue. Le calculateur ne peut ni écrire le Stock ni créer une commande.
type CheckoutPricingStore interface {
	LockProducts(context.Context, []int64) ([]LockedProduct, error)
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
	products, err := store.LockProducts(ctx, productIDs)
	if err != nil {
		return PricedCheckout{}, err
	}
	if !lockedProductsMatchRequest(products, request.Items) {
		return PricedCheckout{}, errInconsistentCheckoutProducts
	}

	items := make([]PricedCheckoutItem, len(request.Items))
	pricedLines := make([]PricedLine, len(request.Items))
	for index, requested := range request.Items {
		product := products[index]
		if !product.Active {
			return PricedCheckout{}, ErrProductInactive
		}
		if err := ValidateQuantityForUnit(requested.Quantity, product.Unit); err != nil {
			return PricedCheckout{}, err
		}
		effective := promotions.EffectivePrice(int32(product.NormalPrice), product.Active, product.Promotion, logicalNow)
		unitPrice, err := NewUnitPriceCents(effective.PriceCents)
		if err != nil {
			return PricedCheckout{}, err
		}
		lineExact, err := ExactLineAmount(requested.Quantity, unitPrice)
		if err != nil {
			return PricedCheckout{}, err
		}
		lineTotal, err := RoundToCents(lineExact)
		if err != nil {
			return PricedCheckout{}, err
		}
		items[index] = PricedCheckoutItem{
			ProductID: product.ID, ProductReference: product.Reference,
			ProductName: product.Name, ProductDetail: copyOptionalString(product.Detail),
			ProductOrigin: copyOptionalString(product.Origin), ProductUnit: product.Unit,
			Quantity: requested.Quantity, UnitPrice: unitPrice, VATRate: product.VATRate,
			LineHTExact: lineExact, LineTotal: lineTotal,
		}
		pricedLines[index] = PricedLine{Quantity: requested.Quantity, UnitPrice: unitPrice, VATRate: product.VATRate}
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

	totals, err := CalculateTotals(pricedLines)
	if err != nil {
		return PricedCheckout{}, err
	}
	if customer.CompanyID == nil && !totals.TotalHTCents.AtLeastInt64(individualMinimumHTCents) {
		return PricedCheckout{}, ErrMinimumOrderAmount
	}
	return PricedCheckout{Customer: customer, Items: items, Totals: totals}, nil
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
