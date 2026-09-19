package orders

import (
	"errors"
	"testing"
	"time"
)

func TestAdminOrderDateBoundsCivilDaysInZurich(t *testing.T) {
	for _, test := range []struct {
		name, from, to, start, end string
		hours                      float64
	}{
		{"ordinary", "2026-09-19", "2026-09-19", "2026-09-18T22:00:00Z", "2026-09-19T22:00:00Z", 24},
		{"spring DST", "2026-03-29", "2026-03-29", "2026-03-28T23:00:00Z", "2026-03-29T22:00:00Z", 23},
		{"autumn DST", "2026-10-25", "2026-10-25", "2026-10-24T22:00:00Z", "2026-10-25T23:00:00Z", 25},
	} {
		t.Run(test.name, func(t *testing.T) {
			start, end, err := adminOrderDateBounds(test.from, test.to)
			if err != nil || start == nil || end == nil || start.UTC().Format(time.RFC3339) != test.start ||
				end.UTC().Format(time.RFC3339) != test.end || end.Sub(*start).Hours() != test.hours {
				t.Fatalf("start=%v end=%v err=%v", start, end, err)
			}
		})
	}
	start, end, err := adminOrderDateBounds("2026-09-19", "")
	if err != nil || start == nil || end != nil {
		t.Fatalf("from-only: %v %v %v", start, end, err)
	}
	start, end, err = adminOrderDateBounds("", "2026-09-19")
	if err != nil || start != nil || end == nil {
		t.Fatalf("to-only: %v %v %v", start, end, err)
	}
	start, end, err = adminOrderDateBounds("", "")
	if err != nil || start != nil || end != nil {
		t.Fatalf("unbounded: %v %v %v", start, end, err)
	}
}

func TestAdminOrderDateBoundsRejectsInvalidDates(t *testing.T) {
	for _, value := range []string{"2026-02-30", "2026-02-29", "2026-13-01", "2026-00-10", "0000-01-01", "2026-9-19", "19.09.2026",
		"2026/09/19", "2026-09-19T12:00:00Z", " 2026-09-19 ", "2026-09-19' OR 1=1 --"} {
		if _, _, err := adminOrderDateBounds(value, ""); !errors.Is(err, ErrInvalidAdminOrderFilter) {
			t.Fatalf("from %q: %v", value, err)
		}
		if _, _, err := adminOrderDateBounds("", value); !errors.Is(err, ErrInvalidAdminOrderFilter) {
			t.Fatalf("to %q: %v", value, err)
		}
	}
	if _, _, err := adminOrderDateBounds("2026-09-20", "2026-09-19"); !errors.Is(err, ErrInvalidAdminOrderFilter) {
		t.Fatalf("reverse range: %v", err)
	}
}
