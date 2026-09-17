package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/promotions"
)

type cartValidationRepositoryDouble struct {
	*serviceRepositoryDouble
	products  []Product
	err       error
	audience  catalogaudience.Audience
	requested []CartValidationItem
}

func (r *cartValidationRepositoryDouble) FindCartProducts(_ context.Context, audience catalogaudience.Audience, requested []CartValidationItem) ([]Product, error) {
	r.audience, r.requested = audience, requested
	return r.products, r.err
}

func TestValidateCartUsesCurrentPublicationPromotionAndOneInstant(t *testing.T) {
	now := time.Date(2026, 9, 11, 12, 0, 0, 0, time.UTC)
	activeEnd := now.Add(time.Minute)
	product := serviceProduct(t, 7, &promotions.Promotion{
		ID: 3, ProductID: 7, PromotionalPriceCents: 350, Active: true, EndsAt: &activeEnd,
	})
	product.PriceCents = 500
	product.HasPositiveStock = true
	repository := &cartValidationRepositoryDouble{
		serviceRepositoryDouble: &serviceRepositoryDouble{}, products: []Product{product},
	}
	quantity, _ := orders.ParseQuantity("2")
	clockCalls := 0
	result, err := NewService(repository, func() time.Time { clockCalls++; return now }).ValidateCart(
		context.Background(), catalogaudience.Company,
		[]CartValidationItem{{ProductID: 7, Quantity: quantity}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if clockCalls != 1 || repository.audience != catalogaudience.Company || len(repository.requested) != 1 {
		t.Fatalf("clock/audience/request=%d/%s/%+v", clockCalls, repository.audience, repository.requested)
	}
	if len(result.Items) != 1 || result.Items[0].Price.NormalNet != 500 ||
		result.Items[0].Price.EffectiveNet != 350 || !result.Items[0].Price.IsPromotional ||
		!result.Items[0].Available || len(result.UnavailableProductIDs) != 0 {
		t.Fatalf("result=%+v", result)
	}
}

func TestValidateCartUsesTheSamePromotionScheduleAsCheckout(t *testing.T) {
	now := time.Date(2026, 9, 11, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute), now.Add(time.Minute)
	for _, test := range []struct {
		name      string
		promotion *promotions.Promotion
		want      orders.UnitPriceCents
	}{
		{"absent", nil, 450},
		{"future", &promotions.Promotion{PromotionalPriceCents: 300, Active: true, StartsAt: &future}, 450},
		{"active", &promotions.Promotion{PromotionalPriceCents: 300, Active: true, StartsAt: &past, EndsAt: &future}, 300},
		{"expired", &promotions.Promotion{PromotionalPriceCents: 300, Active: true, EndsAt: &past}, 450},
		{"deactivated", &promotions.Promotion{PromotionalPriceCents: 300, Active: false}, 450},
	} {
		t.Run(test.name, func(t *testing.T) {
			product := serviceProduct(t, 1, test.promotion)
			repository := &cartValidationRepositoryDouble{serviceRepositoryDouble: &serviceRepositoryDouble{}, products: []Product{product}}
			quantity, _ := orders.ParseQuantity("1")
			result, err := NewService(repository, func() time.Time { return now }).ValidateCart(
				context.Background(), catalogaudience.Individual,
				[]CartValidationItem{{ProductID: 1, Quantity: quantity}},
			)
			if err != nil || len(result.Items) != 1 || result.Items[0].Price.EffectiveNet != test.want {
				t.Fatalf("result=%+v error=%v", result, err)
			}
		})
	}
}

func TestValidateCartAppliesThresholdFromRequestedPackageCount(t *testing.T) {
	minimum := int32(3)
	promotion := &promotions.Promotion{PromotionalPriceCents: 3150, MinimumQuantity: &minimum, Active: true}
	for _, test := range []struct {
		name     string
		quantity string
		want     orders.UnitPriceCents
	}{{"q1", "1", 3500}, {"q2", "2", 3500}, {"q3", "3", 3150}, {"q4", "4", 3150}, {"q3_back_to_q2", "2", 3500}} {
		t.Run(test.name, func(t *testing.T) {
			product := serviceProduct(t, 1, promotion)
			product.PriceCents = 3500
			quantity, _ := orders.ParseQuantity(test.quantity)
			repository := &cartValidationRepositoryDouble{serviceRepositoryDouble: &serviceRepositoryDouble{}, products: []Product{product}}
			result, err := NewService(repository, nil).ValidateCart(context.Background(), catalogaudience.Company,
				[]CartValidationItem{{ProductID: 1, Quantity: quantity}})
			if err != nil || result.Items[0].Price.EffectiveNet != test.want {
				t.Fatalf("quantity=%s result=%+v error=%v", test.quantity, result, err)
			}
		})
	}
}

func TestValidateCartPreservesRequestOrderAndHidesMissingProducts(t *testing.T) {
	repository := &cartValidationRepositoryDouble{
		serviceRepositoryDouble: &serviceRepositoryDouble{},
		products:                []Product{serviceProduct(t, 9, nil), serviceProduct(t, 7, nil)},
	}
	q, _ := orders.ParseQuantity("1")
	result, err := NewService(repository, nil).ValidateCart(context.Background(), catalogaudience.Individual,
		[]CartValidationItem{{ProductID: 7, Quantity: q}, {ProductID: 8, Quantity: q}, {ProductID: 9, Quantity: q}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 2 || result.Items[0].ID != 7 || result.Items[1].ID != 9 ||
		len(result.UnavailableProductIDs) != 1 || result.UnavailableProductIDs[0] != 8 {
		t.Fatalf("result=%+v", result)
	}
}

func TestValidateCartRejectsInvalidRequestsAndRepositoryFailures(t *testing.T) {
	q, _ := orders.ParseQuantity("1")
	repository := &cartValidationRepositoryDouble{serviceRepositoryDouble: &serviceRepositoryDouble{}}
	service := NewService(repository, nil)
	for _, requested := range [][]CartValidationItem{
		nil,
		{{ProductID: 0, Quantity: q}},
		{{ProductID: 1, Quantity: q}, {ProductID: 1, Quantity: q}},
	} {
		if _, err := service.ValidateCart(context.Background(), catalogaudience.Individual, requested); !errors.Is(err, ErrInvalidCartValidation) {
			t.Fatalf("request=%+v error=%v", requested, err)
		}
	}
	repository.err = errors.New("database unavailable")
	if _, err := service.ValidateCart(context.Background(), catalogaudience.Individual, []CartValidationItem{{ProductID: 1, Quantity: q}}); err == nil {
		t.Fatal("repository failure accepted")
	}
}

func TestValidateCartRejectsFractionalCountableQuantity(t *testing.T) {
	q, _ := orders.ParseQuantity("1.5")
	product := serviceProduct(t, 1, nil)
	product.Unit = "PIECE"
	repository := &cartValidationRepositoryDouble{serviceRepositoryDouble: &serviceRepositoryDouble{}, products: []Product{product}}
	_, err := NewService(repository, nil).ValidateCart(context.Background(), catalogaudience.Individual,
		[]CartValidationItem{{ProductID: 1, Quantity: q}})
	if !errors.Is(err, ErrInvalidCartValidation) {
		t.Fatalf("error=%v", err)
	}
}

func TestValidateCartRejectsFractionalKGAndUnsupportedUnits(t *testing.T) {
	fractional, _ := orders.ParseQuantity("1.5")
	integer, _ := orders.ParseQuantity("1")
	for _, test := range []struct {
		name     string
		unit     string
		weight   *string
		quantity orders.Quantity
	}{
		{"kg_fractional", "KG", stringPointer("1.500"), fractional},
		{"kg_without_weight", "KG", nil, integer},
		{"g", "G", nil, integer},
		{"l", "L", nil, integer},
		{"ml", "ML", nil, integer},
	} {
		t.Run(test.name, func(t *testing.T) {
			product := serviceProduct(t, 1, nil)
			product.Unit, product.WeightKg = test.unit, test.weight
			repository := &cartValidationRepositoryDouble{serviceRepositoryDouble: &serviceRepositoryDouble{}, products: []Product{product}}
			_, err := NewService(repository, nil).ValidateCart(context.Background(), catalogaudience.Individual,
				[]CartValidationItem{{ProductID: 1, Quantity: test.quantity}})
			if !errors.Is(err, ErrInvalidCartValidation) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func stringPointer(value string) *string { return &value }
