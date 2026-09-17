package promotions

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/products"
)

type promotionRepositoryDouble struct {
	getPromotion Promotion
	getErr       error
	upsertResult Promotion
	upsertErr    error
	deleteErr    error
	getCalls     int
	upsertCalls  int
	deleteCalls  int
	ctx          context.Context
	input        UpsertInput
}

func (r *promotionRepositoryDouble) GetByProductID(ctx context.Context, productID int64) (Promotion, error) {
	r.ctx, r.getCalls = ctx, r.getCalls+1
	return r.getPromotion, r.getErr
}

func (r *promotionRepositoryDouble) Upsert(ctx context.Context, productID int64, price int32, minimumQuantity *int32, startsAt, endsAt *time.Time, active bool) (Promotion, error) {
	r.ctx, r.upsertCalls = ctx, r.upsertCalls+1
	r.input = UpsertInput{ProductID: productID, PromotionalPriceCents: price, MinimumQuantity: minimumQuantity, StartsAt: startsAt, EndsAt: endsAt, Active: active}
	return r.upsertResult, r.upsertErr
}

func (r *promotionRepositoryDouble) DeleteByProductID(ctx context.Context, productID int64) error {
	r.ctx, r.deleteCalls = ctx, r.deleteCalls+1
	r.input.ProductID = productID
	return r.deleteErr
}

type productReaderDouble struct {
	product products.AdminProduct
	err     error
	calls   int
	ctx     context.Context
	id      int64
}

func (r *productReaderDouble) GetByID(ctx context.Context, id int64) (products.AdminProduct, error) {
	r.ctx, r.id, r.calls = ctx, id, r.calls+1
	return r.product, r.err
}

var _ PromotionRepository = (*Repository)(nil)
var _ ProductReader = (*products.Repository)(nil)

func fixedService(repo PromotionRepository, reader ProductReader, instant time.Time, calls *int) *Service {
	return newServiceWithClock(repo, reader, func() time.Time {
		*calls++
		return instant
	})
}

func product(id int64, price int32, active bool) products.AdminProduct {
	return products.AdminProduct{Product: products.Product{ID: id, PriceCents: price, Active: active}}
}

func TestIsEffectiveBoundaries(t *testing.T) {
	now := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Nanosecond), now.Add(time.Nanosecond)
	for _, tc := range []struct {
		name          string
		productActive bool
		promotion     Promotion
		want          bool
	}{
		{"no_dates", true, Promotion{Active: true}, true},
		{"promotion_inactive", true, Promotion{Active: false}, false},
		{"product_inactive", false, Promotion{Active: true}, false},
		{"before_start", true, Promotion{Active: true, StartsAt: &future}, false},
		{"at_start", true, Promotion{Active: true, StartsAt: &now}, true},
		{"after_start", true, Promotion{Active: true, StartsAt: &past}, true},
		{"before_end", true, Promotion{Active: true, EndsAt: &future}, true},
		{"at_end", true, Promotion{Active: true, EndsAt: &now}, false},
		{"after_end", true, Promotion{Active: true, EndsAt: &past}, false},
		{"inside_both", true, Promotion{Active: true, StartsAt: &past, EndsAt: &future}, true},
		{"outside_both", true, Promotion{Active: true, StartsAt: &past, EndsAt: &now}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isEffective(tc.productActive, tc.promotion, now); got != tc.want {
				t.Fatalf("isEffective = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGetByProductID(t *testing.T) {
	now := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name          string
		productActive bool
		promotion     Promotion
		want          bool
	}{
		{"active", true, Promotion{ProductID: 42, Active: true}, true},
		{"product_inactive", false, Promotion{ProductID: 42, Active: true}, false},
		{"promotion_inactive", true, Promotion{ProductID: 42, Active: false}, false},
		{"future", true, Promotion{ProductID: 42, Active: true, StartsAt: timePointer(now.Add(time.Hour))}, false},
		{"expired", true, Promotion{ProductID: 42, Active: true, EndsAt: &now}, false},
		{"start_boundary", true, Promotion{ProductID: 42, Active: true, StartsAt: &now}, true},
		{"end_boundary", true, Promotion{ProductID: 42, Active: true, EndsAt: &now}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &promotionRepositoryDouble{getPromotion: tc.promotion}
			reader := &productReaderDouble{product: product(42, 1000, tc.productActive)}
			ctx := context.WithValue(context.Background(), struct{}{}, tc.name)
			clockCalls := 0
			got, err := fixedService(repo, reader, now, &clockCalls).GetByProductID(ctx, 42)
			if err != nil || got.Promotion != tc.promotion || got.Effective != tc.want {
				t.Fatalf("GetByProductID incorrect: state=%+v err=%v", got, err)
			}
			if clockCalls != 1 || reader.calls != 1 || repo.getCalls != 1 || reader.ctx != ctx || repo.ctx != ctx {
				t.Fatal("horloge, appels ou contexte incorrects")
			}
		})
	}
}

func TestGetByProductIDErrors(t *testing.T) {
	private := errors.New("PRIVATE_GET_DETAIL")
	for _, tc := range []struct {
		name       string
		productErr error
		getErr     error
		want       error
		getCalls   int
	}{
		{"product_absent", products.ErrProductNotFound, nil, ErrProductNotFound, 0},
		{"promotion_absent", nil, ErrPromotionNotFound, ErrPromotionNotFound, 1},
		{"product_technical", private, nil, private, 0},
		{"promotion_technical", nil, private, private, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &promotionRepositoryDouble{getErr: tc.getErr}
			reader := &productReaderDouble{product: product(42, 1000, true), err: tc.productErr}
			clockCalls := 0
			got, err := fixedService(repo, reader, time.Now(), &clockCalls).GetByProductID(context.Background(), 42)
			if got != (PromotionState{}) || !errors.Is(err, tc.want) || repo.getCalls != tc.getCalls || clockCalls != 0 {
				t.Fatalf("mapping Get incorrect: state=%+v err=%v", got, err)
			}
			if tc.want == private && strings.Contains(err.Error(), "PRIVATE_GET_DETAIL") {
				t.Fatal("détail technique exposé")
			}
		})
	}
}

