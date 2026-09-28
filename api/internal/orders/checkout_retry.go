package orders

import (
	"context"
	"errors"
	"time"
)

const maximumOrderNumberAttempts = 3

// idempotencyOwner contient seulement l'espace commercial nécessaire au hash
// et au lookup. Il ne porte aucune autorisation de créer une nouvelle Order.
type idempotencyOwner struct {
	CustomerUserID int64
	CompanyID      *int64
}

type checkoutRetryStore interface {
	checkoutCustomerResolver
	FindByIdempotencyKey(context.Context, int64, string, [32]byte) (IdempotencyResult, error)
	GetOrderDetail(context.Context, int64) (OrderDetail, error)
}

// checkoutCreationStore réunit uniquement les opérations nécessaires au
// pipeline de création. TransactionStore satisfait cette interface sans
// exposer un pool ou permettre de sortir de la transaction courante.
type checkoutCreationStore interface {
	checkoutRetryStore
	CheckoutPricingStore
	LoadCompanyShopDay(context.Context, time.Time) (CompanyShopDay, error)
	LoadDeliveryConfiguration(context.Context, time.Time) (DeliveryConfiguration, error)
	InsertOrder(context.Context, CreateOrderRecord) (Order, error)
	InsertOrderItems(context.Context, int64, []CreateOrderItemRecord) ([]OrderItem, error)
	InsertCreatedEvent(context.Context, int64, int64) (OrderEvent, error)
}

// checkoutTransactionRunner adapte Transactor tout en permettant aux tests de
// fournir des transactions distinctes sans imiter toute l'interface pgx.Tx.
type checkoutTransactionRunner interface {
	WithinTransaction(context.Context, func(checkoutRetryStore, checkoutCreationStore) error) error
}

type checkoutTransactorAdapter struct{ transactor Transactor }

func (adapter checkoutTransactorAdapter) WithinTransaction(
	ctx context.Context,
	fn func(checkoutRetryStore, checkoutCreationStore) error,
) error {
	return adapter.transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		return fn(store, store)
	})
}

type checkoutOrderNumberGenerator interface {
	Generate(time.Time) (string, error)
}

// checkoutAttemptFunc isole la création complète (accès Shop, pricing,
// livraison et persistance) de l'orchestration des retries.
type checkoutAttemptFunc func(
	context.Context,
	checkoutCreationStore,
	ResolvedCustomer,
	[32]byte,
	time.Time,
	func() (string, error),
) (OrderDetail, error)

type checkoutAttemptCoordinator struct {
	transactions checkoutTransactionRunner
	numbers      checkoutOrderNumberGenerator
	now          func() time.Time
}

// coordinate capture un instant logique unique puis ouvre une nouvelle
// transaction complète pour chaque collision de numéro de commande. Une
// transaction rend une tentative atomique ; l'idempotence reconnaît une même
// opération à travers plusieurs requêtes et plusieurs transactions.
func (coordinator *checkoutAttemptCoordinator) coordinate(
	ctx context.Context,
	identity CheckoutIdentity,
	request ParsedCheckoutRequest,
	create checkoutAttemptFunc,
) (OrderDetail, error) {
	logicalNow := coordinator.now()
	for attempt := 0; attempt < maximumOrderNumberAttempts; attempt++ {
		var detail OrderDetail
		err := coordinator.transactions.WithinTransaction(ctx, func(store checkoutRetryStore, creationStore checkoutCreationStore) error {
			var err error
			detail, err = coordinator.attempt(ctx, store, creationStore, identity, request, logicalNow, create)
			return err
		})
		switch {
		case err == nil:
			return detail, nil
		case errors.Is(err, ErrIdempotencyKeyConflict):
			return coordinator.reconcile(ctx, identity, request)
		case errors.Is(err, ErrOrderNumberConflict):
			continue
		default:
			return OrderDetail{}, err
		}
	}
	return OrderDetail{}, ErrOrderNumberRetriesExhausted
}

func (coordinator *checkoutAttemptCoordinator) attempt(
	ctx context.Context,
	store checkoutRetryStore,
	creationStore checkoutCreationStore,
	identity CheckoutIdentity,
	request ParsedCheckoutRequest,
	logicalNow time.Time,
	create checkoutAttemptFunc,
) (OrderDetail, error) {
	owner, requestHash, result, err := lookupCheckoutIdempotency(ctx, store, identity, request)
	if err != nil {
		return OrderDetail{}, err
	}
	switch result := result.(type) {
	case IdempotencyMatch:
		// Un replay restitue l'Order déjà créée avant de revalider les états
		// métier actuels : il ne tente pas une nouvelle opération commerciale.
		return store.GetOrderDetail(ctx, result.Order.ID)
	case IdempotencyMismatch:
		// Une clé déjà liée à un autre hash ne peut pas être recyclée pour une
		// demande différente dans le même espace propriétaire.
		return OrderDetail{}, ErrIdempotencyConflict
	case IdempotencyAbsent:
		customer, err := resolveCheckoutCustomer(ctx, store, identity, request)
		if err != nil {
			return OrderDetail{}, err
		}
		if !idempotencyOwnerMatchesCustomer(owner, customer) {
			return OrderDetail{}, errInconsistentIdempotencyOwner
		}
		generateOrderNumber := func() (string, error) {
			return coordinator.numbers.Generate(logicalNow)
		}
		return create(ctx, creationStore, customer, requestHash, logicalNow, generateOrderNumber)
	default:
		return OrderDetail{}, errUnexpectedIdempotencyResult
	}
}

