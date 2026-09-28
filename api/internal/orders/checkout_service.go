package orders

import (
	"context"
	"time"

	"foodshop/api/internal/schedule"
)

// CheckoutOrderNumberGenerator permet au Service d'utiliser le générateur
// cryptographique réel tout en contrôlant ses résultats dans les tests.
type CheckoutOrderNumberGenerator interface {
	Generate(time.Time) (string, error)
}

// CheckoutService assemble les règles validées sans conserver d'état entre
// deux appels. Le coordinator possède l'unique boucle de retry.
type CheckoutService struct {
	coordinator *checkoutAttemptCoordinator
}

func NewCheckoutService(transactions Transactor, numbers CheckoutOrderNumberGenerator) *CheckoutService {
	return newCheckoutService(checkoutTransactorAdapter{transactor: transactions}, numbers, time.Now)
}

// NewCheckoutServiceWithClock conserve la même frontière de production tout en
// permettant aux tests d'intégration de fixer l'unique instant logique d'une
// requête sans modifier l'horloge système.
func NewCheckoutServiceWithClock(
	transactions Transactor,
	numbers CheckoutOrderNumberGenerator,
	now func() time.Time,
) *CheckoutService {
	return newCheckoutService(checkoutTransactorAdapter{transactor: transactions}, numbers, now)
}

func newCheckoutService(
	transactions checkoutTransactionRunner,
	numbers CheckoutOrderNumberGenerator,
	now func() time.Time,
) *CheckoutService {
	return &CheckoutService{coordinator: &checkoutAttemptCoordinator{
		transactions: transactions,
		numbers:      numbers,
		now:          now,
	}}
}

// Checkout valide toutes les données contrôlées par l'appelant avant d'ouvrir
// une transaction. Le callback ne s'exécute que pour un lookup idempotent Absent.
func (service *CheckoutService) Checkout(
	ctx context.Context,
	identity CheckoutIdentity,
	request CheckoutRequest,
) (OrderDetail, error) {
	if err := ValidateCheckoutIdentity(identity); err != nil {
		return OrderDetail{}, err
	}
	parsed, err := ValidateCheckoutRequest(request)
	if err != nil {
		return OrderDetail{}, err
	}
	return service.coordinator.coordinate(ctx, identity, parsed,
		func(
			ctx context.Context,
			store checkoutCreationStore,
			customer ResolvedCustomer,
			requestHash [32]byte,
			logicalNow time.Time,
			generateOrderNumber func() (string, error),
		) (OrderDetail, error) {
			return createCheckoutOrder(ctx, store, identity, parsed, customer, requestHash, logicalNow, generateOrderNumber)
		})
}

func createCheckoutOrder(
	ctx context.Context,
	store checkoutCreationStore,
	identity CheckoutIdentity,
	request ParsedCheckoutRequest,
	customer ResolvedCustomer,
	requestHash [32]byte,
	logicalNow time.Time,
	generateOrderNumber func() (string, error),
) (OrderDetail, error) {
	// Pour une nouvelle opération seulement, le serveur recharge les faits qu'il
	// maîtrise : accès, prix, TVA, promotions, stock, mode de paiement, livraison
	// et identité commerciale. Le client ne fournit que le contexte et les Items.
	if err := ensureCompanyShopOpen(ctx, store, identity, customer, logicalNow); err != nil {
		return OrderDetail{}, err
	}
	priced, err := PriceCheckout(ctx, store, request, customer, logicalNow)
	if err != nil {
		return OrderDetail{}, err
	}
	// Le stock est ici verrouillé et vérifié, mais ni réservé ni décrémenté. Une
	// validation Admin ultérieure le reverrouille et le revalide avant débit.

	plannedDeliveryDate, err := checkoutDeliveryDate(ctx, store, customer, logicalNow)
	if err != nil {
		return OrderDetail{}, err
	}
	orderNumber, err := generateOrderNumber()
	if err != nil {
		return OrderDetail{}, err
	}
	// Customer, Company, adresse, produits, quantités, prix et TVA sont copiés
	// dans l'Order et ses Items : les changements futurs des données courantes ne
	// doivent pas reconstruire l'historique de cette commande.
	record := CreateOrderRecord{
		OrderNumber: orderNumber, Customer: customer,
		Status: OrderStatusPending, PaymentStatus: PaymentStatusPending,
		PlannedDeliveryDate: plannedDeliveryDate,
		IdempotencyKey:      request.IdempotencyKey, IdempotencyRequestHash: requestHash,
		TotalHTExact: priced.Totals.TotalHTExact, TotalHT: priced.Totals.TotalHTCents,
		TotalVAT: priced.Totals.TotalVATCents, CashRounding: priced.Totals.CashRoundingCents,
		TotalTTC: priced.Totals.TotalTTCCents, TTCRoundingPolicy: priced.Totals.TTCRoundingPolicy,
	}
	order, err := store.InsertOrder(ctx, record)
	if err != nil {
		return OrderDetail{}, err
	}
	if _, err := store.InsertOrderItems(ctx, order.ID, checkoutItemRecords(priced.Items)); err != nil {
		return OrderDetail{}, err
	}
	// L'événement CREATED appartient à la même transaction que l'Order et ses
	// Items ; le détail relu ensuite décrit exactement l'état destiné au commit.
	if _, err := store.InsertCreatedEvent(ctx, order.ID, customer.CreatedByUserID); err != nil {
		return OrderDetail{}, err
	}
	return store.GetOrderDetail(ctx, order.ID)
}