func TestInvalidProductIDStopsDependencies(t *testing.T) {
	repo, reader := &promotionRepositoryDouble{}, &productReaderDouble{}
	clockCalls := 0
	service := fixedService(repo, reader, time.Now(), &clockCalls)
	if _, err := service.GetByProductID(context.Background(), 0); !errors.Is(err, ErrInvalidPromotion) {
		t.Fatal("Get doit refuser l'id")
	}
	if err := service.DeleteByProductID(context.Background(), -1); !errors.Is(err, ErrInvalidPromotion) {
		t.Fatal("Delete doit refuser l'id")
	}
	if repo.getCalls != 0 || repo.deleteCalls != 0 || reader.calls != 0 || clockCalls != 0 {
		t.Fatal("une dépendance a été appelée pour un id invalide")
	}
}

func TestUpsertIntrinsicValidation(t *testing.T) {
	now := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	before := now.Add(-time.Hour)
	for _, input := range []UpsertInput{
		{ProductID: 42, PromotionalPriceCents: 0},
		{ProductID: 42, PromotionalPriceCents: -1},
		{ProductID: 42, PromotionalPriceCents: 800, MinimumQuantity: int32Pointer(0)},
		{ProductID: 42, PromotionalPriceCents: 800, MinimumQuantity: int32Pointer(-1)},
		{ProductID: 42, PromotionalPriceCents: 800, StartsAt: &now, EndsAt: &now},
		{ProductID: 42, PromotionalPriceCents: 800, StartsAt: &now, EndsAt: &before},
	} {
		repo, reader := &promotionRepositoryDouble{}, &productReaderDouble{}
		clockCalls := 0
		if _, err := fixedService(repo, reader, now, &clockCalls).Upsert(context.Background(), input); !errors.Is(err, ErrInvalidPromotion) {
			t.Fatalf("validation attendue pour %+v, err=%v", input, err)
		}
		if repo.upsertCalls != 0 || reader.calls != 0 || clockCalls != 0 {
			t.Fatal("dépendance appelée avant validation intrinsèque")
		}
	}
}

func int32Pointer(value int32) *int32 { return &value }

func TestUpsertAcceptsValidDateForms(t *testing.T) {
	now := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	for _, tc := range []struct {
		name  string
		start *time.Time
		end   *time.Time
	}{
		{"no_dates", nil, nil},
		{"start_only", &now, nil},
		{"end_only", nil, &later},
		{"ordered", &now, &later},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &promotionRepositoryDouble{upsertResult: Promotion{ProductID: 42, PromotionalPriceCents: 800, StartsAt: tc.start, EndsAt: tc.end, Active: true}}
			reader := &productReaderDouble{product: product(42, 1000, true)}
			clockCalls := 0
			state, err := fixedService(repo, reader, now, &clockCalls).Upsert(context.Background(), UpsertInput{ProductID: 42, PromotionalPriceCents: 800, StartsAt: tc.start, EndsAt: tc.end, Active: true})
			if err != nil || repo.upsertCalls != 1 || clockCalls != 1 || !state.Effective {
				t.Fatalf("dates valides refusées: state=%+v err=%v", state, err)
			}
		})
	}
}

