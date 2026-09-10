package companies

import (
	"context"
	"errors"
)

const listAccessibleEmployeeCompaniesSQL = `SELECT DISTINCT
    company.id,
    company.company_name
FROM company_employee_permissions AS permission
JOIN users AS employee
  ON employee.id = permission.employee_user_id
JOIN companies AS company
  ON company.id = permission.company_id
JOIN users AS main_account
  ON main_account.id = company.main_account_user_id
WHERE permission.employee_user_id = $1
  AND employee.role = 'EMPLOYEE'
  AND employee.customer_type = 'INDIVIDUAL'
  AND employee.active = TRUE
  AND permission.active = TRUE
  AND company.active = TRUE
  AND main_account.role = 'USER'
  AND main_account.customer_type = 'COMPANY'
  AND main_account.active = TRUE
ORDER BY company.company_name, company.id;`

// ListAccessibleEmployeeCompanies applique les mêmes préconditions persistantes
// que la création d'une commande Employee. La réponse ne constitue toutefois
// pas une autorisation durable : chaque opération future devra les relire.
func (repository *Repository) ListAccessibleEmployeeCompanies(
	ctx context.Context,
	employeeID int64,
) ([]EmployeeCompany, error) {
	rows, err := repository.db.Query(ctx, listAccessibleEmployeeCompaniesSQL, employeeID)
	if err != nil {
		return nil, errors.New("companies: query accessible employee companies failed")
	}
	defer rows.Close()
	items := []EmployeeCompany{}
	for rows.Next() {
		var item EmployeeCompany
		if err = rows.Scan(&item.CompanyID, &item.Name); err != nil {
			return nil, errors.New("companies: scan accessible employee company failed")
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, errors.New("companies: read accessible employee companies failed")
	}
	return items, nil
}
