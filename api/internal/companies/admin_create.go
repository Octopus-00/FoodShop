package companies

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/users"
)

var (
	ErrInvalidCompany            = errors.New("invalid company creation")
	ErrCompanyCreationForbidden  = errors.New("company creation forbidden")
	ErrEmailAlreadyExists        = errors.New("company main account email already exists")
	ErrCustomerNumberAlreadyUsed = errors.New("company customer number already exists")
)

type AdminActor struct {
	UserID int64
	Role   string
}

type CreateMainAccountInput struct {
	CustomerNumber *string
	Email          string
	Password       string
	FirstName      string
	LastName       string
	Phone          *string
}

type CreateCompanyInput struct {
	Name       string
	Email      *string
	Phone      *string
	Address    string
	PostalCode string
	Locality   string
	Country    string
}

type CreateInput struct {
	MainAccount CreateMainAccountInput
	Company     CreateCompanyInput
}

type CreateMainAccountParams struct {
	CustomerNumber *string
	Email          string
	PasswordHash   string
	FirstName      string
	LastName       string
	Phone          *string
}

type CreateCompanyParams struct {
	Name       string
	Email      *string
	Phone      *string
	Address    string
	PostalCode string
	Locality   string
	Country    string
}

type AtomicCreateParams struct {
	MainAccount CreateMainAccountParams
	Company     CreateCompanyParams
}

type CreatedMainAccount struct {
	ID             int64
	CustomerNumber *string
	Email          string
	FirstName      string
	LastName       string
	Phone          *string
	Active         bool
}

type CreatedCompany struct {
	ID                   int64
	Name                 string
	Email                *string
	Phone                *string
	Address              string
	PostalCode           string
	Locality             string
	Country              string
	Active               bool
	CreatedAt, UpdatedAt time.Time
	MainAccount          CreatedMainAccount
}

type AtomicCreator interface {
	CreateCompanyWithMainAccount(context.Context, AtomicCreateParams) (CreatedCompany, error)
}

type PasswordHasher func(string) (string, error)

type CreateService struct {
	repository   AtomicCreator
	hashPassword PasswordHasher
}

func NewCreateService(repository AtomicCreator, hashPassword PasswordHasher) *CreateService {
	return &CreateService{repository: repository, hashPassword: hashPassword}
}

func (s *CreateService) Create(ctx context.Context, actor AdminActor, input CreateInput) (CreatedCompany, error) {
	if actor.UserID <= 0 || actor.Role != users.RoleAdmin {
		return CreatedCompany{}, ErrCompanyCreationForbidden
	}
	params, password, err := validateCreate(input)
	if err != nil {
		return CreatedCompany{}, err
	}
	if s.repository == nil || s.hashPassword == nil {
		return CreatedCompany{}, errors.New("companies: create dependencies unavailable")
	}
	params.MainAccount.PasswordHash, err = s.hashPassword(password)
	if err != nil {
		return CreatedCompany{}, errors.New("companies: hash password failed")
	}
	created, err := s.repository.CreateCompanyWithMainAccount(ctx, params)
	if err != nil {
		if errors.Is(err, ErrEmailAlreadyExists) || errors.Is(err, ErrCustomerNumberAlreadyUsed) {
			return CreatedCompany{}, err
		}
		return CreatedCompany{}, fmt.Errorf("companies: create failed: %w", err)
	}
	return created, nil
}

func validateCreate(input CreateInput) (AtomicCreateParams, string, error) {
	email, err := users.CanonicalizeEmail(input.MainAccount.Email)
	if err != nil || !validCompanyPassword(input.MainAccount.Password) {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	firstName, ok := requiredCompanyText(input.MainAccount.FirstName, 100)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	lastName, ok := requiredCompanyText(input.MainAccount.LastName, 100)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	customerNumber, ok := optionalNonEmptyCompanyText(input.MainAccount.CustomerNumber, 50)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	accountPhone, ok := optionalCompanyText(input.MainAccount.Phone, 50)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	name, ok := requiredCompanyText(input.Company.Name, 255)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	companyEmail, ok := optionalCompanyEmail(input.Company.Email)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	companyPhone, ok := optionalCompanyText(input.Company.Phone, 50)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	address, ok := requiredCompanyText(input.Company.Address, 255)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	postalCode, ok := requiredCompanyText(input.Company.PostalCode, 20)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	locality, ok := requiredCompanyText(input.Company.Locality, 100)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	country, ok := requiredCompanyText(input.Company.Country, 100)
	if !ok {
		return AtomicCreateParams{}, "", ErrInvalidCompany
	}
	return AtomicCreateParams{
		MainAccount: CreateMainAccountParams{CustomerNumber: customerNumber, Email: email, FirstName: firstName, LastName: lastName, Phone: accountPhone},
		Company:     CreateCompanyParams{Name: name, Email: companyEmail, Phone: companyPhone, Address: address, PostalCode: postalCode, Locality: locality, Country: country},
	}, input.MainAccount.Password, nil
}

func validCompanyPassword(value string) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) >= 10 && len(value) <= 1024
}

func requiredCompanyText(value string, maximum int) (string, bool) {
	if !utf8.ValidString(value) {
		return "", false
	}
	value = strings.TrimSpace(value)
	return value, value != "" && utf8.RuneCountInString(value) <= maximum
}

func optionalNonEmptyCompanyText(value *string, maximum int) (*string, bool) {
	if value == nil {
		return nil, true
	}
	trimmed, ok := requiredCompanyText(*value, maximum)
	if !ok {
		return nil, false
	}
	return &trimmed, true
}

func optionalCompanyText(value *string, maximum int) (*string, bool) {
	if value == nil {
		return nil, true
	}
	if !utf8.ValidString(*value) {
		return nil, false
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil, true
	}
	if utf8.RuneCountInString(trimmed) > maximum {
		return nil, false
	}
	return &trimmed, true
}

func optionalCompanyEmail(value *string) (*string, bool) {
	if value == nil {
		return nil, true
	}
	if !utf8.ValidString(*value) {
		return nil, false
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil, true
	}
	if trimmed != *value || utf8.RuneCountInString(trimmed) > 255 {
		return nil, false
	}
	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Address != trimmed {
		return nil, false
	}
	canonical := strings.ToLower(trimmed)
	return &canonical, true
}
