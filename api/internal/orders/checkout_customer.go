package orders

import (
	"context"
	"errors"
	"strings"
)

// checkoutCustomerResolver limite cette règle métier aux trois lectures
// transactionnelles déjà fournies par le Repository Orders.
type checkoutCustomerResolver interface {
	ResolveIndividual(context.Context, int64) (IndividualResolution, error)
	ResolveMainAccountCompany(context.Context, int64) (MainAccountCompanyResolution, error)
	ResolveEmployeeCompany(context.Context, int64, int64) (EmployeeCompanyResolution, error)
}

var errInconsistentCheckoutCustomer = errors.New("inconsistent checkout customer")

// resolveCheckoutCustomer utilise Identity pour choisir une première route,
// puis décide exclusivement à partir des faits persistants rechargés. Identity
// prouve qui est connecté ; elle n'autorise pas un Employee à agir pour une
// Company arbitraire, car cette association peut changer après le login.
func resolveCheckoutCustomer(
	ctx context.Context,
	resolver checkoutCustomerResolver,
	identity CheckoutIdentity,
	request ParsedCheckoutRequest,
) (ResolvedCustomer, error) {
	if err := ValidateCheckoutIdentity(identity); err != nil {
		return ResolvedCustomer{}, err
	}

	switch {
	case identity.Role == "USER" && identity.CustomerType == "INDIVIDUAL":
		if request.CompanyID != nil {
			return ResolvedCustomer{}, ErrInvalidCheckoutCompany
		}
		return resolveIndividualCustomer(ctx, resolver, identity.UserID)
	case identity.Role == "USER" && identity.CustomerType == "COMPANY":
		if request.CompanyID != nil {
			return ResolvedCustomer{}, ErrInvalidCheckoutCompany
		}
		return resolveMainAccountCustomer(ctx, resolver, identity.UserID)
	case identity.Role == "EMPLOYEE":
		if request.CompanyID == nil || *request.CompanyID <= 0 {
			return ResolvedCustomer{}, ErrInvalidCheckoutCompany
		}
		return resolveEmployeeCustomer(ctx, resolver, identity.UserID, *request.CompanyID)
	default:
		return ResolvedCustomer{}, ErrInvalidCustomerRole
	}
}

func resolveIndividualCustomer(
	ctx context.Context,
	resolver checkoutCustomerResolver,
	actorID int64,
) (ResolvedCustomer, error) {
	resolution, err := resolver.ResolveIndividual(ctx, actorID)
	if err != nil {
		return ResolvedCustomer{}, err
	}
	user := resolution.User
	if user.ID != actorID {
		return ResolvedCustomer{}, errInconsistentCheckoutCustomer
	}
	if user.Role != "USER" || user.CustomerType != "INDIVIDUAL" {
		return ResolvedCustomer{}, ErrInvalidCustomerRole
	}
	if !user.Active {
		return ResolvedCustomer{}, ErrCustomerInactive
	}
	if !hasText(user.FirstName) || !hasText(user.LastName) {
		return ResolvedCustomer{}, ErrIncompleteCustomerProfile
	}
	if !completeOptionalAddress(user.Address, user.PostalCode, user.Locality, user.Country) {
		return ResolvedCustomer{}, ErrIncompleteDeliveryAddress
	}

	name := user.FirstName + " " + user.LastName
	email := user.Email
	return ResolvedCustomer{
		CustomerUserID:     user.ID,
		CreatedByUserID:    user.ID,
		CustomerType:       OrderCustomerTypeIndividual,
		PaymentMode:        PaymentModeDelivery,
		CustomerNumber:     user.CustomerNumber,
		CustomerName:       &name,
		CustomerEmail:      &email,
		CustomerPhone:      user.Phone,
		DeliveryAddress:    *user.Address,
		DeliveryPostalCode: *user.PostalCode,
		DeliveryLocality:   *user.Locality,
		DeliveryCountry:    *user.Country,
	}, nil
}

