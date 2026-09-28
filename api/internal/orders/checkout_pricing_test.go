package orders

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/promotions"
)

type checkoutPricingStoreDouble struct {
	products     []LockedProduct
	stocks       []LockedStock
	productsErr  error
	stocksErr    error
	productCalls [][]int64
	stockCalls   [][]int64
}

func (store *checkoutPricingStoreDouble) LockProducts(_ context.Context, _ catalogaudience.Audience, ids []int64) ([]LockedProduct, error) {
	store.productCalls = append(store.productCalls, append([]int64(nil), ids...))
	return store.products, store.productsErr
}

func (store *checkoutPricingStoreDouble) LockStocks(_ context.Context, ids []int64) ([]LockedStock, error) {
	store.stockCalls = append(store.stockCalls, append([]int64(nil), ids...))
	return store.stocks, store.stocksErr
}

// Les valeurs choisies couvrent les frontières d'arrondi et PACKAGE_V2. La propriété testée est le
// calcul exact depuis les snapshots et la vérification Stock sans réservation ni décrément.
func TestPriceCheckoutBuildsCanonicalSnapshotsAndTotals(t *testing.T) {
	now := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	detail, origin := "Détail", "CH"
	vat810, vat260 := mustPricingVAT(t, "8.10"), mustPricingVAT(t, "2.60")
	quantityTwo := mustPricingQuantity(t, "2.000")
	weight := "1.500"
	store := &checkoutPricingStoreDouble{
		products: []LockedProduct{
			{ID: 2, Reference: "REF-2", Name: "Produit 2", Detail: &detail, Origin: &origin, Unit: "KG", WeightKG: &weight, Active: true, NormalPrice: 1200, VATRate: vat810},
			{ID: 7, Reference: "REF-7", Name: "Produit 7", Unit: "PIECE", Active: true, NormalPrice: 2000, VATRate: vat260, TaxCategoryActive: false,
				Promotion: pricingPromotion(1500, true, nil, nil)},
		},
		stocks: []LockedStock{{ProductID: 2, Available: 2000}, {ProductID: 7, Available: 3000}},
	}
	companyID := int64(10)
	request := ParsedCheckoutRequest{Items: []ParsedCheckoutItem{{ProductID: 2, Quantity: quantityTwo}, {ProductID: 7, Quantity: quantityTwo}}}
	got, err := PriceCheckout(context.Background(), store, request, ResolvedCustomer{CompanyID: &companyID}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 || got.Items[0].ProductID != 2 || got.Items[1].ProductID != 7 || got.Items[1].UnitPrice != 1500 ||
		got.Items[0].LineHTExact.PostgreSQLString() != "3600.000" || got.Items[0].LineTotal.PostgreSQLString() != "3600" ||
		got.Items[0].PricingModel != LinePricingModelPackageV2 || got.Items[0].PackageWeightKG == nil || *got.Items[0].PackageWeightKG != "1.500" ||
		got.Items[1].PricingModel != LinePricingModelPackageV2 || got.Items[1].PackageWeightKG != nil ||
		got.Totals.TotalHTExact.PostgreSQLString() != "6600.000" || got.Totals.TotalHTCents.PostgreSQLString() != "6600" || len(got.Totals.VAT) != 2 {
		t.Fatalf("pricing incorrect: %+v", got)
	}
	if got.Items[0].ProductDetail == &detail || got.Items[0].ProductOrigin == &origin {
		t.Fatal("snapshots facultatifs non copiés")
	}
	if !reflect.DeepEqual(store.productCalls, [][]int64{{2, 7}}) || !reflect.DeepEqual(store.stockCalls, [][]int64{{2, 7}}) {
		t.Fatalf("ordre des locks incorrect: products=%v stocks=%v", store.productCalls, store.stockCalls)
	}
	lineSum, err := got.Items[0].LineHTExact.add(got.Items[1].LineHTExact)
	if err != nil || !lineSum.Equal(got.Totals.TotalHTExact) {
		t.Fatal("snapshots exacts incohérents avec CalculateTotals")
	}
}

func TestPriceCheckoutValidatesProductAndUnitBeforeStocks(t *testing.T) {
	valid := pricingProduct(t, 1, "KG", true, 5000)
	for _, test := range []struct {
		name     string
		product  LockedProduct
		quantity string
		want     error
	}{
		{"inactive", pricingProduct(t, 1, "KG", false, 5000), "1.000", ErrProductInactive},
		{"kg_integer", valid, "1.000", nil},
		{"kg_fraction", valid, "0.750", ErrFractionalQuantity},
		{"piece_integer", pricingProduct(t, 1, "PIECE", true, 5000), "1.000", nil},
		{"piece_fraction", pricingProduct(t, 1, "PIECE", true, 5000), "1.500", ErrFractionalQuantity},
		{"colis_fraction", pricingProduct(t, 1, "COLIS", true, 5000), "1.500", ErrFractionalQuantity},
		{"bouteille_fraction", pricingProduct(t, 1, "BOUTEILLE", true, 5000), "1.500", ErrFractionalQuantity},
		{"unsupported_g", pricingProduct(t, 1, "G", true, 5000), "1.000", ErrUnsupportedProductUnit},
		{"unsupported_l", pricingProduct(t, 1, "L", true, 5000), "1.000", ErrUnsupportedProductUnit},
		{"unsupported_ml", pricingProduct(t, 1, "ML", true, 5000), "1.000", ErrUnsupportedProductUnit},
	} {
		t.Run(test.name, func(t *testing.T) {
			quantity := mustPricingQuantity(t, test.quantity)
			store := &checkoutPricingStoreDouble{products: []LockedProduct{test.product}, stocks: []LockedStock{{ProductID: 1, Available: 5000}}}
			_, err := PriceCheckout(context.Background(), store, ParsedCheckoutRequest{Items: []ParsedCheckoutItem{{ProductID: 1, Quantity: quantity}}}, companyCustomer(), time.Now())
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v attendue=%v", err, test.want)
			}
			if test.want != nil && len(store.stockCalls) != 0 {
				t.Fatal("Stock verrouillé avant validation Product/unité")
			}
		})
	}
}