// reconcile s'exécute uniquement après le rollback de la transaction ayant
// perdu la course sur l'unicité Idempotency-Key. PostgreSQL ayant rejeté une
// écriture, la gagnante doit être relue dans une nouvelle transaction. Cette
// relecture retourne son résultat si le hash correspond, sinon un conflit ;
// elle ne réautorise jamais une nouvelle création.
func (coordinator *checkoutAttemptCoordinator) reconcile(
	ctx context.Context,
	identity CheckoutIdentity,
	request ParsedCheckoutRequest,
) (OrderDetail, error) {
	var detail OrderDetail
	err := coordinator.transactions.WithinTransaction(ctx, func(store checkoutRetryStore, _ checkoutCreationStore) error {
		_, _, result, err := lookupCheckoutIdempotency(ctx, store, identity, request)
		if err != nil {
			return err
		}
		switch result := result.(type) {
		case IdempotencyMatch:
			detail, err = store.GetOrderDetail(ctx, result.Order.ID)
			return err
		case IdempotencyMismatch:
			return ErrIdempotencyConflict
		case IdempotencyAbsent:
			return ErrIdempotencyReconciliationFailed
		default:
			return errUnexpectedIdempotencyResult
		}
	})
	return detail, err
}

func lookupCheckoutIdempotency(
	ctx context.Context,
	store checkoutRetryStore,
	identity CheckoutIdentity,
	request ParsedCheckoutRequest,
) (idempotencyOwner, [32]byte, IdempotencyResult, error) {
	owner, err := resolveIdempotencyOwner(ctx, store, identity, request)
	if err != nil {
		return idempotencyOwner{}, [32]byte{}, nil, err
	}
	requestHash, err := CanonicalCheckoutHash(owner.CompanyID, checkoutItemIdentities(request.Items))
	if err != nil {
		return idempotencyOwner{}, [32]byte{}, nil, err
	}
	result, err := store.FindByIdempotencyKey(ctx, owner.CustomerUserID, request.IdempotencyKey, requestHash)
	return owner, requestHash, result, err
}

// resolveIdempotencyOwner vérifie les relations structurelles sans examiner les
// indicateurs Active. Un résultat valide suffit au lookup, jamais à la création.
func resolveIdempotencyOwner(
	ctx context.Context,
	resolver checkoutCustomerResolver,
	identity CheckoutIdentity,
	request ParsedCheckoutRequest,
) (idempotencyOwner, error) {
	if err := ValidateCheckoutIdentity(identity); err != nil {
		return idempotencyOwner{}, err
	}
	switch {
	case identity.Role == "USER" && identity.CustomerType == "INDIVIDUAL":
		if request.CompanyID != nil {
			return idempotencyOwner{}, ErrInvalidCheckoutCompany
		}
		return idempotencyOwner{CustomerUserID: identity.UserID}, nil
	case identity.Role == "USER" && identity.CustomerType == "COMPANY":
		if request.CompanyID != nil {
			return idempotencyOwner{}, ErrInvalidCheckoutCompany
		}
		resolution, err := resolver.ResolveMainAccountCompany(ctx, identity.UserID)
		if err != nil {
			return idempotencyOwner{}, err
		}
		if resolution.Company.MainAccountUserID != identity.UserID || resolution.MainAccount.ID != identity.UserID {
			return idempotencyOwner{}, errInconsistentCompanyMainAccount
		}
		if resolution.MainAccount.Role != "USER" || resolution.MainAccount.CustomerType != "COMPANY" {
			return idempotencyOwner{}, ErrInvalidCustomerRole
		}
		companyID := resolution.Company.ID
		return idempotencyOwner{CustomerUserID: identity.UserID, CompanyID: &companyID}, nil
	case identity.Role == "EMPLOYEE":
		if request.CompanyID == nil || *request.CompanyID <= 0 {
			return idempotencyOwner{}, ErrInvalidCheckoutCompany
		}
		resolution, err := resolver.ResolveEmployeeCompany(ctx, identity.UserID, *request.CompanyID)
		if err != nil {
			return idempotencyOwner{}, err
		}
		if resolution.Employee.ID != identity.UserID || resolution.Employee.Role != "EMPLOYEE" ||
			resolution.Company.ID != *request.CompanyID ||
			resolution.Permission.EmployeeID != identity.UserID || resolution.Permission.CompanyID != *request.CompanyID {
			return idempotencyOwner{}, errInconsistentCheckoutCustomer
		}
		if resolution.MainAccount.ID != resolution.Company.MainAccountUserID ||
			resolution.MainAccount.Role != "USER" || resolution.MainAccount.CustomerType != "COMPANY" {
			return idempotencyOwner{}, errInconsistentCompanyMainAccount
		}
		companyID := resolution.Company.ID
		return idempotencyOwner{CustomerUserID: resolution.Company.MainAccountUserID, CompanyID: &companyID}, nil
	default:
		return idempotencyOwner{}, ErrInvalidCustomerRole
	}
}

func checkoutItemIdentities(items []ParsedCheckoutItem) []CheckoutItemIdentity {
	identities := make([]CheckoutItemIdentity, len(items))
	for index, item := range items {
		identities[index] = CheckoutItemIdentity{ProductID: item.ProductID, Quantity: item.Quantity}
	}
	return identities
}

func idempotencyOwnerMatchesCustomer(owner idempotencyOwner, customer ResolvedCustomer) bool {
	if owner.CustomerUserID != customer.CustomerUserID {
		return false
	}
	if owner.CompanyID == nil || customer.CompanyID == nil {
		return owner.CompanyID == nil && customer.CompanyID == nil
	}
	return *owner.CompanyID == *customer.CompanyID
}

var (
	errInconsistentIdempotencyOwner = errors.New("inconsistent idempotency owner")
	errUnexpectedIdempotencyResult  = errors.New("unexpected idempotency result")
)
