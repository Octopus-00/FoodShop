package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidAdminUser            = errors.New("invalid admin user")
	ErrAdminUserForbidden          = errors.New("admin user creation forbidden")
	ErrEmailAlreadyExists          = errors.New("user email already exists")
	ErrCustomerNumberAlreadyExists = errors.New("customer number already exists")
)

type AdminCreateActor struct {
	UserID int64
	Role   string
}

type AdminCreateInput struct {
	Role, CustomerType, Email, Password, FirstName, LastName      string
	CustomerNumber, Phone, Address, PostalCode, Locality, Country *string
}

type AdminCreateParams struct {
	Role, CustomerType, Email, PasswordHash, FirstName, LastName  string
	CustomerNumber, Phone, Address, PostalCode, Locality, Country *string
}

type AdminCreatedUser struct {
	ID                                                            int64
	Role, CustomerType, Email, FirstName, LastName                string
	CustomerNumber, Phone, Address, PostalCode, Locality, Country *string
	Active                                                        bool
	CreatedAt, UpdatedAt                                          time.Time
}

type AdminCreateRepository interface {
	CreateAdminUser(context.Context, AdminCreateParams) (AdminCreatedUser, error)
}

type PasswordHasher func(string) (string, error)

type AdminCreateService struct {
	repository   AdminCreateRepository
	hashPassword PasswordHasher
}

func NewAdminCreateService(repository AdminCreateRepository, hashPassword PasswordHasher) *AdminCreateService {
	return &AdminCreateService{repository: repository, hashPassword: hashPassword}
}

func (s *AdminCreateService) Create(ctx context.Context, actor AdminCreateActor, input AdminCreateInput) (AdminCreatedUser, error) {
	if actor.UserID <= 0 || actor.Role != RoleAdmin {
		return AdminCreatedUser{}, ErrAdminUserForbidden
	}
	params, password, err := validateAdminCreate(input)
	if err != nil {
		return AdminCreatedUser{}, err
	}
	if s.repository == nil || s.hashPassword == nil {
		return AdminCreatedUser{}, fmt.Errorf("users: create dependencies unavailable")
	}
	params.PasswordHash, err = s.hashPassword(password)
	if err != nil {
		return AdminCreatedUser{}, fmt.Errorf("users: hash password failed")
	}
	created, err := s.repository.CreateAdminUser(ctx, params)
	if err != nil {
		if errors.Is(err, ErrEmailAlreadyExists) || errors.Is(err, ErrCustomerNumberAlreadyExists) {
			return AdminCreatedUser{}, err
		}
		return AdminCreatedUser{}, fmt.Errorf("users: create failed: %w", err)
	}
	return created, nil
}

func validateAdminCreate(input AdminCreateInput) (AdminCreateParams, string, error) {
	if input.CustomerType != CustomerIndividual ||
		(input.Role != RoleUser && input.Role != RoleEmployee && input.Role != RoleAdmin) {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	email, err := CanonicalizeEmail(input.Email)
	if err != nil || !validPassword(input.Password) {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	firstName, ok := requiredAdminText(input.FirstName, 100)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	lastName, ok := requiredAdminText(input.LastName, 100)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	customerNumber, ok := optionalNonEmptyAdminText(input.CustomerNumber, 50)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	phone, ok := optionalEmptyAsNilAdminText(input.Phone, 50)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	address, ok := optionalNonEmptyAdminText(input.Address, 255)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	postalCode, ok := optionalNonEmptyAdminText(input.PostalCode, 20)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	locality, ok := optionalNonEmptyAdminText(input.Locality, 100)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	country, ok := optionalNonEmptyAdminText(input.Country, 100)
	if !ok {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	if input.Role == RoleUser && (address == nil || postalCode == nil || locality == nil || country == nil) {
		return AdminCreateParams{}, "", ErrInvalidAdminUser
	}
	return AdminCreateParams{
		Role: input.Role, CustomerType: input.CustomerType, Email: email,
		FirstName: firstName, LastName: lastName, CustomerNumber: customerNumber,
		Phone: phone, Address: address, PostalCode: postalCode, Locality: locality, Country: country,
	}, input.Password, nil
}

func validPassword(password string) bool {
	return utf8.ValidString(password) && utf8.RuneCountInString(password) >= 10 && len(password) <= 1024
}

func requiredAdminText(value string, max int) (string, bool) {
	if !utf8.ValidString(value) {
		return "", false
	}
	value = strings.TrimSpace(value)
	return value, value != "" && utf8.RuneCountInString(value) <= max
}

func optionalNonEmptyAdminText(value *string, max int) (*string, bool) {
	if value == nil {
		return nil, true
	}
	trimmed, ok := requiredAdminText(*value, max)
	if !ok {
		return nil, false
	}
	return &trimmed, true
}

func optionalEmptyAsNilAdminText(value *string, max int) (*string, bool) {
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
	if utf8.RuneCountInString(trimmed) > max {
		return nil, false
	}
	return &trimmed, true
}
