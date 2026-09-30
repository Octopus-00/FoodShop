package contact

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func accepted(value bool) *bool { return &value }

func validInput() Input {
	return Input{Company: " Petracca SA ", LastName: " Dupont ", FirstName: " Jean ", Address: " Rue Exemple 1 ", PostalLocality: " 1800 Vevey ", Phone: " +41 21 000 00 00 ", Email: " Client@Example.com ", Message: "Bonjour,\nJe souhaiterais…", PrivacyAccepted: accepted(true), CaptchaID: "opaque", CaptchaAnswer: "2A7KQZ"}
}

func TestValidateAcceptsCompleteAndOptionalContactMessages(t *testing.T) {
	message, err := Validate(validInput())
	if err != nil {
		t.Fatal(err)
	}
	if message.Company != "Petracca SA" || message.LastName != "Dupont" || message.FirstName != "Jean" || message.Email != "Client@Example.com" || message.Message != "Bonjour,\nJe souhaiterais…" {
		t.Fatalf("unexpected normalization: %#v", message)
	}
	input := validInput()
	input.Company = "  "
	input.Phone = ""
	if message, err = Validate(input); err != nil || message.Company != "" || message.Phone != "" {
		t.Fatalf("optional values: %#v %v", message, err)
	}
}

func TestValidateRejectsInvalidFieldsAndPrivacy(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Input)
	}{
		{"company too long", func(i *Input) { i.Company = strings.Repeat("é", MaxCompanyCharacters+1) }},
		{"last name absent", func(i *Input) { i.LastName = "" }},
		{"last name blank", func(i *Input) { i.LastName = " \t" }},
		{"last name too long", func(i *Input) { i.LastName = strings.Repeat("é", MaxNameCharacters+1) }},
		{"first name absent", func(i *Input) { i.FirstName = "" }},
		{"first name blank", func(i *Input) { i.FirstName = " \n" }},
		{"first name too long", func(i *Input) { i.FirstName = strings.Repeat("a", MaxNameCharacters+1) }},
		{"address absent", func(i *Input) { i.Address = "" }},
		{"address blank", func(i *Input) { i.Address = "  " }},
		{"address too long", func(i *Input) { i.Address = strings.Repeat("a", MaxAddressCharacters+1) }},
		{"postal locality absent", func(i *Input) { i.PostalLocality = "" }},
		{"postal locality blank", func(i *Input) { i.PostalLocality = "  " }},
		{"postal locality too long", func(i *Input) { i.PostalLocality = strings.Repeat("a", MaxPostalLocalityCharacters+1) }},
		{"phone too long", func(i *Input) { i.Phone = strings.Repeat("1", MaxPhoneCharacters+1) }},
		{"email absent", func(i *Input) { i.Email = "" }},
		{"email invalid", func(i *Input) { i.Email = "invalid" }},
		{"email header injection", func(i *Input) { i.Email = "client@example.com\r\nBcc: attacker@example.com" }},
		{"email too long", func(i *Input) { i.Email = strings.Repeat("a", 245) + "@example.com" }},
		{"message absent", func(i *Input) { i.Message = "" }},
		{"message blank", func(i *Input) { i.Message = " \n\t" }},
		{"message too long", func(i *Input) { i.Message = strings.Repeat("界", MaxMessageCharacters+1) }},
		{"privacy absent", func(i *Input) { i.PrivacyAccepted = nil }},
		{"privacy false", func(i *Input) { i.PrivacyAccepted = accepted(false) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validInput()
			test.mutate(&input)
			if _, err := Validate(input); err == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
}

func TestValidateMessageUnicodeBoundaryAndPreservation(t *testing.T) {
	input := validInput()
	input.Message = "  " + strings.Repeat("é", MaxMessageCharacters-4) + "  "
	if utf8.RuneCountInString(input.Message) != MaxMessageCharacters {
		t.Fatal("bad fixture")
	}
	message, err := Validate(input)
	if err != nil || message.Message != input.Message {
		t.Fatalf("boundary rejected or transformed: %v", err)
	}
}
