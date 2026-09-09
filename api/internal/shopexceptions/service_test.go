package shopexceptions

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type storeDouble struct {
	date     time.Time
	reason   *string
	ranges   []Range
	id       int64
	expected time.Time
}

func (store *storeDouble) List(context.Context) ([]Exception, error) { return []Exception{}, nil }
func (store *storeDouble) Create(_ context.Context, date time.Time, reason *string, ranges []Range) (Exception, error) {
	store.date, store.reason, store.ranges = date, reason, ranges
	return Exception{Ranges: ranges}, nil
}
func (store *storeDouble) Update(_ context.Context, id int64, date time.Time, reason *string, ranges []Range, expected time.Time) (Exception, error) {
	store.id, store.date, store.reason, store.ranges, store.expected = id, date, reason, ranges, expected
	return Exception{Ranges: ranges}, nil
}
func (store *storeDouble) Delete(_ context.Context, id int64, expected time.Time) error {
	store.id, store.expected = id, expected
	return nil
}

func TestServiceNormalizesAndSorts(t *testing.T) {
	store := &storeDouble{}
	reason := "  Fête locale  "
	result, err := NewService(store).Create(context.Background(), CreateInput{ExceptionDate: "2026-12-24", Reason: &reason, Ranges: []Range{{Start: "18:30", End: "24:00"}, {Start: "08:00", End: "11:30"}}})
	if err != nil || *store.reason != "Fête locale" || result.Ranges[0].Start != "08:00" || result.Ranges[1].End != "24:00" {
		t.Fatalf("result=%#v reason=%v err=%v", result, store.reason, err)
	}
}

func TestServiceAcceptsClosedAndReasonBoundaries(t *testing.T) {
	service := NewService(&storeDouble{})
	valid := strings.Repeat("é", 500)
	if _, err := service.Create(context.Background(), CreateInput{ExceptionDate: "2028-02-29", Reason: &valid, Ranges: []Range{}}); err != nil {
		t.Fatal(err)
	}
	blank := " \t "
	store := &storeDouble{}
	if _, err := NewService(store).Create(context.Background(), CreateInput{ExceptionDate: "2026-01-01", Reason: &blank, Ranges: []Range{}}); err != nil || store.reason != nil {
		t.Fatalf("reason=%v err=%v", store.reason, err)
	}
}

func TestServiceRejectsInvalidInputs(t *testing.T) {
	seventeen := make([]Range, 17)
	for i := range seventeen {
		seventeen[i] = Range{Start: "08:00", End: "09:00"}
	}
	tooLong := strings.Repeat("é", 501)
	tests := []CreateInput{
		{ExceptionDate: "2026-2-01", Ranges: []Range{}},
		{ExceptionDate: "2026-02-30", Ranges: []Range{}},
		{ExceptionDate: " 2026-02-01", Ranges: []Range{}},
		{ExceptionDate: "2026-02-01", Reason: &tooLong, Ranges: []Range{}},
		{ExceptionDate: "2026-02-01", Ranges: []Range{{Start: "8:00", End: "09:00"}}},
		{ExceptionDate: "2026-02-01", Ranges: []Range{{Start: "24:00", End: "24:00"}}},
		{ExceptionDate: "2026-02-01", Ranges: []Range{{Start: "18:00", End: "02:00"}}},
		{ExceptionDate: "2026-02-01", Ranges: []Range{{Start: "10:00", End: "14:00"}, {Start: "14:00", End: "18:00"}}},
		{ExceptionDate: "2026-02-01", Ranges: []Range{{Start: "10:00", End: "14:00"}, {Start: "13:59", End: "18:00"}}},
		{ExceptionDate: "2026-02-01", Ranges: seventeen},
	}
	for index, input := range tests {
		if _, err := NewService(&storeDouble{}).Create(context.Background(), input); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("case=%d err=%v", index, err)
		}
	}
}

func TestServiceRejectsInvalidMutationIdentity(t *testing.T) {
	service := NewService(&storeDouble{})
	if _, err := service.Update(context.Background(), UpdateInput{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
	if err := service.Delete(context.Background(), DeleteInput{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}