func TestPriceCheckoutUsesEffectivePriceBoundaries(t *testing.T) {
	now := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	for _, test := range []struct {
		name      string
		promotion *promotions.Promotion
		want      UnitPriceCents
	}{
		{"none", nil, 5000},
		{"inactive", pricingPromotion(4000, false, nil, nil), 5000},
		{"future", pricingPromotion(4000, true, &future, nil), 5000},
		{"current", pricingPromotion(4000, true, &past, &future), 4000},
		{"expired", pricingPromotion(4000, true, nil, &past), 5000},
		{"starts_equal", pricingPromotion(4000, true, &now, &future), 4000},
		{"ends_equal", pricingPromotion(4000, true, &past, &now), 5000},
	} {
		t.Run(test.name, func(t *testing.T) {
			product := pricingProduct(t, 1, "PIECE", true, 5000)
			product.Promotion = test.promotion
			store := &checkoutPricingStoreDouble{products: []LockedProduct{product}, stocks: []LockedStock{{ProductID: 1, Available: 1000}}}
			got, err := PriceCheckout(context.Background(), store, onePricingRequest(t, "1.000"), companyCustomer(), now)
			if err != nil || got.Items[0].UnitPrice != test.want {
				t.Fatalf("prix=%d err=%v attendu=%d", got.Items[0].UnitPrice, err, test.want)
			}
		})
	}
}

func TestPriceCheckoutStockCoverage(t *testing.T) {
	for _, test := range []struct {
		name  string
		stock StockMilliUnits
		want  error
	}{
		{"zero", 0, ErrInsufficientStock},
		{"lower", 999, ErrInsufficientStock},
		{"exact", 1000, nil},
		{"greater", 1001, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &checkoutPricingStoreDouble{products: []LockedProduct{pricingProduct(t, 1, "KG", true, 5000)}, stocks: []LockedStock{{ProductID: 1, Available: test.stock}}}
			_, err := PriceCheckout(context.Background(), store, onePricingRequest(t, "1.000"), companyCustomer(), time.Now())
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v attendue=%v", err, test.want)
			}
		})
	}
}