func TestUpsertPriceRules(t *testing.T) {
	now := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		price       int32
		wantErr     error
		upsertCalls int
		clockCalls  int
	}{
		{799, nil, 1, 1}, {999, nil, 1, 1}, {1000, ErrPromotionPriceConflict, 0, 0}, {1100, ErrPromotionPriceConflict, 0, 0},
	} {
		repo := &promotionRepositoryDouble{upsertResult: Promotion{ProductID: 42, PromotionalPriceCents: tc.price, Active: true}}
		reader := &productReaderDouble{product: product(42, 1000, true)}
		clockCalls := 0
		state, err := fixedService(repo, reader, now, &clockCalls).Upsert(context.Background(), UpsertInput{ProductID: 42, PromotionalPriceCents: tc.price, Active: true})
		if !errors.Is(err, tc.wantErr) || repo.upsertCalls != tc.upsertCalls || reader.calls != 1 || clockCalls != tc.clockCalls {
			t.Fatalf("prix %d: state=%+v err=%v calls=%d", tc.price, state, err, repo.upsertCalls)
		}
		if err == nil && !state.Effective {
			t.Fatalf("prix %d devrait être effectif", tc.price)
		}
	}
}

func TestUpsertInactiveStatesAndContext(t *testing.T) {
	for _, tc := range []struct {
		name, reason  string
		productActive bool
		promoActive   bool
	}{
		{"product_inactive", "product", false, true},
		{"promotion_inactive", "promotion", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &promotionRepositoryDouble{upsertResult: Promotion{ProductID: 42, PromotionalPriceCents: 800, Active: tc.promoActive}}
			reader := &productReaderDouble{product: product(42, 1000, tc.productActive)}
			ctx := context.WithValue(context.Background(), struct{}{}, tc.reason)
			clockCalls := 0
			state, err := fixedService(repo, reader, time.Now(), &clockCalls).Upsert(ctx, UpsertInput{ProductID: 42, PromotionalPriceCents: 800, Active: tc.promoActive})
			if err != nil || state.Effective || repo.upsertCalls != 1 || reader.ctx != ctx || repo.ctx != ctx || clockCalls != 1 {
				t.Fatalf("état inactif incorrect: state=%+v err=%v", state, err)
			}
		})
	}
}

func TestUpsertErrors(t *testing.T) {
	private := errors.New("PRIVATE_UPSERT_DETAIL")
	for _, tc := range []struct {
		name       string
		productErr error
		upsertErr  error
		want       error
		calls      int
	}{
		{"product_absent", products.ErrProductNotFound, nil, ErrProductNotFound, 0},
		{"product_technical", private, nil, private, 0},
		{"race_price_conflict", nil, ErrPromotionPriceConflict, ErrPromotionPriceConflict, 1},
		{"repository_product_absent", nil, ErrProductNotFound, ErrProductNotFound, 1},
		{"repository_technical", nil, private, private, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &promotionRepositoryDouble{upsertErr: tc.upsertErr}
			reader := &productReaderDouble{product: product(42, 1000, true), err: tc.productErr}
			clockCalls := 0
			state, err := fixedService(repo, reader, time.Now(), &clockCalls).Upsert(context.Background(), UpsertInput{ProductID: 42, PromotionalPriceCents: 800, Active: true})
			if state != (PromotionState{}) || !errors.Is(err, tc.want) || repo.upsertCalls != tc.calls || clockCalls != 0 {
				t.Fatalf("mapping Upsert incorrect: state=%+v err=%v", state, err)
			}
			if tc.want == private && strings.Contains(err.Error(), "PRIVATE_UPSERT_DETAIL") {
				t.Fatal("détail technique exposé")
			}
		})
	}
}

func TestDeleteByProductID(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "delete")
	repo, reader := &promotionRepositoryDouble{}, &productReaderDouble{}
	service := NewService(repo, reader)
	if err := service.DeleteByProductID(ctx, 42); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteByProductID(ctx, 42); err != nil {
		t.Fatal("la seconde suppression doit réussir")
	}
	if repo.deleteCalls != 2 || repo.ctx != ctx || repo.input.ProductID != 42 || reader.calls != 0 {
		t.Fatal("délégation Delete incorrecte")
	}
}

func TestDeleteByProductIDErrors(t *testing.T) {
	private := errors.New("PRIVATE_DELETE_DETAIL")
	for _, tc := range []struct {
		cause error
		want  error
	}{
		{ErrProductNotFound, ErrProductNotFound},
		{private, private},
	} {
		repo := &promotionRepositoryDouble{deleteErr: tc.cause}
		if err := NewService(repo, &productReaderDouble{}).DeleteByProductID(context.Background(), 42); !errors.Is(err, tc.want) {
			t.Fatalf("erreur Delete perdue: %v", err)
		} else if tc.want == private && strings.Contains(err.Error(), "PRIVATE_DELETE_DETAIL") {
			t.Fatal("détail technique exposé")
		}
	}
}

func timePointer(value time.Time) *time.Time { return &value }
