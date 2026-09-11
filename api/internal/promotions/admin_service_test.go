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
}

func (s *adminRepoStub) ListAdmin(context.Context, AdminListInput) (AdminListResult, error) {
	return s.list, s.err
}
func (s *adminRepoStub) CreateAdmin(context.Context, AdminCreateInput) (Promotion, error) {
	return s.promotion, s.err
}
func (s *adminRepoStub) UpdateAdmin(context.Context, int64, AdminUpdateInput) (Promotion, error) {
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
