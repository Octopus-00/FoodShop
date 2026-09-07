package companies

import "time"

type MainAccount struct {
	ID                         int64
	Email, FirstName, LastName string
	Active                     bool
}
type Company struct {
	ID                                           int64
	Name, Address, PostalCode, Locality, Country string
	Phone, Email                                 *string
	Active                                       bool
	MainAccount                                  MainAccount
	EmployeeCount                                int64
	CreatedAt, UpdatedAt                         time.Time
}
type ListInput struct {
	Page, Limit int
	Search      string
	Active      *bool
}
type ListResult struct {
	Items []Company
	Total int64
}
