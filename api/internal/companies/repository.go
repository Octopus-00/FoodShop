package companies

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strings"
)

type DB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}
type Repository struct{ db DB }

func NewRepository(db DB) *Repository { return &Repository{db: db} }

const companyWhere = `WHERE ($1='' OR c.company_name ILIKE '%'||$1||'%' ESCAPE '\' OR u.email ILIKE '%'||$1||'%' ESCAPE '\' OR u.first_name ILIKE '%'||$1||'%' ESCAPE '\' OR u.last_name ILIKE '%'||$1||'%' ESCAPE '\') AND ($2::boolean IS NULL OR c.active=$2)`
const countSQL = `SELECT COUNT(*) FROM companies c JOIN users u ON u.id=c.main_account_user_id ` + companyWhere
const listSQL = `SELECT c.id,c.company_name,c.address,c.postal_code,c.locality,c.country,c.phone,c.email,c.active,c.created_at,c.updated_at,u.id,u.email,u.first_name,u.last_name,u.active,COALESCE(ep.employee_count,0)
FROM companies c JOIN users u ON u.id=c.main_account_user_id LEFT JOIN (SELECT company_id,COUNT(*) employee_count FROM company_employee_permissions GROUP BY company_id) ep ON ep.company_id=c.id ` + companyWhere + ` ORDER BY LOWER(c.company_name),c.id LIMIT $3 OFFSET $4`

func (r *Repository) List(ctx context.Context, input ListInput) (ListResult, error) {
	search := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(input.Search))
	var result ListResult
	if err := r.db.QueryRow(ctx, countSQL, search, input.Active).Scan(&result.Total); err != nil {
		return result, fmt.Errorf("companies: count failed: %w", err)
	}
	rows, err := r.db.Query(ctx, listSQL, search, input.Active, input.Limit, (input.Page-1)*input.Limit)
	if err != nil {
		return result, fmt.Errorf("companies: list failed: %w", err)
	}
	defer rows.Close()
	result.Items = []Company{}
	for rows.Next() {
		var x Company
		if err := rows.Scan(&x.ID, &x.Name, &x.Address, &x.PostalCode, &x.Locality, &x.Country, &x.Phone, &x.Email, &x.Active, &x.CreatedAt, &x.UpdatedAt, &x.MainAccount.ID, &x.MainAccount.Email, &x.MainAccount.FirstName, &x.MainAccount.LastName, &x.MainAccount.Active, &x.EmployeeCount); err != nil {
			return result, fmt.Errorf("companies: scan failed: %w", err)
		}
		result.Items = append(result.Items, x)
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("companies: rows failed: %w", err)
	}
	return result, nil
}
