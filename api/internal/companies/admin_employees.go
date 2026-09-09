package companies

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrEmployeeAssociationInvalid   = errors.New("invalid employee association")
	ErrEmployeeAssociationForbidden = errors.New("employee association forbidden")
	ErrEmployeeNotFound             = errors.New("employee not found")
	ErrAssociationAlreadyExists     = errors.New("employee association already exists")
)

type AssociatedEmployee struct {
	ID        int64
	FirstName string
	LastName  string
	Email     string
	Active    bool
}

type EmployeeAssociation struct {
	Employee             AssociatedEmployee
	Active               bool
	CreatedAt, UpdatedAt time.Time
}

type EmployeeAssociationRepository interface {
	ListCompanyEmployees(context.Context, int64) ([]EmployeeAssociation, error)
	CreateCompanyEmployee(context.Context, int64, int64) (EmployeeAssociation, error)
}

type EmployeeAssociationService struct{ repository EmployeeAssociationRepository }

func NewEmployeeAssociationService(repository EmployeeAssociationRepository) *EmployeeAssociationService {
	return &EmployeeAssociationService{repository: repository}
}

func (s *EmployeeAssociationService) List(ctx context.Context, actor AdminActor, companyID int64) ([]EmployeeAssociation, error) {
	if actor.UserID <= 0 || actor.Role != "ADMIN" {
		return nil, ErrEmployeeAssociationForbidden
	}
	if companyID <= 0 {
		return nil, ErrEmployeeAssociationInvalid
	}
	items, err := s.repository.ListCompanyEmployees(ctx, companyID)
	if err != nil {
		if errors.Is(err, ErrCompanyNotFound) {
			return nil, err
		}
		return nil, fmt.Errorf("companies: list employee associations: %w", err)
	}
	return items, nil
}

func (s *EmployeeAssociationService) Associate(ctx context.Context, actor AdminActor, companyID, employeeID int64) (EmployeeAssociation, error) {
	if actor.UserID <= 0 || actor.Role != "ADMIN" {
		return EmployeeAssociation{}, ErrEmployeeAssociationForbidden
	}
	if companyID <= 0 || employeeID <= 0 {
		return EmployeeAssociation{}, ErrEmployeeAssociationInvalid
	}
	association, err := s.repository.CreateCompanyEmployee(ctx, companyID, employeeID)
	if err != nil {
		if errors.Is(err, ErrCompanyNotFound) || errors.Is(err, ErrEmployeeNotFound) ||
			errors.Is(err, ErrEmployeeAssociationInvalid) || errors.Is(err, ErrAssociationAlreadyExists) {
			return EmployeeAssociation{}, err
		}
		return EmployeeAssociation{}, fmt.Errorf("companies: associate employee: %w", err)
	}
	return association, nil
}
