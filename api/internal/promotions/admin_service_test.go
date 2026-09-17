package promotions

import (
	"context"
	"errors"
	"foodshop/api/internal/products"
	"testing"
	"time"
)

type adminRepoStub struct {
	list      AdminListResult
	item      AdminPromotion
	promotion Promotion
	err       error
	created   AdminCreateInput
	updated   AdminUpdateInput
}

func (s *adminRepoStub) ListAdmin(context.Context, AdminListInput) (AdminListResult, error) {
	return s.list, s.err
}
func (s *adminRepoStub) CreateAdmin(_ context.Context, input AdminCreateInput) (Promotion, error) {
	s.created = input
	return s.promotion, s.err
}
func (s *adminRepoStub) UpdateAdmin(_ context.Context, _ int64, input AdminUpdateInput) (Promotion, error) {
	s.updated = input
	return s.promotion, s.err
}
func (s *adminRepoStub) DisableAdmin(context.Context, int64) error { return s.err }
func (s *adminRepoStub) GetAdmin(context.Context, int64) (AdminPromotion, error) {
	return s.item, s.err
}
func (s *adminRepoStub) GetByProductID(context.Context, int64) (Promotion, error) {
	return s.promotion, s.err
}

type adminProductStub struct {
	p   products.AdminProduct
	err error
}

func (s adminProductStub) GetByID(context.Context, int64) (products.AdminProduct, error) {
	return s.p, s.err
}
func TestProjectAdminPromotionBoundaries(t *testing.T) {
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Second)
	future := now.Add(time.Second)
	for _, tc := range []struct {
		name string
		p    Promotion
		want string
	}{{"no dates", Promotion{Active: true}, "EFFECTIVE"}, {"at start", Promotion{Active: true, StartsAt: &now}, "EFFECTIVE"}, {"future", Promotion{Active: true, StartsAt: &future}, "SCHEDULED"}, {"before end", Promotion{Active: true, EndsAt: &future}, "EFFECTIVE"}, {"at end", Promotion{Active: true, EndsAt: &now}, "EXPIRED"}, {"expired", Promotion{Active: true, EndsAt: &past}, "EXPIRED"}, {"inactive", Promotion{}, "INACTIVE"}} {
		t.Run(tc.name, func(t *testing.T) {
			if got := projectAdminPromotion(tc.p, "R", "N", 100, now).Status; got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}
func TestAdminServiceCreateValidationAndConflict(t *testing.T) {
	valid := AdminCreateInput{ProductID: 1, PromotionalPriceCents: 50, Active: true}
	for _, tc := range []struct {
		name               string
		input              AdminCreateInput
		product            products.AdminProduct
		repoErr, errorWant error
	}{{"zero", AdminCreateInput{}, products.AdminProduct{}, nil, ErrInvalidPromotion}, {"inactive", valid, products.AdminProduct{Product: products.Product{ID: 1, PriceCents: 100}}, nil, ErrProductNotFound}, {"normal price", valid, products.AdminProduct{Product: products.Product{ID: 1, PriceCents: 50, Active: true}}, nil, ErrPromotionPriceConflict}, {"duplicate", valid, products.AdminProduct{Product: products.Product{ID: 1, PriceCents: 100, Active: true}}, ErrPromotionExists, ErrPromotionExists}} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &adminRepoStub{err: tc.repoErr}
			service := NewAdminService(repo, adminProductStub{p: tc.product})
			_, err := service.Create(context.Background(), tc.input)
			if !errors.Is(err, tc.errorWant) {
				t.Fatalf("got %v want %v", err, tc.errorWant)
			}
		})
	}
}

func TestAdminServiceValidatesMinimumQuantity(t *testing.T) {
	product := products.AdminProduct{Product: products.Product{ID: 1, PriceCents: 100, Active: true}}
	for _, minimum := range []int32{0, -1} {
		repository := &adminRepoStub{}
		service := NewAdminService(repository, adminProductStub{p: product})
		if _, err := service.Create(context.Background(), AdminCreateInput{ProductID: 1, PromotionalPriceCents: 50, MinimumQuantity: &minimum, Active: true}); !errors.Is(err, ErrInvalidPromotion) {
			t.Fatalf("create minimum=%d error=%v", minimum, err)
		}
		if _, err := service.Update(context.Background(), 1, AdminUpdateInput{PromotionalPriceCents: 50, MinimumQuantity: &minimum, MinimumQuantityPresent: true, Active: true}); !errors.Is(err, ErrInvalidPromotion) {
			t.Fatalf("update minimum=%d error=%v", minimum, err)
		}
	}
}

func TestAdminServiceAcceptsStandardAndThresholdMinimumQuantity(t *testing.T) {
	product := products.AdminProduct{Product: products.Product{ID: 1, PriceCents: 100, Active: true}}
	for _, test := range []struct {
		name    string
		minimum *int32
	}{
		{"standard", nil},
		{"minimum_one", int32Pointer(1)},
		{"minimum_three", int32Pointer(3)},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &adminRepoStub{}
			service := NewAdminService(repository, adminProductStub{p: product})
			if _, err := service.Create(context.Background(), AdminCreateInput{ProductID: 1, PromotionalPriceCents: 50, MinimumQuantity: test.minimum, Active: true}); err != nil {
				t.Fatal(err)
			}
			if !sameInt32Pointer(repository.created.MinimumQuantity, test.minimum) {
				t.Fatalf("repository input=%+v", repository.created)
			}
		})
	}
}

func TestAdminServicePatchPreservesOrReplacesMinimumQuantity(t *testing.T) {
	currentMinimum := int32(3)
	for _, test := range []struct {
		name        string
		input       AdminUpdateInput
		wantMinimum *int32
	}{
		{"absent_preserves", AdminUpdateInput{PromotionalPriceCents: 50, Active: true}, &currentMinimum},
		{"explicit_null_clears", AdminUpdateInput{PromotionalPriceCents: 50, MinimumQuantityPresent: true, Active: true}, nil},
		{"three_to_five", AdminUpdateInput{PromotionalPriceCents: 50, MinimumQuantity: int32Pointer(5), MinimumQuantityPresent: true, Active: true}, int32Pointer(5)},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &adminRepoStub{item: AdminPromotion{Promotion: Promotion{ID: 1, ProductID: 2, MinimumQuantity: &currentMinimum}, NormalPriceCents: 100}, promotion: Promotion{ID: 1, ProductID: 2}}
			service := NewAdminService(repository, adminProductStub{})
			if _, err := service.Update(context.Background(), 1, test.input); err != nil {
				t.Fatal(err)
			}
			if !sameInt32Pointer(repository.updated.MinimumQuantity, test.wantMinimum) {
				t.Fatalf("repository input=%+v", repository.updated)
			}
		})
	}
}
func TestAdminListValidation(t *testing.T) {
	service := NewAdminService(&adminRepoStub{}, adminProductStub{})
	for _, input := range []AdminListInput{{Page: -1}, {Limit: 101}, {Status: "UNKNOWN"}, {Search: string(make([]rune, 101))}} {
		if _, err := service.List(context.Background(), input); !errors.Is(err, ErrInvalidPromotion) {
			t.Fatalf("input accepted: %#v", input)
		}
	}
	if _, err := service.List(context.Background(), AdminListInput{Status: PromotionStatusNone}); err != nil {
		t.Fatalf("filtre sans promotion refusé: %v", err)
	}
}