func resolveMainAccountCustomer(
	ctx context.Context,
	resolver checkoutCustomerResolver,
	actorID int64,
) (ResolvedCustomer, error) {
	resolution, err := resolver.ResolveMainAccountCompany(ctx, actorID)
	if err != nil {
		return ResolvedCustomer{}, err
	}
	if resolution.MainAccount.ID != actorID || resolution.Company.MainAccountUserID != actorID {
		return ResolvedCustomer{}, errInconsistentCompanyMainAccount
	}
	return resolvedCompanyCustomer(resolution.Company, resolution.MainAccount, actorID)
}

func resolveEmployeeCustomer(
	ctx context.Context,
	resolver checkoutCustomerResolver,
	actorID int64,
	companyID int64,
) (ResolvedCustomer, error) {
	// La résolution transactionnelle relit et verrouille Employee, Company,
	// permission et compte principal. Ces faits PostgreSQL, et non le contexte de
	// session, sont l'autorité au moment sensible de créer la commande.
	resolution, err := resolver.ResolveEmployeeCompany(ctx, actorID, companyID)
	if err != nil {
		return ResolvedCustomer{}, err
	}
	if resolution.Employee.ID != actorID || resolution.Company.ID != companyID ||
		resolution.Permission.EmployeeID != actorID || resolution.Permission.CompanyID != companyID {
		return ResolvedCustomer{}, errInconsistentCheckoutCustomer
	}
	if resolution.MainAccount.ID != resolution.Company.MainAccountUserID {
		return ResolvedCustomer{}, errInconsistentCompanyMainAccount
	}
	if resolution.Employee.Role != "EMPLOYEE" {
		return ResolvedCustomer{}, ErrInvalidCustomerRole
	}
	if !resolution.Employee.Active {
		return ResolvedCustomer{}, ErrCustomerInactive
	}
	if !resolution.Permission.Active {
		return ResolvedCustomer{}, ErrEmployeePermissionInactive
	}
	return resolvedCompanyCustomer(resolution.Company, resolution.MainAccount, actorID)
}

func resolvedCompanyCustomer(
	company CompanyFacts,
	mainAccount CustomerUserFacts,
	actorID int64,
) (ResolvedCustomer, error) {
	if mainAccount.Role != "USER" || mainAccount.CustomerType != "COMPANY" {
		return ResolvedCustomer{}, ErrInvalidCustomerRole
	}
	if !mainAccount.Active {
		return ResolvedCustomer{}, ErrCustomerInactive
	}
	if !company.Active {
		return ResolvedCustomer{}, ErrCompanyInactive
	}
	if !completeAddress(company.Address, company.PostalCode, company.Locality, company.Country) {
		return ResolvedCustomer{}, ErrIncompleteDeliveryAddress
	}

	companyID := company.ID
	name := company.Name
	email := preferredText(company.Email, &mainAccount.Email)
	phone := preferredText(company.Phone, mainAccount.Phone)
	return ResolvedCustomer{
		CustomerUserID:     mainAccount.ID,
		CompanyID:          &companyID,
		CreatedByUserID:    actorID,
		CustomerType:       OrderCustomerTypeCompany,
		PaymentMode:        PaymentModeInvoice,
		CustomerNumber:     mainAccount.CustomerNumber,
		CustomerName:       &name,
		CustomerEmail:      email,
		CustomerPhone:      phone,
		DeliveryAddress:    company.Address,
		DeliveryPostalCode: company.PostalCode,
		DeliveryLocality:   company.Locality,
		DeliveryCountry:    company.Country,
	}, nil
}

func completeOptionalAddress(fields ...*string) bool {
	for _, field := range fields {
		if field == nil || !hasText(*field) {
			return false
		}
	}
	return true
}

func completeAddress(fields ...string) bool {
	for _, field := range fields {
		if !hasText(field) {
			return false
		}
	}
	return true
}

func preferredText(primary, fallback *string) *string {
	if primary != nil && hasText(*primary) {
		return primary
	}
	return fallback
}

func hasText(value string) bool { return strings.TrimSpace(value) != "" }
