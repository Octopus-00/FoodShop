package orders

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var errInconsistentCompanyMainAccount = errors.New("inconsistent company main account")

// CustomerUserFacts conserve les faits persistants nécessaires à la future
// validation métier. Les pointeurs reproduisent exactement les NULL SQL.
type CustomerUserFacts struct {
	ID             int64
	CustomerNumber *string
	FirstName      string
	LastName       string
	Email          string
	Phone          *string
	Address        *string
	PostalCode     *string
	Locality       *string
	Country        *string
	CustomerType   string
	Role           string
	Active         bool
}

// CompanyFacts garde séparément les coordonnées commerciales et celles du
// compte principal. Le futur Service choisira les snapshots après validation.
type CompanyFacts struct {
	ID                int64
	Name              string
	Address           string
	PostalCode        string
	Locality          string
	Country           string
	Phone             *string
	Email             *string
	Active            bool
	MainAccountUserID int64
}

type EmployeePermissionFacts struct {
	CompanyID  int64
	EmployeeID int64
	Active     bool
}

type IndividualResolution struct {
	User CustomerUserFacts
}

type MainAccountCompanyResolution struct {
	Company     CompanyFacts
	MainAccount CustomerUserFacts
}

type EmployeeCompanyResolution struct {
	Employee    CustomerUserFacts
	Company     CompanyFacts
	Permission  EmployeePermissionFacts
	MainAccount CustomerUserFacts
}

const lockCustomerUserSQL = `
SELECT id, customer_number, first_name, last_name, email, phone,
       address, postal_code, locality, country,
       customer_type::text, role::text, active
FROM users
WHERE id = $1
FOR UPDATE;`

const lockMainAccountCompanySQL = `
SELECT id, company_name, address, postal_code, locality, country,
       phone, email, active, main_account_user_id
FROM companies
WHERE main_account_user_id = $1
FOR UPDATE;`

const lockCompanySQL = `
SELECT id, company_name, address, postal_code, locality, country,
       phone, email, active, main_account_user_id
FROM companies
WHERE id = $1
FOR UPDATE;`

const lockEmployeePermissionSQL = `
SELECT company_id, employee_user_id, active
FROM company_employee_permissions
WHERE company_id = $1 AND employee_user_id = $2
FOR UPDATE;`

// ResolveIndividual verrouille et charge le User exact. L'état actif, le rôle,
// le type client et la complétude de l'adresse seront contrôlés par le Service.
func (store *TransactionStore) ResolveIndividual(
	ctx context.Context,
	actorID int64,
) (IndividualResolution, error) {
	user, err := store.lockCustomerUser(ctx, actorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return IndividualResolution{}, ErrCustomerNotFound
	}
	if err != nil {
		return IndividualResolution{}, newCustomerRepositoryFailure("resolve individual", err)
	}
	return IndividualResolution{User: user}, nil
}

// ResolveMainAccountCompany verrouille d'abord la Company, puis son compte
// principal. Cet ordre suit celui du trigger PostgreSQL créé par la migration 043.
func (store *TransactionStore) ResolveMainAccountCompany(
	ctx context.Context,
	actorID int64,
) (MainAccountCompanyResolution, error) {
	company, err := scanCompany(store.db.QueryRow(ctx, lockMainAccountCompanySQL, actorID))
	if errors.Is(err, pgx.ErrNoRows) {
		return MainAccountCompanyResolution{}, ErrCompanyNotFound
	}
	if err != nil {
		return MainAccountCompanyResolution{}, newCustomerRepositoryFailure("resolve main account company", err)
	}

	account, err := store.lockCustomerUser(ctx, company.MainAccountUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return MainAccountCompanyResolution{}, newCustomerRepositoryFailure(
			"load company main account",
			errInconsistentCompanyMainAccount,
		)
	}
	if err != nil {
		return MainAccountCompanyResolution{}, newCustomerRepositoryFailure("load company main account", err)
	}
	return MainAccountCompanyResolution{Company: company, MainAccount: account}, nil
}

