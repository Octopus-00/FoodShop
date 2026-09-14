package passwordpolicy

import (
	"errors"
	"unicode/utf8"
)

const (
	MinimumRunes = 8
	MaximumBytes = 1024
)

var ErrInvalid = errors.New("auth: invalid password")

// Validate conserve le mot de passe octet pour octet et ne contrôle que les
// bornes officielles et la validité UTF-8.
func Validate(password string) error {
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < MinimumRunes || len(password) > MaximumBytes {
		return ErrInvalid
	}
	return nil
}
