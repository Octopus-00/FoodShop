package catalog

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/promotions"
)

type serviceRepositoryDouble struct {
	categories     []Category
	products       ProductPage
	imagePath      *string
	err            error
	imageErr       error
	listContext    context.Context
	imageContext   context.Context
	filter         ProductFilter
	language       Language
	imageProductID int64
}

func (r *serviceRepositoryDouble) ListCategories(ctx context.Context, audience catalogaudience.Audience, language Language) ([]Category, error) {
	r.listContext, r.language = ctx, language
	return r.categories, r.err
}

func (r *serviceRepositoryDouble) ListProducts(ctx context.Context, audience catalogaudience.Audience, filter ProductFilter) (ProductPage, error) {
	r.listContext, r.filter = ctx, filter
	return r.products, r.err
}

func (r *serviceRepositoryDouble) FindVisibleProductImagePath(ctx context.Context, audience catalogaudience.Audience, id int64) (*string, error) {
	r.imageContext, r.imageProductID = ctx, id
	return r.imagePath, r.imageErr
}

// Cette suite fige la projection Catalogue autour d'un instant logique unique ; le test concurrent
// vérifie que cet instant injecté reste isolé entre requêtes.
func TestServiceListCategoriesDelegatesContextAndErrors(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "value")
	want := []Category{{ID: 1, Name: "A", Subcategories: []Subcategory{}}}
	repository := &serviceRepositoryDouble{categories: want}
	got, err := NewService(repository, nil).ListCategories(ctx, catalogaudience.Individual, LanguageDE)
	if err != nil || repository.listContext != ctx || repository.language != LanguageDE || len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("categories=%+v context=%v error=%v", got, repository.listContext == ctx, err)
	}

	sentinel := errors.New("repository failed")
	repository.err = sentinel
	got, err = NewService(repository, nil).ListCategories(ctx, catalogaudience.Individual, LanguageEN)
	if got != nil || !errors.Is(err, sentinel) {
		t.Fatalf("failure categories=%+v error=%v", got, err)
	}
}

func TestServiceListProductsUsesOneLogicalInstant(t *testing.T) {
	boundary := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	starts, ends := boundary, boundary
	repository := &serviceRepositoryDouble{products: ProductPage{Total: 2, Items: []Product{
		serviceProduct(t, 1, &promotions.Promotion{ID: 1, ProductID: 1, PromotionalPriceCents: 400, Active: true, StartsAt: &starts}),
		serviceProduct(t, 2, &promotions.Promotion{ID: 2, ProductID: 2, PromotionalPriceCents: 400, Active: true, EndsAt: &ends}),
	}}}
	var clockCalls int
	service := NewService(repository, func() time.Time {
		clockCalls++
		return boundary
	})
	filter := ProductFilter{Page: 3, Limit: 40}
	page, err := service.ListProducts(context.Background(), catalogaudience.Individual, filter)
	if err != nil {
		t.Fatal(err)
	}
	if clockCalls != 1 || repository.filter != filter {
		t.Fatalf("clock calls/filter=%d/%+v", clockCalls, repository.filter)
	}
	if page.Page != 3 || page.Limit != 40 || page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("page=%+v", page)
	}
	if !page.Items[0].Price.IsPromotional || page.Items[0].Price.EffectiveNet != 400 {
		t.Fatalf("inclusive start=%+v", page.Items[0].Price)
	}
	if page.Items[1].Price.IsPromotional || page.Items[1].Price.EffectiveNet != 450 {
		t.Fatalf("exclusive end=%+v", page.Items[1].Price)
	}
}

