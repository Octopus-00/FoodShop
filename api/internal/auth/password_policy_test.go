package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePasswordPolicy(t *testing.T) {
	invalidUTF8 := string([]byte{0xff, 'a', 'b', 'c', 'd', 'e', 'f', 'g'})
	for _, test := range []struct {
		name     string
		password string
		valid    bool
	}{
		{"seven_ascii", "1234567", false},
		{"eight_ascii", "12345678", true},
		{"seven_unicode", strings.Repeat("é", 7), false},
		{"eight_unicode", strings.Repeat("é", 8), true},
		{"exactly_1024_bytes", strings.Repeat("a", 1024), true},
		{"over_1024_bytes", strings.Repeat("a", 1025), false},
		{"invalid_utf8", invalidUTF8, false},
		{"spaces_preserved", "  pass  ", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := ValidatePassword(test.password)
			if test.valid && err != nil {
				t.Fatal("valid password rejected")
			}
			if !test.valid && !errors.Is(err, ErrInvalidPassword) {
				t.Fatal("invalid password accepted")
			}
		})
	}
}
