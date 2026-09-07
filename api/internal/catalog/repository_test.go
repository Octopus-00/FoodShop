package catalog

import (
	"errors"
	"math"
	"testing"
)

func TestEscapeLikePattern(t *testing.T) {
	tests := map[string]string{
		"plain": `plain`,
		`a%b`:   `a\%b`,
		`a_b`:   `a\_b`,
		`a\b`:   `a\\b`,
		`%_\`:   `\%\_\\`,
	}
	for input, want := range tests {
		if got := escapeLikePattern(input); got != want {
			t.Fatalf("escapeLikePattern(%q)=%q, want %q", input, got, want)
		}
	}
}

func TestProductOffset(t *testing.T) {
	tests := []struct {
		page, limit int
		want        int64
		invalid     bool
	}{
		{1, 40, 0, false},
		{2, 40, 40, false},
		{10, 100, 900, false},
		{0, 40, 0, true},
		{1, 0, 0, true},
		{1, 101, 0, true},
	}
	if int(^uint(0)>>1) == math.MaxInt64 {
		tests = append(tests, struct {
			page, limit int
			want        int64
			invalid     bool
		}{math.MaxInt, 100, 0, true})
	}
	for _, test := range tests {
		got, err := productOffset(test.page, test.limit)
		if test.invalid {
			if !errors.Is(err, ErrInvalidProductFilter) {
				t.Fatalf("productOffset(%d,%d) error=%v", test.page, test.limit, err)
			}
			continue
		}
		if err != nil || got != test.want {
			t.Fatalf("productOffset(%d,%d)=(%d,%v), want %d", test.page, test.limit, got, err, test.want)
		}
	}
}
