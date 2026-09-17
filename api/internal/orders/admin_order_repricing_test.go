package orders

import (
	"context"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/promotions"
)

func TestRepricePendingOrderUsesPackageV2WeightAndPackageStock(t *testing.T) {
	weight := "1.500"
	product := pricingProduct(t, 7, "KG", true, 3500)
	product.WeightKG = &weight
	store := &checkoutPricingStoreDouble{
		products: []LockedProduct{product},
		stocks:   []LockedStock{{ProductID: 7, Available: 2000}},
	}
	productID := int64(7)
	items, totals, err := repricePendingOrder(context.Background(), store, catalogaudience.Company, []OrderItem{{
		ID: 11, ProductID: &productID, ProductUnit: "KG", Quantity: mustPricingQuantity(t, "2"),
		PricingModel: LinePricingModelPackageV2,
	}}, time.Unix(1, 0), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Priced.LineHTExact.PostgreSQLString() != "10500.000" ||
		items[0].Priced.PackageWeightKG == nil || *items[0].Priced.PackageWeightKG != "1.500" ||
		totals.TotalHTExact.PostgreSQLString() != "10500.000" ||
		len(store.stockCalls) != 1 {
		t.Fatalf("items=%+v totals=%+v stockCalls=%v", items, totals, store.stockCalls)
	}
}

func TestRepricePendingOrderPreservesLegacyKGFormula(t *testing.T) {
	product := pricingProduct(t, 7, "KG", true, 3500)
	store := &checkoutPricingStoreDouble{
		products: []LockedProduct{product},
		stocks:   []LockedStock{{ProductID: 7, Available: 1500}},
	}
	productID := int64(7)
	items, _, err := repricePendingOrder(context.Background(), store, catalogaudience.Company, []OrderItem{{
		ID: 11, ProductID: &productID, ProductUnit: "KG", Quantity: mustPricingQuantity(t, "1.5"),
		PricingModel: LinePricingModelLegacy,
	}}, time.Unix(1, 0), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := items[0].Priced.LineHTExact.PostgreSQLString(); got != "5250.000" {
		t.Fatalf("LEGACY KG total=%s", got)
	}
}

func TestRepricePendingOrderUsesQuantityAwarePromotionOnlyForPackageV2(t *testing.T) {
	minimum := int32(3)
	product := pricingProduct(t, 7, "PIECE", true, 400)
	product.Promotion = &promotions.Promotion{PromotionalPriceCents: 350, MinimumQuantity: &minimum, Active: true}
	productID := int64(7)
	for _, test := range []struct {
		name          string
		model         LinePricingModel
		quantity      string
		wantUnitPrice UnitPriceCents
	}{
		{"package_below", LinePricingModelPackageV2, "2", 400},
		{"package_exact", LinePricingModelPackageV2, "3", 350},
		{"legacy", LinePricingModelLegacy, "3", 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			quantity := mustPricingQuantity(t, test.quantity)
			store := &checkoutPricingStoreDouble{
				products: []LockedProduct{product},
				stocks:   []LockedStock{{ProductID: 7, Available: StockMilliUnits(quantity.milliUnits)}},
			}
			items, _, err := repricePendingOrder(context.Background(), store, catalogaudience.Company, []OrderItem{{
				ID: 11, ProductID: &productID, ProductUnit: "PIECE", Quantity: quantity, PricingModel: test.model,
			}}, time.Unix(1, 0), true)
			if err != nil || items[0].Priced.UnitPrice != test.wantUnitPrice {
				t.Fatalf("items=%+v error=%v", items, err)
			}
		})
	}
}
