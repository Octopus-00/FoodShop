package users

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

// ErrInvalidEmail représente une adresse qui ne respecte pas le contrat Users.
// L'erreur ne contient jamais la valeur reçue.
var ErrInvalidEmail = errors.New("invalid user email")

const maxEmailCharacters = 255

// CanonicalizeEmail applique une seule politique aux frontières Auth et Users.
// Les espaces périphériques sont refusés plutôt que supprimés. net/mail conserve
// la convention syntaxique historique ; strings.ToLower produit ensuite la
// représentation canonique sans introduire de normalisation Unicode ou IDNA.
func CanonicalizeEmail(value string) (string, error) {
	if value == "" || !utf8.ValidString(value) ||
		utf8.RuneCountInString(value) > maxEmailCharacters ||
		strings.TrimSpace(value) != value {
		return "", ErrInvalidEmail
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return "", ErrInvalidEmail
	}
	return strings.ToLower(value), nil
}
