package users

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrAdminUserNotFound = errors.New("admin user not found")
	ErrAdminUserStale    = errors.New("admin user stale")
)

type AdminUpdateInput struct {
	CustomerNumber, Phone, Address, PostalCode, Locality, Country *string
	Email, FirstName, LastName                                    string
	ExpectedUpdatedAt                                             time.Time
}

type AdminUpdateParams struct {
	CustomerNumber, Phone, Address, PostalCode, Locality, Country *string
	Email, FirstName, LastName                                    string
	ExpectedUpdatedAt                                             time.Time
}

type AdminDetailRepository interface {
	GetAdminUserByID(context.Context, int64) (AdminCreatedUser, error)
	UpdateAdminUser(context.Context, int64, AdminUpdateParams) (AdminCreatedUser, error)
}

type AdminDetailService struct{ repository AdminDetailRepository }

func NewAdminDetailService(repository AdminDetailRepository) *AdminDetailService {
	return &AdminDetailService{repository: repository}
}

func (s *AdminDetailService) Get(ctx context.Context, actor AdminCreateActor, id int64) (AdminCreatedUser, error) {
	if actor.UserID <= 0 || actor.Role != RoleAdmin {
		return AdminCreatedUser{}, ErrAdminUserForbidden
	}
	if id <= 0 {
		return AdminCreatedUser{}, ErrInvalidAdminUser
	}
	user, err := s.repository.GetAdminUserByID(ctx, id)
	if err != nil {
		return AdminCreatedUser{}, mapAdminDetailError("get", err)
	}
	return user, nil
}

func (s *AdminDetailService) Update(ctx context.Context, actor AdminCreateActor, id int64, input AdminUpdateInput) (AdminCreatedUser, error) {
	if actor.UserID <= 0 || actor.Role != RoleAdmin {
		return AdminCreatedUser{}, ErrAdminUserForbidden
	}
	if id <= 0 || input.ExpectedUpdatedAt.IsZero() {
		return AdminCreatedUser{}, ErrInvalidAdminUser
	}
	current, err := s.repository.GetAdminUserByID(ctx, id)
	if err != nil {
		return AdminCreatedUser{}, mapAdminDetailError("update get", err)
	}
	// Le rôle et le type ne sont pas modifiables ici. Leur combinaison persistée
	// décide si une adresse complète reste obligatoire pour l'état courant.
	params, err := validateAdminUpdate(input, current.Role == RoleUser && current.CustomerType == CustomerIndividual)
	if err != nil {
		return AdminCreatedUser{}, err
	}
	updated, err := s.repository.UpdateAdminUser(ctx, id, params)
	if err != nil {
		return AdminCreatedUser{}, mapAdminDetailError("update", err)
	}
	return updated, nil
}

func validateAdminUpdate(input AdminUpdateInput, requireAddress bool) (AdminUpdateParams, error) {
	email, err := CanonicalizeEmail(input.Email)
	if err != nil {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	firstName, ok := requiredAdminText(input.FirstName, 100)
	if !ok {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	lastName, ok := requiredAdminText(input.LastName, 100)
	if !ok {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	customerNumber, ok := optionalNonEmptyAdminText(input.CustomerNumber, 50)
	if !ok {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	phone, ok := optionalEmptyAsNilAdminText(input.Phone, 50)
	if !ok {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	address, ok := optionalNonEmptyAdminText(input.Address, 255)
	if !ok {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	postalCode, ok := optionalNonEmptyAdminText(input.PostalCode, 20)
	if !ok {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	locality, ok := optionalNonEmptyAdminText(input.Locality, 100)
	if !ok {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	country, ok := optionalNonEmptyAdminText(input.Country, 100)
	if !ok || requireAddress && (address == nil || postalCode == nil || locality == nil || country == nil) {
		return AdminUpdateParams{}, ErrInvalidAdminUser
	}
	return AdminUpdateParams{
		CustomerNumber: customerNumber, Email: email, FirstName: firstName, LastName: lastName,
		Phone: phone, Address: address, PostalCode: postalCode, Locality: locality, Country: country,
		ExpectedUpdatedAt: input.ExpectedUpdatedAt,
	}, nil
}

func mapAdminDetailError(operation string, err error) error {
	if errors.Is(err, ErrAdminUserNotFound) || errors.Is(err, ErrAdminUserStale) ||
		errors.Is(err, ErrEmailAlreadyExists) || errors.Is(err, ErrCustomerNumberAlreadyExists) {
		return err
	}
	return fmt.Errorf("users: admin %s failed: %w", operation, err)
}
