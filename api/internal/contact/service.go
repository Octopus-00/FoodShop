package contact

import (
	"context"
	"errors"

	"foodshop/api/internal/mailer"
)

var ErrDelivery = errors.New("contact delivery failed")

type Mailer interface {
	SendContactMessage(context.Context, mailer.ContactMail) error
}

type Service struct{ mailer Mailer }

func NewService(sender Mailer) *Service { return &Service{mailer: sender} }

// SendContactMessage adapts the validated Contact model to the transport model.
// It owns no SMTP policy and intentionally hides the underlying transport cause
// behind the stable domain error consumed by the HTTP handler.
func (s *Service) SendContactMessage(ctx context.Context, message Message) error {
	if s == nil || s.mailer == nil {
		return ErrDelivery
	}
	err := s.mailer.SendContactMessage(ctx, mailer.ContactMail{
		Company: message.Company, LastName: message.LastName, FirstName: message.FirstName,
		Address: message.Address, PostalLocality: message.PostalLocality, Phone: message.Phone,
		Email: message.Email, Message: message.Message,
	})
	if err != nil {
		return ErrDelivery
	}
	return nil
}