func TestPriceCheckoutKGUsesPackageCountForStockAndWeightForPricing(t *testing.T) {
	weight := "1.500"
	product := pricingProduct(t, 1, "KG", true, 3500)
	product.WeightKG = &weight
	quantity := mustPricingQuantity(t, "2")
	for _, test := range []struct {
		stock StockMilliUnits
		want  error
	}{{1000, ErrInsufficientStock}, {2000, nil}} {
		store := &checkoutPricingStoreDouble{products: []LockedProduct{product}, stocks: []LockedStock{{ProductID: 1, Available: test.stock}}}
		got, err := PriceCheckout(context.Background(), store, ParsedCheckoutRequest{Items: []ParsedCheckoutItem{{ProductID: 1, Quantity: quantity}}}, companyCustomer(), time.Now())
		if !errors.Is(err, test.want) {
			t.Fatalf("stock=%d error=%v want=%v", test.stock, err, test.want)
		}
		if err == nil && (got.Items[0].LineHTExact.PostgreSQLString() != "10500.000" || got.Items[0].Quantity.PostgreSQLString() != "2.000") {
			t.Fatalf("priced item=%+v", got.Items[0])
		}
	}
}

func TestPriceCheckoutUsesQuantityThresholdForPackageV2Units(t *testing.T) {
	minimum := int32(3)
	for _, test := range []struct {
		name      string
		unit      string
		quantity  string
		normal    UnitPriceCents
		promotion int32
		weight    *string
		wantPrice UnitPriceCents
		wantExact string
	}{
		{"kg_below", "KG", "2", 3500, 3150, stringPointer("1.500"), 3500, "10500.000"},
		{"kg_exact", "KG", "3", 3500, 3150, stringPointer("1.500"), 3150, "14175.000"},
		{"kg_fractional_cents", "KG", "3", 3500, 595, stringPointer("1.500"), 595, "2677.500"},
		{"piece", "PIECE", "3", 400, 350, nil, 350, "1050.000"},
		{"colis", "COLIS", "3", 400, 350, nil, 350, "1050.000"},
		{"bouteille", "BOUTEILLE", "3", 400, 350, nil, 350, "1050.000"},
	} {
		t.Run(test.name, func(t *testing.T) {
			product := pricingProduct(t, 1, test.unit, true, test.normal)
			product.WeightKG = test.weight
			product.Promotion = pricingPromotion(test.promotion, true, nil, nil)
			product.Promotion.MinimumQuantity = &minimum
			quantity := mustPricingQuantity(t, test.quantity)
			item, err := priceLockedProduct(product, quantity, time.Now())
			if err != nil || item.UnitPrice != test.wantPrice || item.LineHTExact.PostgreSQLString() != test.wantExact {
				t.Fatalf("item=%+v error=%v", item, err)
			}
		})
	}
}

func TestPriceLockedLegacyLineDoesNotApplyPackageThreshold(t *testing.T) {
	minimum := int32(1)
	product := pricingProduct(t, 1, "PIECE", true, 400)
	product.Promotion = pricingPromotion(350, true, nil, nil)
	product.Promotion.MinimumQuantity = &minimum
	item, err := priceLockedProductForModel(product, mustPricingQuantity(t, "3"), LinePricingModelLegacy, time.Now())
	if err != nil || item.UnitPrice != 400 {
		t.Fatalf("legacy threshold behavior changed: item=%+v error=%v", item, err)
	}
}

func TestPriceCheckoutReevaluatesCurrentThresholdAuthority(t *testing.T) {
	minimum := int32(3)
	product := pricingProduct(t, 1, "PIECE", true, 3500)
	product.Promotion = pricingPromotion(3150, true, nil, nil)
	product.Promotion.MinimumQuantity = &minimum
	quantity := mustPricingQuantity(t, "3")

	first, err := priceLockedProduct(product, quantity, time.Now())
	if err != nil || first.UnitPrice != 3150 {
		t.Fatalf("initial cart-equivalent price=%+v error=%v", first, err)
	}
	product.Promotion.PromotionalPriceCents = 3000
	changedPrice, err := priceLockedProduct(product, quantity, time.Now())
	if err != nil || changedPrice.UnitPrice != 3000 {
		t.Fatalf("changed promotion price=%+v error=%v", changedPrice, err)
	}
	changedMinimum := int32(4)
	product.Promotion.MinimumQuantity = &changedMinimum
	changedThreshold, err := priceLockedProduct(product, quantity, time.Now())
	if err != nil || changedThreshold.UnitPrice != 3500 {
		t.Fatalf("changed threshold price=%+v error=%v", changedThreshold, err)
	}
	expired := time.Now().Add(-time.Second)
	product.Promotion.MinimumQuantity = &minimum
	product.Promotion.EndsAt = &expired
	expiredPrice, err := priceLockedProduct(product, quantity, time.Now())
	if err != nil || expiredPrice.UnitPrice != 3500 {
		t.Fatalf("expired promotion price=%+v error=%v", expiredPrice, err)
	}
}

