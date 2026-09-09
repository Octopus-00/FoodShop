package schedule

import (
	"context"
	"errors"
	"testing"
	"time"
)

type storeDouble struct {
	days []Day
}

func (store *storeDouble) Get(context.Context) (Schedule, error) { return Schedule{}, nil }
func (store *storeDouble) Replace(_ context.Context, _ time.Time, days []Day) (Schedule, error) {
	store.days = days
	return Schedule{Days: days}, nil
}

func TestServiceValidatesAndCanonicalizesWholeWeek(t *testing.T) {
	valid := emptyWeek()
	valid[0].Ranges = []Range{{Start: "18:30", End: "24:00"}, {Start: "00:00", End: "11:30"}, {Start: "12:30", End: "16:00"}}
	tests := []struct {
		name   string
		change func(*[]Day)
	}{
		{"missing day", func(days *[]Day) { *days = (*days)[:6] }},
		{"duplicate day", func(days *[]Day) { (*days)[6].DayOfWeek = 1 }},
		{"day zero", func(days *[]Day) { (*days)[0].DayOfWeek = 0 }},
		{"day eight", func(days *[]Day) { (*days)[0].DayOfWeek = 8 }},
		{"empty start", func(days *[]Day) { (*days)[0].Ranges = []Range{{Start: "", End: "10:00"}} }},
		{"start midnight", func(days *[]Day) { (*days)[0].Ranges = []Range{{Start: "24:00", End: "24:00"}} }},
		{"seconds", func(days *[]Day) { (*days)[0].Ranges = []Range{{Start: "08:00:00", End: "10:00"}} }},
		{"equal", func(days *[]Day) { (*days)[0].Ranges = []Range{{Start: "10:00", End: "10:00"}} }},
		{"cross midnight", func(days *[]Day) { (*days)[0].Ranges = []Range{{Start: "18:00", End: "02:00"}} }},
		{"overlap", func(days *[]Day) {
			(*days)[0].Ranges = []Range{{Start: "12:00", End: "15:00"}, {Start: "14:00", End: "18:00"}}
		}},
		{"adjacent", func(days *[]Day) {
			(*days)[0].Ranges = []Range{{Start: "12:00", End: "15:00"}, {Start: "15:00", End: "18:00"}}
		}},
		{"duplicate", func(days *[]Day) {
			(*days)[0].Ranges = []Range{{Start: "12:00", End: "15:00"}, {Start: "12:00", End: "15:00"}}
		}},
	}
	service := NewService(&storeDouble{})
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			days := emptyWeek()
			test.change(&days)
			if _, err := service.Update(context.Background(), UpdateInput{ExpectedVersion: time.Now(), Days: days}); !errors.Is(err, ErrInvalidSchedule) {
				t.Fatalf("erreur=%v", err)
			}
		})
	}
	store := &storeDouble{}
	service = NewService(store)
	if _, err := service.Update(context.Background(), UpdateInput{ExpectedVersion: time.Now(), Days: valid}); err != nil {
		t.Fatal(err)
	}
	if got := store.days[0].Ranges; len(got) != 3 || got[0].Start != "00:00" || got[2].End != "24:00" {
		t.Fatalf("ordre ou minuit perdu: %#v", got)
	}
	if _, err := service.Update(context.Background(), UpdateInput{Days: emptyWeek()}); !errors.Is(err, ErrInvalidSchedule) {
		t.Fatal("version absente acceptée")
	}
}

func emptyWeek() []Day {
	days := make([]Day, 7)
	for index := range days {
		days[index] = Day{DayOfWeek: int16(index + 1), Ranges: []Range{}}
	}
	return days
}
