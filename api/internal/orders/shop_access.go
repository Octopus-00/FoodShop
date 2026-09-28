package orders

import (
	"context"
	"errors"
	"time"

	"foodshop/api/internal/sessions"

	"github.com/jackc/pgx/v5"
)

var (
	ErrCompanyContextRequired   = errors.New("company context required")
	ErrCompanyContextNotAllowed = errors.New("company context not applicable")
	ErrCompanyShopAccessDenied  = errors.New("company shop access denied")
)

type companyShopAccessDB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type CompanyShopStatus struct {
	Open     bool
	Timezone string
}

// CompanyShopAccessService centralise l'autorisation du contexte Company. Le
// calendrier est ensuite évalué uniquement pour le compte principal Company ;
// un Employee autorisé accède au catalogue indépendamment de l'heure.
type CompanyShopAccessService struct {
	db    companyShopAccessDB
	clock func() time.Time
}

func NewCompanyShopAccessService(db companyShopAccessDB, clock func() time.Time) *CompanyShopAccessService {
	if clock == nil {
		clock = time.Now
	}
	return &CompanyShopAccessService{db: db, clock: clock}
}

const mainAccountShopAccessSQL = `SELECT c.id
FROM companies AS c
JOIN users AS account ON account.id = c.main_account_user_id
WHERE c.main_account_user_id = $1
  AND c.active
  AND account.active
  AND account.role = 'USER'
  AND account.customer_type = 'COMPANY';`

const employeeShopAccessSQL = `SELECT c.id
FROM company_employee_permissions AS permission
JOIN companies AS c ON c.id = permission.company_id
JOIN users AS employee ON employee.id = permission.employee_user_id
JOIN users AS account ON account.id = c.main_account_user_id
WHERE permission.employee_user_id = $1
  AND permission.company_id = $2
  AND permission.active
  AND c.active
  AND employee.active
  AND employee.role = 'EMPLOYEE'
  AND employee.customer_type = 'INDIVIDUAL'
  AND account.active
  AND account.role = 'USER'
  AND account.customer_type = 'COMPANY';`

func (service *CompanyShopAccessService) Status(ctx context.Context, identity sessions.Identity, companyID *int64) (CompanyShopStatus, error) {
	if identity.Role != "USER" || identity.CustomerType != "COMPANY" {
		return CompanyShopStatus{}, ErrCompanyContextNotAllowed
	}
	if err := service.authorize(ctx, identity, companyID); err != nil {
		return CompanyShopStatus{}, err
	}
	now := service.clock()
	day, err := LoadCompanyShopDay(ctx, service.db, now)
	if err != nil {
		return CompanyShopStatus{}, err
	}
	open, err := IsCompanyShopOpenAt(now, day)
	if err != nil {
		return CompanyShopStatus{}, err
	}
	return CompanyShopStatus{Open: open, Timezone: day.Timezone}, nil
}

// AuthorizeCatalog laisse Individual inchangé, revalide le contexte Employee
// sans décision temporelle et applique le calendrier au compte principal.
func (service *CompanyShopAccessService) AuthorizeCatalog(ctx context.Context, identity sessions.Identity, companyID *int64) error {
	if identity.Role == "USER" && identity.CustomerType == "INDIVIDUAL" {
		if companyID != nil {
			return ErrCompanyContextNotAllowed
		}
		return nil
	}
	if identity.Role == "EMPLOYEE" && identity.CustomerType == "INDIVIDUAL" {
		return service.authorize(ctx, identity, companyID)
	}
	status, err := service.Status(ctx, identity, companyID)
	if err != nil {
		return err
	}
	if !status.Open {
		return ErrCompanyShopClosed
	}
	return nil
}

func (service *CompanyShopAccessService) authorize(ctx context.Context, identity sessions.Identity, companyID *int64) error {
	// Identity sélectionne le cas, puis PostgreSQL revalide le compte principal ou
	// l'association Employee/Company complète. Une session encore valide ne fige
	// ni l'activation de la Company, ni celle du User, ni la permission Employee.
	var row pgx.Row
	switch {
	case identity.Role == "USER" && identity.CustomerType == "COMPANY":
		if companyID != nil {
			return ErrCompanyContextNotAllowed
		}
		row = service.db.QueryRow(ctx, mainAccountShopAccessSQL, identity.UserID)
	case identity.Role == "EMPLOYEE" && identity.CustomerType == "INDIVIDUAL":
		if companyID == nil {
			return ErrCompanyContextRequired
		}
		row = service.db.QueryRow(ctx, employeeShopAccessSQL, identity.UserID, *companyID)
	default:
		return ErrCompanyShopAccessDenied
	}
	var resolvedID int64
	if err := row.Scan(&resolvedID); errors.Is(err, pgx.ErrNoRows) {
		return ErrCompanyShopAccessDenied
	} else if err != nil {
		return err
	}
	return nil
}
