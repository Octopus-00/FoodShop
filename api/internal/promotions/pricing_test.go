package promotions

import (
	"testing"
	"time"
)

func TestEffectivePriceStates(t *testing.T) {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name          string
		normal        int32
		productActive bool
		promotion     *Promotion
		want          EffectivePriceResult
	}{
		{"no_promotion", 1000, true, nil, EffectivePriceResult{PriceCents: 1000}},
		{"valid", 1000, true, promotionForPrice(800, true, nil, nil), EffectivePriceResult{PriceCents: 800, PromotionApplied: true}},
		{"valid_edge", 1000, true, promotionForPrice(999, true, nil, nil), EffectivePriceResult{PriceCents: 999, PromotionApplied: true}},
		{"product_inactive", 1000, false, promotionForPrice(800, true, nil, nil), EffectivePriceResult{PriceCents: 1000}},
		{"promotion_inactive", 1000, true, promotionForPrice(800, false, nil, nil), EffectivePriceResult{PriceCents: 1000}},
		{"promotion_zero", 1000, true, promotionForPrice(0, true, nil, nil), EffectivePriceResult{PriceCents: 1000}},
		{"promotion_negative", 1000, true, promotionForPrice(-1, true, nil, nil), EffectivePriceResult{PriceCents: 1000}},
		{"promotion_equal", 1000, true, promotionForPrice(1000, true, nil, nil), EffectivePriceResult{PriceCents: 1000}},
		{"promotion_above", 1000, true, promotionForPrice(1100, true, nil, nil), EffectivePriceResult{PriceCents: 1000}},
		{"normal_zero", 0, true, promotionForPrice(1, true, nil, nil), EffectivePriceResult{PriceCents: 0}},
		{"normal_negative", -1, true, promotionForPrice(1, true, nil, nil), EffectivePriceResult{PriceCents: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EffectivePrice(tc.normal, tc.productActive, tc.promotion, now); got != tc.want {
				t.Fatalf("EffectivePrice=%+v, want=%+v", got, tc.want)
			}
		})
	}
}

func TestEffectivePriceTimeBoundaries(t *testing.T) {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	start, end := now, now.Add(time.Hour)
	for _, tc := range []struct {
		name     string
		startsAt *time.Time
		endsAt   *time.Time
		instant  time.Time
		applied  bool
	}{
		{"no_dates", nil, nil, now, true},
		{"start_before", &start, nil, start.Add(-time.Nanosecond), false},
		{"start_at", &start, nil, start, true},
		{"start_after", &start, nil, start.Add(time.Nanosecond), true},
		{"end_before", nil, &end, end.Add(-time.Nanosecond), true},
		{"end_at", nil, &end, end, false},
		{"end_after", nil, &end, end.Add(time.Nanosecond), false},
		{"both_before", &start, &end, start.Add(-time.Nanosecond), false},
		{"both_inside", &start, &end, start.Add(time.Nanosecond), true},
		{"both_after", &start, &end, end, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			promotion := promotionForPrice(800, true, tc.startsAt, tc.endsAt)
			got := EffectivePrice(1000, true, promotion, tc.instant)
			if got.PromotionApplied != tc.applied || got.PriceCents != map[bool]int32{true: 800, false: 1000}[tc.applied] {
				t.Fatalf("borne temporelle incorrecte: %+v", got)
			}
		})
	}
}

func TestEffectivePriceRejectsInvalidDateRanges(t *testing.T) {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	after := now.Add(time.Hour)
	for _, tc := range []struct {
		name     string
		startsAt *time.Time
		endsAt   *time.Time
	}{
		{"equal", &now, &now},
		{"inverted", &after, &now},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EffectivePrice(1000, true, promotionForPrice(800, true, tc.startsAt, tc.endsAt), now); got != (EffectivePriceResult{PriceCents: 1000}) {
				t.Fatalf("plage invalide appliquée: %+v", got)
			}
		})
	}
}

func TestEffectivePriceComparesInstantsAcrossTimezones(t *testing.T) {
	startUTC := time.Date(2026, 9, 6, 10, 0, 0, 0, time.UTC)
	endUTC := startUTC.Add(time.Hour)
	promotion := promotionForPrice(800, true, &startUTC, &endUTC)
	instantUTC := startUTC.Add(30 * time.Minute)
	instantZurich := instantUTC.In(time.FixedZone("Europe/Zurich", 2*60*60))
	if utc, zurich := EffectivePrice(1000, true, promotion, instantUTC), EffectivePrice(1000, true, promotion, instantZurich); utc != zurich || !utc.PromotionApplied {
		t.Fatalf("même instant traité différemment: UTC=%+v Zurich=%+v", utc, zurich)
	}
}

func TestEffectivePriceWithoutQuantityDoesNotApplyThresholdPromotion(t *testing.T) {
	minimumQuantity := int32(3)
	promotion := promotionForPrice(800, true, nil, nil)
	promotion.MinimumQuantity = &minimumQuantity

	if got := EffectivePrice(1000, true, promotion, time.Now()); got != (EffectivePriceResult{PriceCents: 1000}) {
		t.Fatalf("threshold applied without quantity: %+v", got)
	}
}

func TestEffectivePriceForQuantityAppliesInclusiveThresholdToTheWholeQuantity(t *testing.T) {
	minimumQuantity := int32(3)
	promotion := promotionForPrice(800, true, nil, nil)
	promotion.MinimumQuantity = &minimumQuantity
	for _, test := range []struct {
		quantity thresholdQuantity
		want     EffectivePriceResult
	}{{1, EffectivePriceResult{PriceCents: 1000}}, {2, EffectivePriceResult{PriceCents: 1000}},
		{3, EffectivePriceResult{PriceCents: 800, PromotionApplied: true}}, {4, EffectivePriceResult{PriceCents: 800, PromotionApplied: true}}} {
		if got := EffectivePriceForQuantity(1000, true, promotion, test.quantity, time.Now()); got != test.want {
			t.Errorf("quantity=%d result=%+v want=%+v", test.quantity, got, test.want)
		}
	}
}

func TestEffectivePriceForQuantityKeepsStandardPromotionBehavior(t *testing.T) {
	promotion := promotionForPrice(800, true, nil, nil)
	if got := EffectivePriceForQuantity(1000, true, promotion, thresholdQuantity(1), time.Now()); got != (EffectivePriceResult{PriceCents: 800, PromotionApplied: true}) {
		t.Fatalf("standard promotion changed: %+v", got)
	}
}

func TestEffectivePriceForQuantityHandlesMinimumOneAndInvalidQuantityDefensively(t *testing.T) {
	minimum := int32(1)
	promotion := promotionForPrice(800, true, nil, nil)
	promotion.MinimumQuantity = &minimum
	if got := EffectivePriceForQuantity(1000, true, promotion, thresholdQuantity(1), time.Now()); !got.PromotionApplied {
		t.Fatalf("minimum one not applied: %+v", got)
	}
	if got := EffectivePriceForQuantity(1000, true, promotion, thresholdQuantity(0), time.Now()); got.PromotionApplied {
		t.Fatalf("invalid quantity applied threshold: %+v", got)
	}
}

type thresholdQuantity int32

func (quantity thresholdQuantity) MeetsMinimumCount(minimum int32) bool {
	return int32(quantity) >= minimum
}

func promotionForPrice(price int32, active bool, startsAt, endsAt *time.Time) *Promotion {
	return &Promotion{PromotionalPriceCents: price, StartsAt: startsAt, EndsAt: endsAt, Active: active}
}
