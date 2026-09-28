package companies

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const companyDetailColumns = `c.id,c.company_name,c.email,c.phone,c.address,c.postal_code,c.locality,c.country,
c.active,c.created_at,c.updated_at,u.id,u.customer_number,u.email,u.first_name,u.last_name,u.phone,u.active`

const getCompanyByIDSQL = `SELECT ` + companyDetailColumns + `
FROM companies c JOIN users u ON u.id=c.main_account_user_id WHERE c.id=$1;`

const updateCompanySQL = `WITH changed AS (
    UPDATE companies SET company_name=$2,email=$3,phone=$4,address=$5,postal_code=$6,locality=$7,country=$8,
        updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
    WHERE id=$1 AND updated_at=$9
	RETURNING id,company_name,email,phone,address,postal_code,locality,country,active,created_at,updated_at,main_account_user_id
)
SELECT ` + companyDetailColumns + `
FROM changed c JOIN users u ON u.id=c.main_account_user_id;`

func (r *Repository) GetCompanyByID(ctx context.Context, id int64) (CreatedCompany, error) {
	return scanCompanyDetail(r.db.QueryRow(ctx, getCompanyByIDSQL, id))
}

func (r *Repository) UpdateCompany(ctx context.Context, id int64, params UpdateParams) (CreatedCompany, error) {
	// Cette mise à jour porte sur l'entité commerciale uniquement. La projection
	// rejoint ensuite le Main Account actuel pour reconstruire le détail imbriqué,
	// sans modifier son identité ni son état actif.
	company, err := scanCompanyDetail(r.db.QueryRow(ctx, updateCompanySQL,
		id, params.Name, params.Email, params.Phone, params.Address, params.PostalCode,
		params.Locality, params.Country, params.ExpectedUpdatedAt,
	))
	if err == nil {
		return company, nil
	}
	if errors.Is(err, ErrCompanyNotFound) {
		var exists bool
		if lookupErr := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM companies WHERE id=$1);`, id).Scan(&exists); lookupErr != nil {
			return CreatedCompany{}, fmt.Errorf("companies: update existence failed")
		}
		if exists {
			return CreatedCompany{}, ErrCompanyStale
		}
		return CreatedCompany{}, ErrCompanyNotFound
	}
	return CreatedCompany{}, fmt.Errorf("companies: update failed")
}

func scanCompanyDetail(row pgx.Row) (CreatedCompany, error) {
	var company CreatedCompany
	err := row.Scan(
		&company.ID, &company.Name, &company.Email, &company.Phone, &company.Address,
		&company.PostalCode, &company.Locality, &company.Country, &company.Active,
		&company.CreatedAt, &company.UpdatedAt, &company.MainAccount.ID,
		&company.MainAccount.CustomerNumber, &company.MainAccount.Email,
		&company.MainAccount.FirstName, &company.MainAccount.LastName,
		&company.MainAccount.Phone, &company.MainAccount.Active,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreatedCompany{}, ErrCompanyNotFound
	}
	if err != nil {
		return CreatedCompany{}, fmt.Errorf("companies: detail failed")
	}
	return company, nil
}
