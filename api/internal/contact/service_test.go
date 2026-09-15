package contact

import (
	"context"
	"errors"
	"strings"
	"testing"

	"foodshop/api/internal/mailer"
)

type mailerStub struct {
	message mailer.ContactMail
	err     error
}

func (m *mailerStub) SendContactMessage(_ context.Context, message mailer.ContactMail) error {
	m.message = message
	return m.err
}

func TestServiceTransportsContactMessage(t *testing.T) {
	stub := &mailerStub{}
	service := NewService(stub)
	want := Message{Company: "Entreprise", LastName: "Nom", FirstName: "Prénom", Address: "Adresse", PostalLocality: "NPA Localité", Phone: "+41", Email: "Case@Example.com", Message: "Unicode été"}
	if err := service.SendContactMessage(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	if stub.message.Company != want.Company || stub.message.Email != want.Email || stub.message.Message != want.Message {
		t.Fatalf("message not transported: %#v", stub.message)
	}
	stub.err = errors.New("smtp details")
	if err := service.SendContactMessage(context.Background(), want); !errors.Is(err, ErrDelivery) || strings.Contains(err.Error(), "smtp details") {
		t.Fatalf("delivery error leaked: %v", err)
	}
}