// ensureCompanyShopOpen intervient seulement pour le compte principal Company,
// après le lookup idempotent et la résolution complète des états User et
// Company, mais avant le pricing et toute écriture de commande. L'Employee
// autorisé conserve son contexte Company sans être soumis aux horaires.
func ensureCompanyShopOpen(
	ctx context.Context,
	store checkoutCreationStore,
	identity CheckoutIdentity,
	customer ResolvedCustomer,
	logicalNow time.Time,
) error {
	if customer.CompanyID == nil || identity.Role == "EMPLOYEE" {
		return nil
	}
	day, err := store.LoadCompanyShopDay(ctx, logicalNow)
	if err != nil {
		return err
	}
	open, err := IsCompanyShopOpenAt(logicalNow, day)
	if err != nil {
		return ErrInvalidDeliveryConfiguration
	}
	if !open {
		return ErrCompanyShopClosed
	}
	return nil
}

// IsCompanyShopOpenAt est l'unique primitive métier d'évaluation du planning
// effectif. Checkout, le statut Shop et le filtre Catalogue l'utilisent tous.
func IsCompanyShopOpenAt(logicalNow time.Time, day CompanyShopDay) (bool, error) {
	open, err := schedule.IsOpenAt(logicalNow, day.Timezone, day.Ranges)
	if err != nil {
		return false, ErrInvalidDeliveryConfiguration
	}
	return open, nil
}

func checkoutDeliveryDate(
	ctx context.Context,
	store checkoutCreationStore,
	customer ResolvedCustomer,
	logicalNow time.Time,
) (time.Time, error) {
	if customer.CompanyID == nil {
		return CalculateIndividualDeliveryDate(logicalNow)
	}
	configuration, err := store.LoadDeliveryConfiguration(ctx, logicalNow)
	if err != nil {
		return time.Time{}, err
	}
	return CalculateCompanyDeliveryDate(logicalNow, configuration)
}

func checkoutItemRecords(items []PricedCheckoutItem) []CreateOrderItemRecord {
	records := make([]CreateOrderItemRecord, len(items))
	for index, item := range items {
		records[index] = CreateOrderItemRecord{
			ProductID: item.ProductID, ProductReference: item.ProductReference,
			ProductName: item.ProductName, ProductDetail: copyOptionalString(item.ProductDetail),
			ProductOrigin: copyOptionalString(item.ProductOrigin), ProductUnit: item.ProductUnit,
			Quantity: item.Quantity, UnitPrice: item.UnitPrice, VATRate: item.VATRate,
			LineHTExact: item.LineHTExact, LineTotal: item.LineTotal,
			PricingModel: item.PricingModel, PackageWeightKG: copyOptionalString(item.PackageWeightKG),
		}
	}
	return records
}
