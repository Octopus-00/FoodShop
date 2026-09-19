package orders

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type checkoutCustomerResolverDouble struct {
	individual IndividualResolution
	company    MainAccountCompanyResolution
	employee   EmployeeCompanyResolution
	err        error
	calls      []string
}

func (resolver *checkoutCustomerResolverDouble) ResolveIndividual(_ context.Context, actorID int64) (IndividualResolution, error) {
	resolver.calls = append(resolver.calls, "individual")
	return resolver.individual, resolver.err
}

func (resolver *checkoutCustomerResolverDouble) ResolveMainAccountCompany(_ context.Context, actorID int64) (MainAccountCompanyResolution, error) {
	resolver.calls = append(resolver.calls, "company")
	return resolver.company, resolver.err
}

func (resolver *checkoutCustomerResolverDouble) ResolveEmployeeCompany(_ context.Context, actorID, companyID int64) (EmployeeCompanyResolution, error) {
	resolver.calls = append(resolver.calls, "employee")
	return resolver.employee, resolver.err
}

func TestResolveCheckoutCustomerRoutesOnlyExpectedRepositoryMethod(t *testing.T) {
	companyID := int64(21)
	for _, test := range []struct {
		name     string
		identity CheckoutIdentity
		company  *int64
		wantCall string
		wantErr  error
	}{
		{"individual", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, "individual", nil},
		{"company", CheckoutIdentity{UserID: 12, Role: "USER", CustomerType: "COMPANY"}, nil, "company", nil},
		{"employee", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &companyID, "employee", nil},
		{"admin", CheckoutIdentity{UserID: 1, Role: "ADMIN", CustomerType: "INDIVIDUAL"}, nil, "", ErrInvalidCustomerRole},
		{"unknown_role", CheckoutIdentity{UserID: 1, Role: "OTHER", CustomerType: "INDIVIDUAL"}, nil, "", ErrInvalidCustomerRole},
		{"unknown_customer_type", CheckoutIdentity{UserID: 1, Role: "USER", CustomerType: "OTHER"}, nil, "", ErrInvalidCustomerRole},
		{"individual_company", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, &companyID, "", ErrInvalidCheckoutCompany},
		{"main_company_company", CheckoutIdentity{UserID: 12, Role: "USER", CustomerType: "COMPANY"}, &companyID, "", ErrInvalidCheckoutCompany},
		{"employee_without_company", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, nil, "", ErrInvalidCheckoutCompany},
	} {
		t.Run(test.name, func(t *testing.T) {
			resolver := validCheckoutCustomerResolver()
			_, err := resolveCheckoutCustomer(context.Background(), resolver, test.identity, ParsedCheckoutRequest{CompanyID: test.company})
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.wantErr)
			}
			wantCalls := []string(nil)
			if test.wantCall != "" {
				wantCalls = []string{test.wantCall}
			}
			if !reflect.DeepEqual(resolver.calls, wantCalls) {
				t.Fatalf("méthodes appelées=%v, attendues=%v", resolver.calls, wantCalls)
			}
		})
	}
}

