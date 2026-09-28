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
	ErrEmployeeAssociationNotFound  = errors.New("employee association not found")
	ErrEmployeePermissionStale      = errors.New("employee permission stale")
	ErrEmployeePermissionActive     = errors.New("employee permission already active")
	ErrEmployeePermissionInactive   = errors.New("employee permission already inactive")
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

// L'association relie un User EMPLOYEE existant à une Company. Elle possède son
// propre état actif : un Employee actif peut avoir une permission inactive ici,
// et le même Employee peut disposer d'associations distinctes avec plusieurs Companies.
type EmployeeAssociationRepository interface {
	ListCompanyEmployees(context.Context, int64) ([]EmployeeAssociation, error)
	CreateCompanyEmployee(context.Context, int64, int64) (EmployeeAssociation, error)
	SetCompanyEmployeeActive(context.Context, int64, int64, time.Time, bool) error
}

func (s *EmployeeAssociationService) Deactivate(ctx context.Context, actor AdminActor, companyID, employeeID int64, expected time.Time) error {
	return s.changeActive(ctx, actor, companyID, employeeID, expected, false)
}

func (s *EmployeeAssociationService) Activate(ctx context.Context, actor AdminActor, companyID, employeeID int64, expected time.Time) error {
	return s.changeActive(ctx, actor, companyID, employeeID, expected, true)
}

func (s *EmployeeAssociationService) changeActive(ctx context.Context, actor AdminActor, companyID, employeeID int64, expected time.Time, active bool) error {
	if actor.UserID <= 0 || actor.Role != "ADMIN" {
		return ErrEmployeeAssociationForbidden
	}
	if companyID <= 0 || employeeID <= 0 || expected.IsZero() {
		return ErrEmployeeAssociationInvalid
	}
	err := s.repository.SetCompanyEmployeeActive(ctx, companyID, employeeID, expected, active)
	if err == nil || errors.Is(err, ErrEmployeeAssociationNotFound) || errors.Is(err, ErrEmployeePermissionStale) ||
		errors.Is(err, ErrEmployeePermissionActive) || errors.Is(err, ErrEmployeePermissionInactive) {
		return err
	}
	return fmt.Errorf("companies: change employee permission state: %w", err)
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
	// L'ID désigne un User existant ; associer ne crée ni ne duplique son identité.
	// Le repository vérifie qu'il possède bien le rôle EMPLOYEE attendu.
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
