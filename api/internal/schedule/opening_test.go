package schedule

import (
	"errors"
	"testing"
	"time"
)

func TestIsOpenAtBusinessBoundaries(t *testing.T) {
	location := mustLocation(t, "Europe/Zurich")
	monday := []Range{{Start: "00:00:00", End: "11:30:00"}, {Start: "12:30", End: "16:00"}, {Start: "18:30:00", End: "24:00:00"}}
	for _, test := range []struct {
		clock string
		open  bool
	}{
		{"00:00:00", true}, {"11:29:59", true}, {"11:30:00", false},
		{"12:29:59", false}, {"12:30:00", true}, {"15:59:59", true},
		{"16:00:00", false}, {"18:29:59", false}, {"18:30:00", true}, {"23:59:59", true},
	} {
		t.Run(test.clock, func(t *testing.T) {
			instant, err := time.ParseInLocation("2006-01-02 15:04:05", "2026-09-07 "+test.clock, location)
			if err != nil {
				t.Fatal(err)
			}
			got, err := IsOpenAt(instant, "Europe/Zurich", monday)
			if err != nil || got != test.open {
				t.Fatalf("IsOpenAt=%v err=%v attendue=%v", got, err, test.open)
			}
		})
	}
	justBeforeEnd := time.Date(2026, 9, 7, 15, 59, 59, 999_999_000, location)
	open, err := IsOpenAt(justBeforeEnd, "Europe/Zurich", monday)
	if err != nil || !open {
		t.Fatalf("microseconde avant la fin ouverte=%v err=%v", open, err)
	}
	justBeforeMidnight := time.Date(2026, 9, 7, 23, 59, 59, 999_999_000, location)
	open, err = IsOpenAt(justBeforeMidnight, "Europe/Zurich", monday)
	if err != nil || !open {
		t.Fatalf("microseconde avant minuit ouverte=%v err=%v", open, err)
	}
}

func TestIsOpenAtSundaySaturdayAndClosedDay(t *testing.T) {
	location := mustLocation(t, "Europe/Zurich")
	tests := []struct {
		name   string
		clock  string
		ranges []Range
		open   bool
	}{
		{"sunday_before_end", "2026-09-06 14:59:59", []Range{{"00:00", "15:00"}, {"17:30", "24:00"}}, true},
		{"sunday_end", "2026-09-06 15:00:00", []Range{{"00:00", "15:00"}, {"17:30", "24:00"}}, false},
		{"sunday_gap", "2026-09-06 17:29:59", []Range{{"00:00", "15:00"}, {"17:30", "24:00"}}, false},
		{"sunday_second_start", "2026-09-06 17:30:00", []Range{{"00:00", "15:00"}, {"17:30", "24:00"}}, true},
		{"saturday_first_end", "2026-09-05 11:30:00", []Range{{"00:00", "11:30"}, {"12:30", "24:00"}}, false},
		{"saturday_second_start", "2026-09-05 12:30:00", []Range{{"00:00", "11:30"}, {"12:30", "24:00"}}, true},
		{"closed_day", "2026-09-08 12:00:00", nil, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			instant, err := time.ParseInLocation("2006-01-02 15:04:05", test.clock, location)
			if err != nil {
				t.Fatal(err)
			}
			got, err := IsOpenAt(instant, "Europe/Zurich", test.ranges)
			if err != nil || got != test.open {
				t.Fatalf("IsOpenAt=%v err=%v attendue=%v", got, err, test.open)
			}
		})
	}
}

func TestIsOpenAtUsesConfiguredTimezoneAcrossDST(t *testing.T) {
	ranges := []Range{{Start: "02:00", End: "03:00"}}
	for _, instant := range []time.Time{
		time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC),
		time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC),
	} {
		open, err := IsOpenAt(instant, "Europe/Zurich", ranges)
		if err != nil || !open {
			t.Fatalf("heure d'hiver ouverte=%v err=%v instant=%v", open, err, instant)
		}
	}
	open, err := IsOpenAt(time.Date(2026, 3, 29, 1, 30, 0, 0, time.UTC), "Europe/Zurich", ranges)
	if err != nil || open {
		t.Fatalf("heure d'été ouverte=%v err=%v", open, err)
	}
}

func TestIsOpenAtRejectsInvalidConfiguration(t *testing.T) {
	for _, test := range []struct {
		name     string
		timezone string
		ranges   []Range
	}{
		{"timezone", "Invalid/Timezone", nil},
		{"start", "Europe/Zurich", []Range{{"24:00", "24:00"}}},
		{"end", "Europe/Zurich", []Range{{"10:00", "25:00"}}},
		{"cross_midnight", "Europe/Zurich", []Range{{"18:00", "02:00"}}},
		{"precision", "Europe/Zurich", []Range{{"10:00:00.1234567", "11:00"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := IsOpenAt(time.Now(), test.timezone, test.ranges)
			if !errors.Is(err, ErrInvalidSchedule) {
				t.Fatalf("erreur=%v", err)
			}
		})
	}
}

func mustLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	location, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return location
}