func TestPriceCheckoutRejectsInvalidKGWeights(t *testing.T) {
	for _, weight := range []*string{nil, stringPointer("0"), stringPointer("-1.000")} {
		product := pricingProduct(t, 1, "KG", true, 3500)
		product.WeightKG = weight
		store := &checkoutPricingStoreDouble{products: []LockedProduct{product}}
		_, err := PriceCheckout(context.Background(), store, onePricingRequest(t, "1"), companyCustomer(), time.Now())
		if !errors.Is(err, ErrInvalidPackageWeight) || len(store.stockCalls) != 0 {
			t.Fatalf("weight=%v error=%v stockCalls=%v", weight, err, store.stockCalls)
		}
	}
}

func TestPriceCheckoutPropagatesRepositoryErrorsAndRejectsInconsistentResults(t *testing.T) {
	productMissing := ProductNotFoundError{ProductID: 1}
	stockMissing := StockNotFoundError{ProductID: 1}
	for _, test := range []struct {
		name  string
		store *checkoutPricingStoreDouble
		want  error
	}{
		{"product_absent", &checkoutPricingStoreDouble{productsErr: productMissing}, ErrProductNotFound},
		{"stock_absent", &checkoutPricingStoreDouble{products: []LockedProduct{pricingProduct(t, 1, "KG", true, 5000)}, stocksErr: stockMissing}, ErrStockNotFound},
		{"products_mismatch", &checkoutPricingStoreDouble{products: []LockedProduct{}}, errInconsistentCheckoutProducts},
		{"stocks_mismatch", &checkoutPricingStoreDouble{products: []LockedProduct{pricingProduct(t, 1, "KG", true, 5000)}, stocks: []LockedStock{}}, errInconsistentCheckoutStocks},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := PriceCheckout(context.Background(), test.store, onePricingRequest(t, "1.000"), companyCustomer(), time.Now())
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v attendue=%v", err, test.want)
			}
		})
	}
}

func TestPriceCheckoutMinimumUsesRoundedTotalHT(t *testing.T) {
	for _, test := range []struct {
		name    string
		weight  string
		company bool
		want    error
	}{
		{"individual_39_970", "39.970", false, ErrMinimumOrderAmount},
		{"individual_39_980", "39.980", false, nil},
		{"individual_39_990", "39.990", false, nil},
		{"individual_40_000", "40.000", false, nil},
		{"company_below", "1.000", true, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			quantity := mustPricingQuantity(t, "1.000")
			product := pricingProduct(t, 1, "KG", true, 100)
			product.WeightKG = &test.weight
			store := &checkoutPricingStoreDouble{products: []LockedProduct{product}, stocks: []LockedStock{{ProductID: 1, Available: 1000}}}
			customer := ResolvedCustomer{}
			if test.company {
				customer = companyCustomer()
			}
			got, err := PriceCheckout(context.Background(), store, ParsedCheckoutRequest{Items: []ParsedCheckoutItem{{ProductID: 1, Quantity: quantity}}}, customer, time.Now())
			if !errors.Is(err, test.want) {
				t.Fatalf("total=%s erreur=%v attendue=%v", got.Totals.TotalHTCents.PostgreSQLString(), err, test.want)
			}
		})
	}
}