func TestResolveCheckoutIndividual(t *testing.T) {
	valid := validIndividualFacts()
	for _, test := range []struct {
		name   string
		change func(*CustomerUserFacts)
		want   error
	}{
		{"valid", nil, nil},
		{"inactive", func(user *CustomerUserFacts) { user.Active = false }, ErrCustomerInactive},
		{"wrong_role", func(user *CustomerUserFacts) { user.Role = "EMPLOYEE" }, ErrInvalidCustomerRole},
		{"wrong_type", func(user *CustomerUserFacts) { user.CustomerType = "COMPANY" }, ErrInvalidCustomerRole},
		{"wrong_id", func(user *CustomerUserFacts) { user.ID++ }, errInconsistentCheckoutCustomer},
		{"missing_first_name", func(user *CustomerUserFacts) { user.FirstName = "" }, ErrIncompleteCustomerProfile},
		{"blank_last_name", func(user *CustomerUserFacts) { user.LastName = "  " }, ErrIncompleteCustomerProfile},
		{"nil_address", func(user *CustomerUserFacts) { user.Address = nil }, ErrIncompleteDeliveryAddress},
		{"nil_postal", func(user *CustomerUserFacts) { user.PostalCode = nil }, ErrIncompleteDeliveryAddress},
		{"nil_locality", func(user *CustomerUserFacts) { user.Locality = nil }, ErrIncompleteDeliveryAddress},
		{"nil_country", func(user *CustomerUserFacts) { user.Country = nil }, ErrIncompleteDeliveryAddress},
		{"empty_address", func(user *CustomerUserFacts) { value := ""; user.Address = &value }, ErrIncompleteDeliveryAddress},
		{"blank_postal", func(user *CustomerUserFacts) { value := " \t"; user.PostalCode = &value }, ErrIncompleteDeliveryAddress},
	} {
		t.Run(test.name, func(t *testing.T) {
			user := valid
			if test.change != nil {
				test.change(&user)
			}
			resolver := &checkoutCustomerResolverDouble{individual: IndividualResolution{User: user}}
			got, err := resolveCheckoutCustomer(context.Background(), resolver,
				CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, ParsedCheckoutRequest{})
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
			if test.want == nil {
				assertIndividualResolvedCustomer(t, got, user)
			}
		})
	}

	user := valid
	user.CustomerNumber = nil
	user.Phone = nil
	resolver := &checkoutCustomerResolverDouble{individual: IndividualResolution{User: user}}
	got, err := resolveCheckoutCustomer(context.Background(), resolver,
		CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, ParsedCheckoutRequest{})
	if err != nil || got.CustomerNumber != nil || got.CustomerPhone != nil {
		t.Fatalf("snapshots facultatifs incorrects: %+v err=%v", got, err)
	}
}

func TestResolveCheckoutCompany(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*CompanyFacts, *CustomerUserFacts)
		want   error
	}{
		{"valid", nil, nil},
		{"company_inactive", func(company *CompanyFacts, _ *CustomerUserFacts) { company.Active = false }, ErrCompanyInactive},
		{"main_inactive", func(_ *CompanyFacts, main *CustomerUserFacts) { main.Active = false }, ErrCustomerInactive},
		{"main_wrong_role", func(_ *CompanyFacts, main *CustomerUserFacts) { main.Role = "EMPLOYEE" }, ErrInvalidCustomerRole},
		{"main_wrong_type", func(_ *CompanyFacts, main *CustomerUserFacts) { main.CustomerType = "INDIVIDUAL" }, ErrInvalidCustomerRole},
		{"main_wrong_id", func(_ *CompanyFacts, main *CustomerUserFacts) { main.ID++ }, errInconsistentCompanyMainAccount},
		{"relation_wrong_id", func(company *CompanyFacts, _ *CustomerUserFacts) { company.MainAccountUserID++ }, errInconsistentCompanyMainAccount},
		{"empty_address", func(company *CompanyFacts, _ *CustomerUserFacts) { company.Address = "" }, ErrIncompleteDeliveryAddress},
		{"blank_postal", func(company *CompanyFacts, _ *CustomerUserFacts) { company.PostalCode = "  " }, ErrIncompleteDeliveryAddress},
		{"empty_locality", func(company *CompanyFacts, _ *CustomerUserFacts) { company.Locality = "" }, ErrIncompleteDeliveryAddress},
		{"empty_country", func(company *CompanyFacts, _ *CustomerUserFacts) { company.Country = "" }, ErrIncompleteDeliveryAddress},
	} {
		t.Run(test.name, func(t *testing.T) {
			company, main := validCompanyFacts(), validMainAccountFacts()
			if test.change != nil {
				test.change(&company, &main)
			}
			resolver := &checkoutCustomerResolverDouble{company: MainAccountCompanyResolution{Company: company, MainAccount: main}}
			got, err := resolveCheckoutCustomer(context.Background(), resolver,
				CheckoutIdentity{UserID: 12, Role: "USER", CustomerType: "COMPANY"}, ParsedCheckoutRequest{})
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
			if test.want == nil {
				assertCompanyResolvedCustomer(t, got, company, main, 12)
			}
		})
	}
}

