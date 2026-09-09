package deliverydays

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type storeDouble struct {
	days  []Day
	calls int
}

func (store *storeDouble) Get(context.Context) (Configuration, error) { return Configuration{}, nil }
func (store *storeDouble) Replace(_ context.Context, _ time.Time, days []Day) (Configuration, error) {
	store.calls++
	store.days = days
	return Configuration{Days: days}, nil
}

func TestServiceValidatesAndCanonicalizesCompleteWeek(t *testing.T) {
	tests := []struct {
		name   string
		change func(*[]Day)
	}{
		{"missing", func(days *[]Day) { *days = (*days)[:6] }},
		{"duplicate", func(days *[]Day) { (*days)[6].DayOfWeek = 1 }},
		{"zero", func(days *[]Day) { (*days)[0].DayOfWeek = 0 }},
		{"eight", func(days *[]Day) { (*days)[0].DayOfWeek = 8 }},
		{"none active", func(days *[]Day) {
			for index := range *days {
				(*days)[index].Active = false
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &storeDouble{}
			days := historicalDays()
			test.change(&days)
			_, err := NewService(store).Update(context.Background(), UpdateInput{ExpectedVersion: time.Now(), Days: days})
			if !errors.Is(err, ErrInvalidDeliveryDays) || store.calls != 0 {
				t.Fatalf("err=%v calls=%d", err, store.calls)
			}
		})
	}
}

func TestServiceAcceptsOneOrSevenActiveDaysAndSorts(t *testing.T) {
	for _, active := range []int{1, 7} {
		store := &storeDouble{}
		days := make([]Day, 7)
		for index := range days {
			days[index] = Day{DayOfWeek: int16(7 - index), Active: index < active}
		}
		_, err := NewService(store).Update(context.Background(), UpdateInput{ExpectedVersion: time.Now(), Days: days})
		if err != nil || len(store.days) != 7 {
			t.Fatalf("active=%d err=%v", active, err)
		}
		for index, day := range store.days {
			if day.DayOfWeek != int16(index+1) {
				t.Fatalf("ordre=%v", store.days)
			}
		}
	}
	store := &storeDouble{}
	_, err := NewService(store).Update(context.Background(), UpdateInput{Days: historicalDays()})
	if !errors.Is(err, ErrInvalidDeliveryDays) || !reflect.DeepEqual(store.days, []Day(nil)) {
		t.Fatalf("version absente err=%v", err)
	}
}

func historicalDays() []Day {
	days := make([]Day, 7)
	for index := range days {
		days[index] = Day{DayOfWeek: int16(index + 1), Active: index == 1 || index == 3}
	}
	return days
}
