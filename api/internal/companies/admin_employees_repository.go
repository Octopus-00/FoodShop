package companies

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const listCompanyEmployeesSQL = `SELECT
    p.employee_user_id,p.active,p.created_at,p.updated_at,
    u.first_name,u.last_name,u.email,u.active
FROM companies c
LEFT JOIN company_employee_permissions p ON p.company_id=c.id
LEFT JOIN users u ON u.id=p.employee_user_id
WHERE c.id=$1
ORDER BY LOWER(u.last_name) ASC NULLS LAST,
         LOWER(u.first_name) ASC NULLS LAST,
         p.employee_user_id ASC NULLS LAST;`

func (r *Repository) ListCompanyEmployees(ctx context.Context, companyID int64) ([]EmployeeAssociation, error) {
	rows, err := r.db.Query(ctx, listCompanyEmployeesSQL, companyID)
	if err != nil {
		return nil, fmt.Errorf("companies: query employee associations failed")
	}
	defer rows.Close()
	items := []EmployeeAssociation{}
	foundCompany := false
	for rows.Next() {
		foundCompany = true
		var employeeID *int64
		var associationActive *bool
		var createdAt, updatedAt *time.Time
		var firstName, lastName, email *string
		var employeeActive *bool
		if err := rows.Scan(&employeeID, &associationActive, &createdAt, &updatedAt, &firstName, &lastName, &email, &employeeActive); err != nil {
			return nil, fmt.Errorf("companies: scan employee association failed")
		}
		if employeeID == nil {
			continue
		}
		if associationActive == nil || createdAt == nil || updatedAt == nil || firstName == nil || lastName == nil || email == nil || employeeActive == nil {
			return nil, fmt.Errorf("companies: inconsistent employee association")
		}
		items = append(items, EmployeeAssociation{Employee: AssociatedEmployee{ID: *employeeID, FirstName: *firstName, LastName: *lastName, Email: *email, Active: *employeeActive}, Active: *associationActive, CreatedAt: *createdAt, UpdatedAt: *updatedAt})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("companies: employee association rows failed")
	}
	if !foundCompany {
		return nil, ErrCompanyNotFound
	}
	return items, nil
}

const lockAssociationCompanySQL = `SELECT id FROM companies WHERE id=$1 FOR KEY SHARE;`
const lockAssociationEmployeeSQL = `SELECT id,first_name,last_name,email,active,role::text,customer_type::text FROM users WHERE id=$1 FOR UPDATE;`
const insertEmployeeAssociationSQL = `INSERT INTO company_employee_permissions(company_id,employee_user_id,active)
VALUES($1,$2,TRUE) RETURNING active,created_at,updated_at;`

func (r *Repository) CreateCompanyEmployee(ctx context.Context, companyID, employeeID int64) (result EmployeeAssociation, returnedError error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return EmployeeAssociation{}, errors.New("companies: transactions unsupported")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return EmployeeAssociation{}, errors.New("companies: begin employee association failed")
	}
	defer func() {
		if rollbackErr := tx.Rollback(context.Background()); returnedError == nil && rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			returnedError = errors.New("companies: rollback employee association failed")
		}
	}()

	// KEY SHARE garde la Company référencable sans bloquer ses mises à jour
	// ordinaires ; UPDATE stabilise les propriétés de l'Employee validées ensuite.
	var lockedCompanyID int64
	if err = tx.QueryRow(ctx, lockAssociationCompanySQL, companyID).Scan(&lockedCompanyID); errors.Is(err, pgx.ErrNoRows) {
		return EmployeeAssociation{}, ErrCompanyNotFound
	} else if err != nil {
		return EmployeeAssociation{}, errors.New("companies: lock association company failed")
	}

	var role, customerType string
	result.Employee.ID = employeeID
	if err = tx.QueryRow(ctx, lockAssociationEmployeeSQL, employeeID).Scan(
		&result.Employee.ID, &result.Employee.FirstName, &result.Employee.LastName,
		&result.Employee.Email, &result.Employee.Active, &role, &customerType,
	); errors.Is(err, pgx.ErrNoRows) {
		return EmployeeAssociation{}, ErrEmployeeNotFound
	} else if err != nil {
		return EmployeeAssociation{}, errors.New("companies: lock association employee failed")
	}
	if role != "EMPLOYEE" || customerType != "INDIVIDUAL" {
		return EmployeeAssociation{}, ErrEmployeeAssociationInvalid
	}

	err = tx.QueryRow(ctx, insertEmployeeAssociationSQL, companyID, employeeID).Scan(&result.Active, &result.CreatedAt, &result.UpdatedAt)
	if err != nil {
		// Un pré-check ne garantirait rien face à deux créations concurrentes. La
		// contrainte UNIQUE PostgreSQL tranche la course ; SQLSTATE et nom de
		// contrainte sont traduits sans exposer le texte du pilote.
		var postgres *pgconn.PgError
		if errors.As(err, &postgres) && postgres.Code == "23505" && postgres.ConstraintName == "uq_company_employee" {
			return EmployeeAssociation{}, ErrAssociationAlreadyExists
		}
		return EmployeeAssociation{}, errors.New("companies: insert employee association failed")
	}
	if err = tx.Commit(ctx); err != nil {
		return EmployeeAssociation{}, errors.New("companies: commit employee association failed")
	}
	return result, nil
}

func (r *Repository) SetCompanyEmployeeActive(ctx context.Context, companyID, employeeID int64, expected time.Time, active bool) (result error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("companies: transactions unsupported")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return errors.New("companies: begin employee permission transition failed")
	}
	defer func() {
		if rollbackErr := tx.Rollback(context.Background()); result == nil && rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			result = errors.New("companies: rollback employee permission transition failed")
		}
	}()

	var currentActive bool
	var currentUpdatedAt time.Time
	err = tx.QueryRow(ctx, `SELECT active,updated_at
FROM company_employee_permissions
WHERE company_id=$1 AND employee_user_id=$2
FOR UPDATE;`, companyID, employeeID).Scan(&currentActive, &currentUpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEmployeeAssociationNotFound
	}
	if err != nil {
		return errors.New("companies: lock employee permission failed")
	}
	// La version est volontairement contrôlée avant l'état afin qu'une requête
	// périmée retourne toujours stale_employee_permission.
	if !currentUpdatedAt.Equal(expected) {
		return ErrEmployeePermissionStale
	}
	if currentActive == active {
		if active {
			return ErrEmployeePermissionActive
		}
		return ErrEmployeePermissionInactive
	}

	// updated_at forme la version optimiste. Zéro ligne signifie qu'un autre
	// acteur a modifié l'association après la version présentée par le client.
	command, err := tx.Exec(ctx, `UPDATE company_employee_permissions
SET active=$3,updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE company_id=$1 AND employee_user_id=$2 AND updated_at=$4 AND active<>$3;`, companyID, employeeID, active, expected)
	if err != nil {
		return errors.New("companies: update employee permission failed")
	}
	if command.RowsAffected() != 1 {
		return ErrEmployeePermissionStale
	}
	if err = tx.Commit(ctx); err != nil {
		return errors.New("companies: commit employee permission transition failed")
	}
	return nil
}
