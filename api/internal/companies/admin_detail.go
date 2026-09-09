package companies

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrCompanyNotFound = errors.New("company not found")
	ErrCompanyStale    = errors.New("company stale")
)

type UpdateInput struct {
	Name              string
	Email             *string
	Phone             *string
	Address           string
	PostalCode        string
	Locality          string
	Country           string
	ExpectedUpdatedAt time.Time
}

type UpdateParams struct {
	Name              string
	Email             *string
	Phone             *string
	Address           string
	PostalCode        string
	Locality          string
	Country           string
	ExpectedUpdatedAt time.Time
}

type DetailRepository interface {
	GetCompanyByID(context.Context, int64) (CreatedCompany, error)
	UpdateCompany(context.Context, int64, UpdateParams) (CreatedCompany, error)
}

type DetailService struct{ repository DetailRepository }

func NewDetailService(repository DetailRepository) *DetailService {
	return &DetailService{repository: repository}
}

func (s *DetailService) Get(ctx context.Context, actor AdminActor, id int64) (CreatedCompany, error) {
	if actor.UserID <= 0 || actor.Role != "ADMIN" {
		return CreatedCompany{}, ErrCompanyCreationForbidden
	}
	if id <= 0 {
		return CreatedCompany{}, ErrInvalidCompany
	}
	company, err := s.repository.GetCompanyByID(ctx, id)
	if err != nil {
		return CreatedCompany{}, mapCompanyDetailError("get", err)
	}
	return company, nil
}

func (s *DetailService) Update(ctx context.Context, actor AdminActor, id int64, input UpdateInput) (CreatedCompany, error) {
	if actor.UserID <= 0 || actor.Role != "ADMIN" {
		return CreatedCompany{}, ErrCompanyCreationForbidden
	}
	if id <= 0 || input.ExpectedUpdatedAt.IsZero() {
		return CreatedCompany{}, ErrInvalidCompany
	}
	params, err := validateCompanyUpdate(input)
	if err != nil {
		return CreatedCompany{}, err
	}
	company, err := s.repository.UpdateCompany(ctx, id, params)
	if err != nil {
		return CreatedCompany{}, mapCompanyDetailError("update", err)
	}
	return company, nil
}

func validateCompanyUpdate(input UpdateInput) (UpdateParams, error) {
	name, ok := requiredCompanyText(input.Name, 255)
	if !ok {
		return UpdateParams{}, ErrInvalidCompany
	}
	email, ok := optionalCompanyEmail(input.Email)
	if !ok {
		return UpdateParams{}, ErrInvalidCompany
	}
	phone, ok := optionalCompanyText(input.Phone, 50)
	if !ok {
		return UpdateParams{}, ErrInvalidCompany
	}
	address, ok := requiredCompanyText(input.Address, 255)
	if !ok {
		return UpdateParams{}, ErrInvalidCompany
	}
	postalCode, ok := requiredCompanyText(input.PostalCode, 20)
	if !ok {
		return UpdateParams{}, ErrInvalidCompany
	}
	locality, ok := requiredCompanyText(input.Locality, 100)
	if !ok {
		return UpdateParams{}, ErrInvalidCompany
	}
	country, ok := requiredCompanyText(input.Country, 100)
	if !ok {
		return UpdateParams{}, ErrInvalidCompany
	}
	return UpdateParams{
		Name: name, Email: email, Phone: phone, Address: address, PostalCode: postalCode,
		Locality: locality, Country: country, ExpectedUpdatedAt: input.ExpectedUpdatedAt,
	}, nil
}

func mapCompanyDetailError(operation string, err error) error {
	if errors.Is(err, ErrCompanyNotFound) || errors.Is(err, ErrCompanyStale) {
		return err
	}
	return fmt.Errorf("companies: admin %s failed: %w", operation, err)
}