// ResolveEmployeeCompany verrouille Company, Users dans l'ordre croissant des
// IDs, puis permission. Une permission inactive reste chargée et distinguable.
func (store *TransactionStore) ResolveEmployeeCompany(
	ctx context.Context,
	actorID int64,
	companyID int64,
) (EmployeeCompanyResolution, error) {
	company, err := scanCompany(store.db.QueryRow(ctx, lockCompanySQL, companyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return EmployeeCompanyResolution{}, ErrCompanyNotFound
	}
	if err != nil {
		return EmployeeCompanyResolution{}, newCustomerRepositoryFailure("resolve employee company", err)
	}

	// Tous les workflows concurrents prennent les verrous User par ID croissant.
	// Cet ordre déterministe évite que deux transactions verrouillent les mêmes
	// lignes dans un ordre opposé, ce qui réduit le risque de deadlock.
	users := make(map[int64]CustomerUserFacts, 2)
	firstID, secondID := actorID, company.MainAccountUserID
	if secondID < firstID {
		firstID, secondID = secondID, firstID
	}
	for _, userID := range []int64{firstID, secondID} {
		if _, loaded := users[userID]; loaded {
			continue
		}
		user, loadErr := store.lockCustomerUser(ctx, userID)
		if errors.Is(loadErr, pgx.ErrNoRows) {
			if userID == actorID {
				return EmployeeCompanyResolution{}, ErrCustomerNotFound
			}
			return EmployeeCompanyResolution{}, newCustomerRepositoryFailure(
				"load company main account",
				errInconsistentCompanyMainAccount,
			)
		}
		if loadErr != nil {
			return EmployeeCompanyResolution{}, newCustomerRepositoryFailure("load employee company users", loadErr)
		}
		users[userID] = user
	}

	permission, err := scanEmployeePermission(store.db.QueryRow(
		ctx,
		lockEmployeePermissionSQL,
		companyID,
		actorID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return EmployeeCompanyResolution{}, ErrEmployeePermissionNotFound
	}
	if err != nil {
		return EmployeeCompanyResolution{}, newCustomerRepositoryFailure("load employee permission", err)
	}

	return EmployeeCompanyResolution{
		Employee:    users[actorID],
		Company:     company,
		Permission:  permission,
		MainAccount: users[company.MainAccountUserID],
	}, nil
}

func (store *TransactionStore) lockCustomerUser(ctx context.Context, id int64) (CustomerUserFacts, error) {
	return scanCustomerUser(store.db.QueryRow(ctx, lockCustomerUserSQL, id))
}

func scanCustomerUser(row pgx.Row) (CustomerUserFacts, error) {
	var user CustomerUserFacts
	err := row.Scan(
		&user.ID,
		&user.CustomerNumber,
		&user.FirstName,
		&user.LastName,
		&user.Email,
		&user.Phone,
		&user.Address,
		&user.PostalCode,
		&user.Locality,
		&user.Country,
		&user.CustomerType,
		&user.Role,
		&user.Active,
	)
	return user, err
}

func scanCompany(row pgx.Row) (CompanyFacts, error) {
	var company CompanyFacts
	err := row.Scan(
		&company.ID,
		&company.Name,
		&company.Address,
		&company.PostalCode,
		&company.Locality,
		&company.Country,
		&company.Phone,
		&company.Email,
		&company.Active,
		&company.MainAccountUserID,
	)
	return company, err
}

func scanEmployeePermission(row pgx.Row) (EmployeePermissionFacts, error) {
	var permission EmployeePermissionFacts
	err := row.Scan(&permission.CompanyID, &permission.EmployeeID, &permission.Active)
	return permission, err
}

// customerRepositoryFailure expose une opération neutre et conserve la cause
// pour errors.Is, sans incorporer le message technique PostgreSQL dans Error().
type customerRepositoryFailure struct {
	operation string
	cause     error
}

func (failure customerRepositoryFailure) Error() string {
	return fmt.Sprintf("orders customer repository: %s failed", failure.operation)
}

func (failure customerRepositoryFailure) Unwrap() error { return failure.cause }

func newCustomerRepositoryFailure(operation string, cause error) error {
	return customerRepositoryFailure{operation: operation, cause: cause}
}
