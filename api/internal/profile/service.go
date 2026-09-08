package profile

import (
	"context"
	"errors"
	"fmt"
)

var ErrForbidden = errors.New("profile forbidden")

// Reader exprime la seule lecture persistante nécessaire au Service.
type Reader interface {
	FindByUserID(context.Context, int64) (Profile, error)
}

type Service struct{ reader Reader }

func NewService(reader Reader) *Service { return &Service{reader: reader} }

// Get refuse tout profil autre que USER + INDIVIDUAL avant d'interroger la base.
// L'identifiant vient de la session et jamais d'un paramètre fourni par le client.
func (s *Service) Get(ctx context.Context, identity Identity) (Profile, error) {
	if identity.UserID <= 0 || identity.Role != "USER" || identity.CustomerType != "INDIVIDUAL" {
		return Profile{}, ErrForbidden
	}
	result, err := s.reader.FindByUserID(ctx, identity.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Profile{}, ErrNotFound
		}
		return Profile{}, fmt.Errorf("profile service: get failed: %w", err)
	}
	return result, nil
}
