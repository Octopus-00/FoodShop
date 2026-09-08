package users_test

import (
	"errors"
	"strings"
	"testing"

	"foodshop/api/internal/users"
)

func TestCanonicalizeEmail(t *testing.T) {
	for _, test := range []struct {
		name, input, expected string
	}{
		{"lowercase", "user@example.com", "user@example.com"},
		{"uppercase", "USER@EXAMPLE.COM", "user@example.com"},
		{"mixed", "User.Name@Example.COM", "user.name@example.com"},
		{"length_boundary", strings.Repeat("a", 243) + "@example.com", strings.Repeat("a", 243) + "@example.com"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := users.CanonicalizeEmail(test.input)
			if err != nil || got != test.expected {
				t.Fatalf("canonical email mismatch: %q, %v", got, err)
			}
		})
	}
}

func TestCanonicalizeEmailRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{
		" user@example.com", "user@example.com ", " user@example.com ",
		"", "invalid", "User <user@example.com>",
		strings.Repeat("a", 244) + "@example.com",
	} {
		if got, err := users.CanonicalizeEmail(input); got != "" || !errors.Is(err, users.ErrInvalidEmail) {
			t.Fatalf("invalid email accepted: %q", input)
		}
	}
}