func TestServicePromotionStates(t *testing.T) {
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute), now.Add(time.Minute)
	tests := []struct {
		name      string
		promotion *promotions.Promotion
		applied   bool
	}{
		{"absent", nil, false},
		{"inactive", &promotions.Promotion{PromotionalPriceCents: 400, Active: false}, false},
		{"future", &promotions.Promotion{PromotionalPriceCents: 400, Active: true, StartsAt: &future}, false},
		{"before end", &promotions.Promotion{PromotionalPriceCents: 400, Active: true, EndsAt: &future}, true},
		{"expired", &promotions.Promotion{PromotionalPriceCents: 400, Active: true, EndsAt: &past}, false},
		{"unbounded", &promotions.Promotion{PromotionalPriceCents: 400, Active: true}, true},
		{"invalid price", &promotions.Promotion{PromotionalPriceCents: 450, Active: true}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &serviceRepositoryDouble{products: ProductPage{Items: []Product{serviceProduct(t, 1, test.promotion)}, Total: 1}}
			page, err := NewService(repository, func() time.Time { return now }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
			if err != nil {
				t.Fatal(err)
			}
			price := page.Items[0].Price
			if price.IsPromotional != test.applied {
				t.Fatalf("IsPromotional=%v", price.IsPromotional)
			}
			wantEffective := orders.UnitPriceCents(450)
			if test.applied {
				wantEffective = 400
			}
			if price.NormalNet != 450 || price.EffectiveNet != wantEffective {
				t.Fatalf("price=%+v", price)
			}
		})
	}
}

func TestServiceListProductsDoesNotApplyThresholdWithoutQuantity(t *testing.T) {
	minimum := int32(3)
	promotion := &promotions.Promotion{PromotionalPriceCents: 400, MinimumQuantity: &minimum, Active: true}
	repository := &serviceRepositoryDouble{products: ProductPage{Items: []Product{serviceProduct(t, 1, promotion)}, Total: 1}}
	page, err := NewService(repository, func() time.Time { return time.Now() }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if err != nil {
		t.Fatal(err)
	}
	if price := page.Items[0].Price; price.IsPromotional || price.EffectiveNet != price.NormalNet {
		t.Fatalf("threshold exposed as effective without quantity: %+v", price)
	}
	offer := page.Items[0].PromotionOffer
	if offer == nil || offer.MinimumQuantity != 3 || offer.FinalNet != 400 || offer.FinalGross.PostgreSQLString() != "410" {
		t.Fatalf("threshold offer=%+v", offer)
	}
}

func TestServiceThresholdOfferUsesPromotionTemporalValidity(t *testing.T) {
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute), now.Add(time.Minute)
	minimum := int32(3)
	tests := []struct {
		name      string
		promotion promotions.Promotion
		visible   bool
	}{
		{"active", promotions.Promotion{PromotionalPriceCents: 400, MinimumQuantity: &minimum, Active: true}, true},
		{"inactive", promotions.Promotion{PromotionalPriceCents: 400, MinimumQuantity: &minimum}, false},
		{"before start", promotions.Promotion{PromotionalPriceCents: 400, MinimumQuantity: &minimum, Active: true, StartsAt: &future}, false},
		{"at start", promotions.Promotion{PromotionalPriceCents: 400, MinimumQuantity: &minimum, Active: true, StartsAt: &now}, true},
		{"before end", promotions.Promotion{PromotionalPriceCents: 400, MinimumQuantity: &minimum, Active: true, EndsAt: &future}, true},
		{"at end", promotions.Promotion{PromotionalPriceCents: 400, MinimumQuantity: &minimum, Active: true, EndsAt: &now}, false},
		{"expired", promotions.Promotion{PromotionalPriceCents: 400, MinimumQuantity: &minimum, Active: true, EndsAt: &past}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			product := serviceProduct(t, 1, &test.promotion)
			page, err := NewService(&serviceRepositoryDouble{products: ProductPage{Items: []Product{product}, Total: 1}}, func() time.Time { return now }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
			if err != nil {
				t.Fatal(err)
			}
			if (page.Items[0].PromotionOffer != nil) != test.visible {
				t.Fatalf("offer=%+v visible=%v", page.Items[0].PromotionOffer, test.visible)
			}
			if page.Items[0].Price.IsPromotional || page.Items[0].Price.EffectiveNet != 450 {
				t.Fatalf("threshold changed current price: %+v", page.Items[0].Price)
			}
		})
	}
}