func TestPriceCheckoutTotalsRoundTheExactSumNotRoundedLines(t *testing.T) {
	quantity := mustPricingQuantity(t, "1.000")
	products := []LockedProduct{
		pricingProduct(t, 1, "KG", true, 1),
		pricingProduct(t, 2, "KG", true, 1),
	}
	weight := "0.001"
	products[0].WeightKG, products[1].WeightKG = &weight, &weight
	stocks := []LockedStock{{ProductID: 1, Available: 1000}, {ProductID: 2, Available: 1000}}
	request := ParsedCheckoutRequest{Items: []ParsedCheckoutItem{
		{ProductID: 1, Quantity: quantity},
		{ProductID: 2, Quantity: quantity},
	}}
	got, err := PriceCheckout(context.Background(), &checkoutPricingStoreDouble{products: products, stocks: stocks}, request, companyCustomer(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.Items[0].LineHTExact.PostgreSQLString() != "0.001" || got.Items[0].LineTotal.PostgreSQLString() != "0" ||
		got.Items[1].LineTotal.PostgreSQLString() != "0" || got.Totals.TotalHTExact.PostgreSQLString() != "0.002" ||
		got.Totals.TotalHTCents.PostgreSQLString() != "0" {
		t.Fatalf("ROUND(SUM) non respecté: %+v", got)
	}
}

func TestPriceCheckoutRoundsFinalHTToFiveCents(t *testing.T) {
	for _, test := range []struct {
		weight    string
		wantExact string
		wantTotal string
	}{
		{"173.720", "17372.000", "17370"},
		{"173.740", "17374.000", "17375"},
	} {
		quantity := mustPricingQuantity(t, "1.000")
		product := pricingProduct(t, 1, "KG", true, 100)
		product.WeightKG = &test.weight
		store := &checkoutPricingStoreDouble{
			products: []LockedProduct{product},
			stocks:   []LockedStock{{ProductID: 1, Available: 1000}},
		}
		got, err := PriceCheckout(context.Background(), store, ParsedCheckoutRequest{Items: []ParsedCheckoutItem{{
			ProductID: 1, Quantity: quantity,
		}}}, companyCustomer(), time.Now())
		if err != nil || got.Totals.TotalHTExact.PostgreSQLString() != test.wantExact ||
			got.Totals.TotalHTCents.PostgreSQLString() != test.wantTotal {
			t.Fatalf("poids=%s totaux=%s/%s err=%v", test.weight,
				got.Totals.TotalHTExact.PostgreSQLString(), got.Totals.TotalHTCents.PostgreSQLString(), err)
		}
	}
}

func TestPriceCheckoutCanonicalInputIsDeterministic(t *testing.T) {
	first, err := ValidateCheckoutRequest(CheckoutRequest{IdempotencyKey: "same", Items: []CheckoutItemRequest{{ProductID: 2, Quantity: "1.000"}, {ProductID: 1, Quantity: "2.000"}}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := ValidateCheckoutRequest(CheckoutRequest{IdempotencyKey: "same", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "2.000"}, {ProductID: 2, Quantity: "1.000"}}})
	if err != nil {
		t.Fatal(err)
	}
	products := []LockedProduct{pricingProduct(t, 1, "PIECE", true, 2000), pricingProduct(t, 2, "PIECE", true, 1000)}
	stocks := []LockedStock{{ProductID: 1, Available: 2000}, {ProductID: 2, Available: 1000}}
	one, err := PriceCheckout(context.Background(), &checkoutPricingStoreDouble{products: products, stocks: stocks}, first, companyCustomer(), time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	two, err := PriceCheckout(context.Background(), &checkoutPricingStoreDouble{products: products, stocks: stocks}, second, companyCustomer(), time.Unix(1, 0))
	if err != nil || !reflect.DeepEqual(one, two) {
		t.Fatalf("résultats non déterministes: one=%+v two=%+v err=%v", one, two, err)
	}
}

func pricingProduct(t *testing.T, id int64, unit string, active bool, price UnitPriceCents) LockedProduct {
	t.Helper()
	var weight *string
	if unit == "KG" {
		value := "1.000"
		weight = &value
	}
	return LockedProduct{ID: id, Reference: "REF", Name: "Produit", Unit: unit, WeightKG: weight, Active: active, NormalPrice: price, VATRate: mustPricingVAT(t, "8.10")}
}

func pricingPromotion(price int32, active bool, startsAt, endsAt *time.Time) *promotions.Promotion {
	return &promotions.Promotion{PromotionalPriceCents: price, Active: active, StartsAt: startsAt, EndsAt: endsAt}
}

func stringPointer(value string) *string { return &value }

func onePricingRequest(t *testing.T, quantity string) ParsedCheckoutRequest {
	t.Helper()
	return ParsedCheckoutRequest{Items: []ParsedCheckoutItem{{ProductID: 1, Quantity: mustPricingQuantity(t, quantity)}}}
}

func mustPricingQuantity(t *testing.T, value string) Quantity {
	t.Helper()
	quantity, err := ParseQuantity(value)
	if err != nil {
		t.Fatal(err)
	}
	return quantity
}

func mustPricingVAT(t *testing.T, value string) VATRate {
	t.Helper()
	rate, err := ParseVATRate(value)
	if err != nil {
		t.Fatal(err)
	}
	return rate
}

func companyCustomer() ResolvedCustomer {
	companyID := int64(1)
	return ResolvedCustomer{CompanyID: &companyID}
}
