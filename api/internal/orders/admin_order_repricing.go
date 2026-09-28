package orders

import (
	"context"
	"time"

	"foodshop/api/internal/catalogaudience"
)

// repricedOrderItem associe la ligne persistante à son snapshot autoritaire.
// Refresh=false signifie qu'une ligne devenue inactive est conservée telle
// quelle pendant une édition PENDING ; la validation finale la refuse.
type repricedOrderItem struct {
	Existing OrderItem
	Priced   PricedCheckoutItem
	Refresh  bool
}

func repricePendingOrder(ctx context.Context, store CheckoutPricingStore, audience catalogaudience.Audience, items []OrderItem, logicalNow time.Time, strict bool) ([]repricedOrderItem, Totals, error) {
	productIDs := make([]int64, 0, len(items))
	for _, item := range items {
		if item.ProductID == nil || *item.ProductID <= 0 {
			if strict {
				return nil, Totals{}, ErrProductNotFound
			}
			continue
		}
		productIDs = append(productIDs, *item.ProductID)
	}
	products, err := store.LockProducts(ctx, audience, productIDs)
	if err != nil {
		return nil, Totals{}, err
	}
	byID := make(map[int64]LockedProduct, len(products))
	for _, product := range products {
		byID[product.ID] = product
	}

	result := make([]repricedOrderItem, 0, len(items))
	lines := make([]ExactPricedLine, 0, len(items))
	activeQuantities := make(map[int64]Quantity, len(items))
	for _, item := range items {
		if item.ProductID == nil {
			priced := pricedFromStoredOrderItem(item)
			result = append(result, repricedOrderItem{Existing: item, Priced: priced})
			lines = append(lines, pricedLineFromCheckoutItem(priced))
			continue
		}
		product, found := byID[*item.ProductID]
		if !found {
			return nil, Totals{}, ErrProductNotFound
		}
		if !product.Active {
			if strict {
				return nil, Totals{}, ErrProductInactive
			}
			priced := pricedFromStoredOrderItem(item)
			result = append(result, repricedOrderItem{Existing: item, Priced: priced})
			lines = append(lines, pricedLineFromCheckoutItem(priced))
			continue
		}
		priced, err := priceLockedProductForModel(product, item.Quantity, item.PricingModel, logicalNow)
		if err != nil {
			return nil, Totals{}, err
		}
		result = append(result, repricedOrderItem{Existing: item, Priced: priced, Refresh: true})
		lines = append(lines, pricedLineFromCheckoutItem(priced))
		activeQuantities[product.ID] = item.Quantity
	}

	activeIDs := make([]int64, 0, len(activeQuantities))
	for id := range activeQuantities {
		activeIDs = append(activeIDs, id)
	}
	stocks, err := store.LockStocks(ctx, activeIDs)
	if err != nil {
		return nil, Totals{}, err
	}
	if len(stocks) != len(activeIDs) {
		return nil, Totals{}, ErrStockNotFound
	}
	for _, stock := range stocks {
		quantity, found := activeQuantities[stock.ProductID]
		if !found || !stock.Available.Covers(quantity) {
			return nil, Totals{}, ErrInsufficientStock
		}
	}
	// Les lignes actives sont recalculées depuis le Product courant ; celles
	// conservées en mode non strict gardent leur montant exact snapshoté. Les
	// deux rejoignent le même agrégateur sans somme de montants de ligne arrondis.
	totals, err := CalculateExactTotals(lines)
	return result, totals, err
}

func pricedFromStoredOrderItem(item OrderItem) PricedCheckoutItem {
	productID := int64(0)
	if item.ProductID != nil {
		productID = *item.ProductID
	}
	return PricedCheckoutItem{
		ProductID: productID, ProductReference: item.ProductReference, ProductName: item.ProductName,
		ProductDetail: copyOptionalString(item.ProductDetail), ProductOrigin: copyOptionalString(item.ProductOrigin),
		ProductUnit: item.ProductUnit, Quantity: item.Quantity, UnitPrice: item.UnitPrice,
		VATRate: item.VATRate, LineHTExact: item.LineHTExact, LineTotal: item.LineTotal,
		PricingModel: item.PricingModel, PackageWeightKG: copyOptionalString(item.PackageWeightKG),
	}
}