func TestServiceGrossPricesUseOrdersRounding(t *testing.T) {
	rate, err := orders.ParseVATRate("2.60")
	if err != nil {
		t.Fatal(err)
	}
	product := serviceProduct(t, 1, &promotions.Promotion{PromotionalPriceCents: 400, Active: true})
	product.TaxRate = rate
	page, err := NewService(&serviceRepositoryDouble{products: ProductPage{Items: []Product{product}, Total: 1}}, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if err != nil {
		t.Fatal(err)
	}
	price := page.Items[0].Price
	if price.NormalGross.PostgreSQLString() != "462" || price.EffectiveGross.PostgreSQLString() != "410" {
		t.Fatalf("normal/effective gross=%s/%s", price.NormalGross.PostgreSQLString(), price.EffectiveGross.PostgreSQLString())
	}

	roundingRate, _ := orders.ParseVATRate("1.00")
	net, _ := orders.NewUnitPriceCents(50)
	gross, err := grossUnitPrice(net, roundingRate)
	if err != nil || gross.PostgreSQLString() != "51" {
		t.Fatalf("half-cent rounding=%s, %v", gross.PostgreSQLString(), err)
	}
}

func TestServicePreservesFieldsNullabilityExactStringsAndIDs(t *testing.T) {
	unitQuantity, contentValue, contentUnit, weight, origin := "1.250", "0.330", "ML", "2.125", "Suisse"
	product := serviceProduct(t, math.MaxInt64, nil)
	product.UnitQuantity, product.UnitContentValue = &unitQuantity, &contentValue
	product.UnitContentUnit, product.WeightKg, product.Origin = &contentUnit, &weight, &origin
	product.Detail = nil
	product.HasPositiveStock = true
	product.HasImage = true
	imagePath := "products/42/0123456789abcdef0123456789abcdef.png"
	product.ImagePath = &imagePath
	repository := &serviceRepositoryDouble{products: ProductPage{Items: []Product{product}, Total: 1}}
	page, err := NewService(repository, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if err != nil {
		t.Fatal(err)
	}
	got := page.Items[0]
	wantRevision := imageRevision(&imagePath)
	if got.ID != math.MaxInt64 || got.Detail != nil || !got.Available || !got.HasImage ||
		got.ImageRevision == nil || wantRevision == nil || *got.ImageRevision != *wantRevision ||
		value(got.UnitQuantity) != "1.250" || value(got.UnitContentValue) != "0.330" ||
		value(got.UnitContentUnit) != "ML" || value(got.WeightKg) != "2.125" || value(got.Origin) != "Suisse" {
		t.Fatalf("projection=%+v", got)
	}
	// La projection possède ses propres pointeurs et ne modifie pas le record lu.
	*got.Origin = "modifié"
	if *product.Origin != "Suisse" {
		t.Fatal("projection aliases repository pointer")
	}
}

func TestServiceOmitsImageRevisionWithoutCustomImage(t *testing.T) {
	product := serviceProduct(t, 1, nil)
	product.HasImage = false
	product.ImagePath = nil
	page, err := NewService(&serviceRepositoryDouble{products: ProductPage{Items: []Product{product}, Total: 1}}, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if err != nil || len(page.Items) != 1 || page.Items[0].ImageRevision != nil {
		t.Fatalf("page=%+v err=%v", page, err)
	}
}

func TestServiceEmptyBeyondOrderAndFailure(t *testing.T) {
	empty, err := NewService(&serviceRepositoryDouble{products: ProductPage{Items: []Product{}, Total: 0}}, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.Total != 0 {
		t.Fatalf("empty page=%+v, %v", empty, err)
	}
	beyond, err := NewService(&serviceRepositoryDouble{products: ProductPage{Items: []Product{}, Total: 7}}, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 10, Limit: 2})
	if err != nil || beyond.Items == nil || beyond.Total != 7 || beyond.Page != 10 {
		t.Fatalf("beyond page=%+v, %v", beyond, err)
	}

	first, second := serviceProduct(t, 8, nil), serviceProduct(t, 3, nil)
	ordered, err := NewService(&serviceRepositoryDouble{products: ProductPage{Items: []Product{first, second}, Total: 2}}, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if err != nil || ordered.Items[0].ID != 8 || ordered.Items[1].ID != 3 {
		t.Fatalf("service reordered items: %+v, %v", ordered.Items, err)
	}

	sentinel := errors.New("repository failed")
	failed, err := NewService(&serviceRepositoryDouble{err: sentinel}, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if !errors.Is(err, sentinel) || failed.Items != nil || failed.Total != 0 {
		t.Fatalf("failure page=%+v error=%v", failed, err)
	}
}

func TestServiceRejectsInvalidPersistedPriceAndSupportsMaximumInt32(t *testing.T) {
	invalid := serviceProduct(t, 1, nil)
	invalid.PriceCents = 0
	page, err := NewService(&serviceRepositoryDouble{products: ProductPage{Items: []Product{invalid}, Total: 1}}, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if !errors.Is(err, orders.ErrInvalidUnitPrice) || page.Items != nil {
		t.Fatalf("invalid persisted price page=%+v error=%v", page, err)
	}

	maximum := serviceProduct(t, 1, nil)
	maximum.PriceCents = math.MaxInt32
	maximum.TaxRate, _ = orders.ParseVATRate("999.99")
	page, err = NewService(&serviceRepositoryDouble{products: ProductPage{Items: []Product{maximum}, Total: 1}}, func() time.Time { return time.Time{} }).ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
	if err != nil || page.Items[0].Price.NormalGross.PostgreSQLString() != "23622105369" {
		t.Fatalf("maximum gross=%+v error=%v", page, err)
	}
}

func TestServiceImageDelegation(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "value")
	path := "catalog/image.png"
	repository := &serviceRepositoryDouble{imagePath: &path}
	got, err := NewService(repository, nil).FindVisibleProductImagePath(ctx, catalogaudience.Individual, math.MaxInt64)
	if err != nil || value(got) != path || repository.imageContext != ctx || repository.imageProductID != math.MaxInt64 {
		t.Fatalf("path=%v context=%v id=%d error=%v", got, repository.imageContext == ctx, repository.imageProductID, err)
	}
	repository.imagePath, repository.imageErr = nil, ErrVisibleProductNotFound
	got, err = NewService(repository, nil).FindVisibleProductImagePath(ctx, catalogaudience.Individual, 1)
	if got != nil || !errors.Is(err, ErrVisibleProductNotFound) {
		t.Fatalf("not found path=%v error=%v", got, err)
	}
}

type concurrentServiceRepository struct{ product Product }

func (r concurrentServiceRepository) ListCategories(context.Context, catalogaudience.Audience, Language) ([]Category, error) {
	return []Category{}, nil
}
func (r concurrentServiceRepository) ListProducts(context.Context, catalogaudience.Audience, ProductFilter) (ProductPage, error) {
	return ProductPage{Items: []Product{r.product}, Total: 1}, nil
}
func (r concurrentServiceRepository) FindVisibleProductImagePath(context.Context, catalogaudience.Audience, int64) (*string, error) {
	return nil, nil
}

func TestServiceConcurrentListProducts(t *testing.T) {
	var calls atomic.Int64
	service := NewService(concurrentServiceRepository{product: serviceProduct(t, 1, nil)}, func() time.Time {
		calls.Add(1)
		return time.Unix(1, 0)
	})
	const workers = 16
	var wait sync.WaitGroup
	errorsFound := make(chan error, workers)
	for range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			page, err := service.ListProducts(context.Background(), catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
			if err == nil && (len(page.Items) != 1 || page.Items[0].ID != 1) {
				err = errors.New("unexpected concurrent projection")
			}
			errorsFound <- err
		}()
	}
	wait.Wait()
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != workers {
		t.Fatalf("clock calls=%d", calls.Load())
	}
}

func serviceProduct(t *testing.T, id int64, promotion *promotions.Promotion) Product {
	t.Helper()
	rate, err := orders.ParseVATRate("2.60")
	if err != nil {
		t.Fatal(err)
	}
	weight := "1.000"
	return Product{ID: id, Reference: "REF", Name: "Produit", CategoryID: 2,
		SubcategoryID: 3, PriceCents: 450, Unit: "KG", TaxRate: rate,
		WeightKg: &weight, Promotion: promotion}
}
