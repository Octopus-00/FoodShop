package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	RoleUser           = "USER"
	RoleEmployee       = "EMPLOYEE"
	RoleAdmin          = "ADMIN"
	CustomerIndividual = "INDIVIDUAL"
	CustomerCompany    = "COMPANY"
)

// Role décrit la capacité applicative du compte, tandis que CustomerType décrit
// le segment client. Ce sont deux axes distincts : les services de création
// valident leurs combinaisons autorisées au lieu de les déduire l'un de l'autre.
type AdminCompany struct {
	ID   int64
	Name string
}
type AdminUser struct {
	ID                                             int64
	Email, FirstName, LastName, CustomerType, Role string
	Active                                         bool
	Company                                        *AdminCompany
	CreatedAt, UpdatedAt                           time.Time
}
type AdminListInput struct {
	Page, Limit                int
	Search, Role, CustomerType string
	Active                     *bool
}
type AdminListResult struct {
	Items []AdminUser
	Total int64
}

type rowsDB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

const adminUsersWhere = `WHERE ($1='' OR u.email ILIKE '%'||$1||'%' ESCAPE '\' OR u.first_name ILIKE '%'||$1||'%' ESCAPE '\' OR u.last_name ILIKE '%'||$1||'%' ESCAPE '\' OR c.company_name ILIKE '%'||$1||'%' ESCAPE '\')
AND ($2='' OR u.role::text=$2) AND ($3='' OR u.customer_type::text=$3) AND ($4::boolean IS NULL OR u.active=$4)`
const countAdminUsersSQL = `SELECT COUNT(*) FROM users u LEFT JOIN companies c ON c.main_account_user_id=u.id ` + adminUsersWhere
const listAdminUsersSQL = `SELECT u.id,u.email,u.first_name,u.last_name,u.customer_type::text,u.role::text,u.active,c.id,c.company_name,u.created_at,u.updated_at
FROM users u LEFT JOIN companies c ON c.main_account_user_id=u.id ` + adminUsersWhere + ` ORDER BY u.created_at DESC,u.id DESC LIMIT $5 OFFSET $6`

func (r *Repository) ListAdmin(ctx context.Context, input AdminListInput) (AdminListResult, error) {
	db, ok := r.db.(rowsDB)
	if !ok {
		return AdminListResult{}, errors.New("users: admin query unsupported")
	}
	search := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(input.Search))
	var result AdminListResult
	if err := r.db.QueryRow(ctx, countAdminUsersSQL, search, input.Role, input.CustomerType, input.Active).Scan(&result.Total); err != nil {
		return result, fmt.Errorf("users: admin count: %w", technicalError{cause: err})
	}
	rows, err := db.Query(ctx, listAdminUsersSQL, search, input.Role, input.CustomerType, input.Active, input.Limit, (input.Page-1)*input.Limit)
	if err != nil {
		return result, fmt.Errorf("users: admin list: %w", technicalError{cause: err})
	}
	defer rows.Close()
	result.Items = []AdminUser{}
	for rows.Next() {
		var x AdminUser
		var companyID *int64
		var companyName *string
		if err := rows.Scan(&x.ID, &x.Email, &x.FirstName, &x.LastName, &x.CustomerType, &x.Role, &x.Active, &companyID, &companyName, &x.CreatedAt, &x.UpdatedAt); err != nil {
			return result, fmt.Errorf("users: admin scan: %w", technicalError{cause: err})
		}
		if companyID != nil && companyName != nil {
			x.Company = &AdminCompany{ID: *companyID, Name: *companyName}
		}
		result.Items = append(result.Items, x)
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("users: admin rows: %w", technicalError{cause: err})
	}
	return result, nil
}

func ValidateAdminList(input AdminListInput) (AdminListInput, error) {
	if input.Page == 0 {
		input.Page = 1
	}
	if input.Limit == 0 {
		input.Limit = 40
	}
	input.Role = strings.ToUpper(input.Role)
	input.CustomerType = strings.ToUpper(input.CustomerType)
	if input.Page < 1 || input.Limit < 1 || input.Limit > 100 || len([]rune(input.Search)) > 100 {
		return input, errors.New("invalid admin users query")
	}
	if input.Role != "" && input.Role != RoleUser && input.Role != RoleEmployee && input.Role != RoleAdmin {
		return input, errors.New("invalid admin users role")
	}
	if input.CustomerType != "" && input.CustomerType != CustomerIndividual && input.CustomerType != CustomerCompany {
		return input, errors.New("invalid admin users customer type")
	}
	return input, nil
}
