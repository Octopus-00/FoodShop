package companies

import (
	"context"
	"errors"
	"fmt"
)

var ErrEmployeeCompaniesForbidden = errors.New("employee companies forbidden")

// EmployeeShopIdentity contient uniquement les faits de session nécessaires à
// la lecture self-service. La base reste responsable des états persistants.
type EmployeeShopIdentity struct {
	UserID       int64
	Role         string
	CustomerType string
}

// EmployeeCompany est la projection minimale proposée dans le futur sélecteur.
type EmployeeCompany struct {
	CompanyID int64
	Name      string
}

type EmployeeCompanyReader interface {
	ListAccessibleEmployeeCompanies(context.Context, int64) ([]EmployeeCompany, error)
}

type EmployeeCompaniesService struct{ repository EmployeeCompanyReader }

func NewEmployeeCompaniesService(repository EmployeeCompanyReader) *EmployeeCompaniesService {
	return &EmployeeCompaniesService{repository: repository}
}

// List refuse toute identité autre qu'EMPLOYEE + INDIVIDUAL. Une liste vide
// reste un résultat valide : aucune Company n'est sélectionnée implicitement.
// La sélection frontend n'accorde aucun droit durable ; chaque opération métier
// revalide ensuite Company, Employee et permission dans PostgreSQL.
func (service *EmployeeCompaniesService) List(
	ctx context.Context,
	identity EmployeeShopIdentity,
) ([]EmployeeCompany, error) {
	if identity.UserID <= 0 || identity.Role != "EMPLOYEE" || identity.CustomerType != "INDIVIDUAL" {
		return nil, ErrEmployeeCompaniesForbidden
	}
	items, err := service.repository.ListAccessibleEmployeeCompanies(ctx, identity.UserID)
	if err != nil {
		return nil, fmt.Errorf("companies: list accessible employee companies: %w", err)
	}
	if items == nil {
		items = []EmployeeCompany{}
	}
	return items, nil
}