func TestResolveCheckoutCompanyContactFallbacks(t *testing.T) {
	for _, test := range []struct {
		name         string
		companyEmail *string
		companyPhone *string
		wantEmail    string
		wantPhone    string
	}{
		{"company", pointerString("company@example.invalid"), pointerString("+411"), "company@example.invalid", "+411"},
		{"null", nil, nil, "main@example.invalid", "+412"},
		{"empty", pointerString(""), pointerString(""), "main@example.invalid", "+412"},
		{"whitespace", pointerString(" \t"), pointerString("  "), "main@example.invalid", "+412"},
	} {
		t.Run(test.name, func(t *testing.T) {
			company, main := validCompanyFacts(), validMainAccountFacts()
			company.Email, company.Phone = test.companyEmail, test.companyPhone
			resolver := &checkoutCustomerResolverDouble{company: MainAccountCompanyResolution{Company: company, MainAccount: main}}
			got, err := resolveCheckoutCustomer(context.Background(), resolver,
				CheckoutIdentity{UserID: 12, Role: "USER", CustomerType: "COMPANY"}, ParsedCheckoutRequest{})
			if err != nil || got.CustomerEmail == nil || *got.CustomerEmail != test.wantEmail || got.CustomerPhone == nil || *got.CustomerPhone != test.wantPhone {
				t.Fatalf("fallback incorrect: %+v err=%v", got, err)
			}
		})
	}
}

func TestResolveCheckoutEmployee(t *testing.T) {
	companyID := int64(21)
	for _, test := range []struct {
		name   string
		change func(*EmployeeCompanyResolution)
		want   error
	}{
		{"valid", nil, nil},
		{"employee_inactive", func(r *EmployeeCompanyResolution) { r.Employee.Active = false }, ErrCustomerInactive},
		{"employee_wrong_role", func(r *EmployeeCompanyResolution) { r.Employee.Role = "USER" }, ErrInvalidCustomerRole},
		{"company_inactive", func(r *EmployeeCompanyResolution) { r.Company.Active = false }, ErrCompanyInactive},
		{"permission_inactive", func(r *EmployeeCompanyResolution) { r.Permission.Active = false }, ErrEmployeePermissionInactive},
		{"employee_wrong_id", func(r *EmployeeCompanyResolution) { r.Employee.ID++ }, errInconsistentCheckoutCustomer},
		{"company_wrong_id", func(r *EmployeeCompanyResolution) { r.Company.ID++ }, errInconsistentCheckoutCustomer},
		{"permission_employee_wrong", func(r *EmployeeCompanyResolution) { r.Permission.EmployeeID++ }, errInconsistentCheckoutCustomer},
		{"permission_company_wrong", func(r *EmployeeCompanyResolution) { r.Permission.CompanyID++ }, errInconsistentCheckoutCustomer},
		{"main_relation_wrong", func(r *EmployeeCompanyResolution) { r.MainAccount.ID++ }, errInconsistentCompanyMainAccount},
		{"main_inactive", func(r *EmployeeCompanyResolution) { r.MainAccount.Active = false }, ErrCustomerInactive},
		{"main_wrong_role", func(r *EmployeeCompanyResolution) { r.MainAccount.Role = "EMPLOYEE" }, ErrInvalidCustomerRole},
		{"main_wrong_type", func(r *EmployeeCompanyResolution) { r.MainAccount.CustomerType = "INDIVIDUAL" }, ErrInvalidCustomerRole},
	} {
		t.Run(test.name, func(t *testing.T) {
			resolution := validEmployeeResolution()
			if test.change != nil {
				test.change(&resolution)
			}
			resolver := &checkoutCustomerResolverDouble{employee: resolution}
			got, err := resolveCheckoutCustomer(context.Background(), resolver,
				CheckoutIdentity{UserID: 30, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, ParsedCheckoutRequest{CompanyID: &companyID})
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
			if test.want == nil {
				assertCompanyResolvedCustomer(t, got, resolution.Company, resolution.MainAccount, 30)
				if got.CustomerName == nil || *got.CustomerName == resolution.Employee.FirstName+" "+resolution.Employee.LastName || got.CreatedByUserID != resolution.Employee.ID {
					t.Fatalf("données Employee utilisées comme snapshots: %+v", got)
				}
			}
		})
	}

	private := errors.New("repository failure")
	resolver := validCheckoutCustomerResolver()
	resolver.err = private
	_, err := resolveCheckoutCustomer(context.Background(), resolver,
		CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, ParsedCheckoutRequest{CompanyID: &companyID})
	if !errors.Is(err, private) {
		t.Fatalf("erreur Repository non propagée: %v", err)
	}
}

func TestResolveCheckoutCustomerPropagatesRepositoryAbsence(t *testing.T) {
	companyID := int64(21)
	for _, test := range []struct {
		name     string
		identity CheckoutIdentity
		company  *int64
		want     error
	}{
		{"individual", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, ErrCustomerNotFound},
		{"company", CheckoutIdentity{UserID: 12, Role: "USER", CustomerType: "COMPANY"}, nil, ErrCompanyNotFound},
		{"employee_permission", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, ErrEmployeePermissionNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			resolver := validCheckoutCustomerResolver()
			resolver.err = test.want
			_, err := resolveCheckoutCustomer(context.Background(), resolver, test.identity, ParsedCheckoutRequest{CompanyID: test.company})
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
		})
	}
}

