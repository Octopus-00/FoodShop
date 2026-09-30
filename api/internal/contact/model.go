package contact

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

const (
	MaxCompanyCharacters        = 255
	MaxNameCharacters           = 100
	MaxAddressCharacters        = 255
	MaxPostalLocalityCharacters = 150
	MaxPhoneCharacters          = 50
	MaxEmailCharacters          = 254
	MaxMessageCharacters        = 2000
)

var ErrInvalidMessage = errors.New("invalid contact message")

type Input struct {
	Company         string `json:"company"`
	LastName        string `json:"last_name"`
	FirstName       string `json:"first_name"`
	Address         string `json:"address"`
	PostalLocality  string `json:"postal_locality"`
	Phone           string `json:"phone"`
	Email           string `json:"email"`
	Message         string `json:"message"`
	PrivacyAccepted *bool  `json:"privacy_accepted"`
	CaptchaID       string `json:"captcha_id"`
	CaptchaAnswer   string `json:"captcha_answer"`
}

type Message struct {
	Company, LastName, FirstName, Address, PostalLocality, Phone, Email, Message string
}

func Validate(input Input) (Message, error) {
	if input.PrivacyAccepted == nil || !*input.PrivacyAccepted {
		return Message{}, ErrInvalidMessage
	}
	company, ok := optional(input.Company, MaxCompanyCharacters)
	if !ok {
		return Message{}, ErrInvalidMessage
	}
	lastName, ok := required(input.LastName, MaxNameCharacters)
	if !ok {
		return Message{}, ErrInvalidMessage
	}
	firstName, ok := required(input.FirstName, MaxNameCharacters)
	if !ok {
		return Message{}, ErrInvalidMessage
	}
	address, ok := required(input.Address, MaxAddressCharacters)
	if !ok {
		return Message{}, ErrInvalidMessage
	}
	postalLocality, ok := required(input.PostalLocality, MaxPostalLocalityCharacters)
	if !ok {
		return Message{}, ErrInvalidMessage
	}
	phone, ok := optional(input.Phone, MaxPhoneCharacters)
	if !ok {
		return Message{}, ErrInvalidMessage
	}
	email := strings.TrimSpace(input.Email)
	if !validRunes(email, MaxEmailCharacters) || email == "" {
		return Message{}, ErrInvalidMessage
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return Message{}, ErrInvalidMessage
	}
	if !validRunes(input.Message, MaxMessageCharacters) || strings.TrimSpace(input.Message) == "" {
		return Message{}, ErrInvalidMessage
	}
	// Identity and address fields are normalized for transport, while the message
	// keeps the visitor's intentional whitespace and line breaks.
	return Message{Company: company, LastName: lastName, FirstName: firstName, Address: address, PostalLocality: postalLocality, Phone: phone, Email: email, Message: input.Message}, nil
}

func required(value string, limit int) (string, bool) {
	value = strings.TrimSpace(value)
	return value, value != "" && validRunes(value, limit)
}

func optional(value string, limit int) (string, bool) {
	value = strings.TrimSpace(value)
	return value, validRunes(value, limit)
}

func validRunes(value string, limit int) bool {
	// User-facing limits count Unicode code points rather than UTF-8 bytes, so an
	// accented or non-Latin character consumes one character of the field quota.
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit
}
