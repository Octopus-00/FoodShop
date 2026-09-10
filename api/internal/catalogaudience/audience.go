// Package catalogaudience centralise le vocabulaire et la résolution serveur
// de l'audience Catalogue. Une requête Shop ne choisit jamais cette valeur.
package catalogaudience

import (
	"context"
	"errors"

	"foodshop/api/internal/sessions"
)

type Audience string

const (
	Individual Audience = "INDIVIDUAL"
	Company    Audience = "COMPANY"
)

var ErrInvalidIdentity = errors.New("invalid catalog audience identity")

// Resolve dérive l'audience de l'identité authentifiée. companyID sert
// uniquement à confirmer la forme du contexte Employee déjà autorisé en amont.
func Resolve(identity sessions.Identity, companyID *int64) (Audience, error) {
	switch {
	case identity.Role == "USER" && identity.CustomerType == "INDIVIDUAL" && companyID == nil:
		return Individual, nil
	case identity.Role == "USER" && identity.CustomerType == "COMPANY" && companyID == nil:
		return Company, nil
	case identity.Role == "EMPLOYEE" && identity.CustomerType == "INDIVIDUAL" && companyID != nil && *companyID > 0:
		return Company, nil
	default:
		return "", ErrInvalidIdentity
	}
}

// ForOrder dérive l'audience d'une Order déjà résolue par le serveur.
func ForOrder(companyID *int64) Audience {
	if companyID != nil {
		return Company
	}
	return Individual
}

func Valid(value Audience) bool { return value == Individual || value == Company }

type contextKey struct{}

func WithContext(ctx context.Context, audience Audience) context.Context {
	return context.WithValue(ctx, contextKey{}, audience)
}

func FromContext(ctx context.Context) (Audience, bool) {
	audience, ok := ctx.Value(contextKey{}).(Audience)
	return audience, ok && Valid(audience)
}