func validCheckoutCustomerResolver() *checkoutCustomerResolverDouble {
	return &checkoutCustomerResolverDouble{
		individual: IndividualResolution{User: validIndividualFacts()},
		company:    MainAccountCompanyResolution{Company: validCompanyFacts(), MainAccount: validMainAccountFacts()},
		employee:   validEmployeeResolution(),
	}
}

func validIndividualFacts() CustomerUserFacts {
	return CustomerUserFacts{
		ID: 11, CustomerNumber: pointerString("I-11"), FirstName: "Anne", LastName: "Martin",
		Email: "anne@example.invalid", Phone: pointerString("+410"), Address: pointerString(" Rue exacte 1 "),
		PostalCode: pointerString("1000"), Locality: pointerString("Lausanne"), Country: pointerString("CH"),
		CustomerType: "INDIVIDUAL", Role: "USER", Active: true,
	}
}

func validMainAccountFacts() CustomerUserFacts {
	return CustomerUserFacts{
		ID: 12, CustomerNumber: pointerString("C-12"), FirstName: "Main", LastName: "Account",
		Email: "main@example.invalid", Phone: pointerString("+412"), CustomerType: "COMPANY", Role: "USER", Active: true,
	}
}

func validCompanyFacts() CompanyFacts {
	return CompanyFacts{
		ID: 21, Name: "Entreprise SA", Address: " Rue société 2 ", PostalCode: "2000",
		Locality: "Neuchâtel", Country: "CH", Phone: pointerString("+411"),
		Email: pointerString("company@example.invalid"), Active: true, MainAccountUserID: 12,
	}
}

func validEmployeeResolution() EmployeeCompanyResolution {
	return EmployeeCompanyResolution{
		Employee: CustomerUserFacts{ID: 30, FirstName: "Private", LastName: "Employee", Role: "EMPLOYEE", Active: true},
		Company:  validCompanyFacts(), Permission: EmployeePermissionFacts{CompanyID: 21, EmployeeID: 30, Active: true},
		MainAccount: validMainAccountFacts(),
	}
}

func assertIndividualResolvedCustomer(t *testing.T, got ResolvedCustomer, user CustomerUserFacts) {
	t.Helper()
	if got.CustomerUserID != user.ID || got.CompanyID != nil || got.CreatedByUserID != user.ID || got.CustomerType != OrderCustomerTypeIndividual || got.PaymentMode != PaymentModeDelivery ||
		got.CustomerNumber != user.CustomerNumber || got.CustomerName == nil || *got.CustomerName != user.FirstName+" "+user.LastName ||
		got.CustomerEmail == nil || *got.CustomerEmail != user.Email || got.CustomerPhone != user.Phone ||
		got.DeliveryAddress != *user.Address || got.DeliveryPostalCode != *user.PostalCode ||
		got.DeliveryLocality != *user.Locality || got.DeliveryCountry != *user.Country {
		t.Fatalf("Individual résolu incorrect: %+v", got)
	}
}

func assertCompanyResolvedCustomer(t *testing.T, got ResolvedCustomer, company CompanyFacts, main CustomerUserFacts, actorID int64) {
	t.Helper()
	if got.CustomerUserID != main.ID || got.CompanyID == nil || *got.CompanyID != company.ID || got.CreatedByUserID != actorID ||
		got.CustomerType != OrderCustomerTypeCompany || got.PaymentMode != PaymentModeInvoice || got.CustomerName == nil || *got.CustomerName != company.Name ||
		got.CustomerNumber != main.CustomerNumber || got.DeliveryAddress != company.Address ||
		got.DeliveryPostalCode != company.PostalCode || got.DeliveryLocality != company.Locality || got.DeliveryCountry != company.Country {
		t.Fatalf("Company résolue incorrecte: %+v", got)
	}
}

func pointerString(value string) *string { return &value }
