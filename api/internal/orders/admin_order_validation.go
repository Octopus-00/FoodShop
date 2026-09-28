package orders

import (
	"context"
	"errors"
	"strconv"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/invoices"
)

// AdminOrderValidator est la frontière minimale appelée par le Handler HTTP.
type AdminOrderValidator interface {
	ValidateOrder(context.Context, int64, int64) error
}

type AdminOrderValidationService struct {
	transactions Transactor
	invoices     InvoiceIssuer
	now          func() time.Time
}

type InvoiceIssuer interface {
	Issue(context.Context, invoices.Executor, invoices.Source, time.Time) (invoices.Invoice, error)
}

type validationSettlementStore interface {
	SettleInvoiceCredits(context.Context, CreditSettlementInvoice, CreditSettlementOwner) (CreditSettlement, error)
	SetOrderValidated(context.Context, int64) error
	InsertOrderEvent(context.Context, int64, OrderEventType, int64) (OrderEvent, error)
	SetOrderPaid(context.Context, int64, time.Time) error
}

func NewAdminOrderValidationService(transactions Transactor, invoiceIssuer InvoiceIssuer) *AdminOrderValidationService {
	return &AdminOrderValidationService{transactions: transactions, invoices: invoiceIssuer, now: time.Now}
}

// ValidateOrder est la frontière qui engage opérationnellement une Order
// PENDING. Le verrou Order précède la relecture des lignes, le repricing strict
// et les verrous Product/Stock ; une seconde validation rencontre donc l'état
// déjà modifié au lieu de rejouer les effets. Aucun expected_updated_at n'est
// utilisé sur cette action.
func (service *AdminOrderValidationService) ValidateOrder(ctx context.Context, adminUserID, orderID int64) error {
	if adminUserID <= 0 || orderID <= 0 {
		return ErrMalformedOrder
	}
	logicalNow := service.now().UTC()
	return service.transactions.WithinTransaction(ctx, func(store *TransactionStore) error {
		order, err := store.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status != OrderStatusPending {
			return ErrInvalidOrderTransition
		}
		items, err := store.GetOrderItems(ctx, orderID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return ErrMalformedOrder
		}
		// La lecture historique utilise les snapshots, mais la validation d'une
		// Order encore PENDING revalorise strictement depuis Product, TVA,
		// promotions et Stock courants avant de remplacer ces snapshots.
		repriced, totals, err := repricePendingOrder(ctx, store, catalogaudience.ForOrder(order.CompanyID), items, logicalNow, true)
		if err != nil {
			return err
		}
		// Le minimum commercial s'applique uniquement aux Orders Individual ;
		// une Company n'a pas de minimum à cette frontière.
		if order.CompanyID == nil && !totals.TotalHTCents.AtLeastInt64(individualMinimumHTCents) {
			return ErrMinimumOrderAmount
		}
		for index, line := range repriced {
			if !line.Refresh {
				return ErrProductInactive
			}
			if err := store.UpdateOrderItemSnapshot(ctx, orderID, line.Existing.ID, line.Priced); err != nil {
				return err
			}
			items[index] = orderItemFromPriced(line.Existing, line.Priced)
		}
		if !logicalNow.After(order.UpdatedAt) {
			logicalNow = order.UpdatedAt.Add(time.Microsecond)
		}
		if err := store.UpdatePendingOrderTotals(ctx, orderID, totals, logicalNow); err != nil {
			return err
		}
		// Checkout et les éditions n'ont fait que vérifier la disponibilité. La
		// consommation réelle et chaque mouvement SALE commencent ici.
		for _, item := range items {
			if err := store.ConsumeStockForOrderItem(ctx, item, adminUserID); err != nil {
				return err
			}
		}
		if service.invoices == nil {
			return errors.New("invoice issuer missing")
		}
		// Stock, mouvements, Invoice, règlement par avoirs, événements et statut
		// partagent la transaction : tout échec restaure l'Order PENDING intacte.
		invoice, err := service.invoices.Issue(ctx, store.db, invoiceSource(order, items, totals), logicalNow)
		if err != nil {
			return err
		}
		invoiceID, err := strconv.ParseInt(invoice.ID, 10, 64)
		if err != nil || invoiceID <= 0 {
			return errors.New("invalid issued Invoice ID")
		}
		invoiceTotalTTC, err := ParseCents(invoice.TotalTTCCents)
		if err != nil {
			return errors.New("invalid issued Invoice TTC")
		}
		return settleAndValidateOrder(ctx, store, CreditSettlementInvoice{
			ID: invoiceID, TotalTTC: invoiceTotalTTC,
		}, creditSettlementOwnerForOrder(order), orderID, adminUserID, logicalNow)
	})
}

func settleAndValidateOrder(
	ctx context.Context,
	store validationSettlementStore,
	invoice CreditSettlementInvoice,
	owner CreditSettlementOwner,
	orderID, adminUserID int64,
	logicalNow time.Time,
) error {
	// L'Order devient VALIDATED avec son événement. Si les Credit Notes couvrent
	// entièrement la facture, la même transaction la marque aussi PAID et ajoute
	// l'événement de règlement ; sinon son paiement reste PENDING.
	settlement, err := store.SettleInvoiceCredits(ctx, invoice, owner)
	if err != nil {
		return err
	}
	if err := store.SetOrderValidated(ctx, orderID); err != nil {
		return err
	}
	if _, err = store.InsertOrderEvent(ctx, orderID, OrderEventValidated, adminUserID); err != nil {
		return err
	}
	if settlement.AmountDue.AtLeastInt64(1) {
		return nil
	}
	if err := store.SetOrderPaid(ctx, orderID, logicalNow); err != nil {
		return err
	}
	_, err = store.InsertOrderEvent(ctx, orderID, OrderEventPaymentSettledByCredit, adminUserID)
	return err
}

func creditSettlementOwnerForOrder(order Order) CreditSettlementOwner {
	if order.CompanyID != nil {
		return CreditSettlementOwner{CompanyID: order.CompanyID}
	}
	return CreditSettlementOwner{UserID: &order.CustomerUserID}
}

func invoiceSource(order Order, items []OrderItem, totals Totals) invoices.Source {
	result := invoices.Source{OrderID: strconv.FormatInt(order.ID, 10), OrderNumber: order.OrderNumber,
		CustomerNumber: order.CustomerNumber, CustomerName: order.CustomerName, CustomerEmail: order.CustomerEmail,
		CustomerPhone: order.CustomerPhone, BillingAddress: order.DeliveryAddress,
		BillingPostalCode: order.DeliveryPostalCode, BillingLocality: order.DeliveryLocality,
		BillingCountry: order.DeliveryCountry, PaymentMode: string(order.PaymentMode), PaymentStatus: string(order.PaymentStatus),
		CompanyOrder: order.CompanyID != nil,
		TotalHTCents: totals.TotalHTCents.PostgreSQLString(), TotalVATCents: totals.TotalVATCents.PostgreSQLString(),
		CashRoundingCents: totals.CashRoundingCents.PostgreSQLString(), TTCRoundingPolicy: string(totals.TTCRoundingPolicy),
		TotalTTCCents: totals.TotalTTCCents.PostgreSQLString(), Items: make([]invoices.SourceItem, 0, len(items)),
		VAT: make([]invoices.SourceVAT, 0, len(totals.VAT))}
	for _, item := range items {
		productID := ""
		if item.ProductID != nil {
			productID = strconv.FormatInt(*item.ProductID, 10)
		}
		result.Items = append(result.Items, invoices.SourceItem{ID: strconv.FormatInt(item.ID, 10), ProductID: productID,
			ProductReference: item.ProductReference, ProductName: item.ProductName, ProductDetail: item.ProductDetail,
			ProductOrigin: item.ProductOrigin, ProductUnit: item.ProductUnit, Quantity: item.Quantity.PostgreSQLString(),
			UnitPriceCents: strconv.FormatInt(int64(item.UnitPrice), 10), VATRate: item.VATRate.PostgreSQLString(),
			LineHTExactCents: item.LineHTExact.PostgreSQLString(), PricingModel: string(item.PricingModel),
			PackageWeightKG: item.PackageWeightKG})
	}
	for _, group := range totals.VAT {
		result.VAT = append(result.VAT, invoices.SourceVAT{Rate: group.Rate.PostgreSQLString(),
			TaxableBaseExactCents: group.TaxableBaseExact.PostgreSQLString(),
			TaxableBaseCents:      group.TaxableBaseCents.PostgreSQLString(), VATCents: group.VATCents.PostgreSQLString()})
	}
	return result
}

func orderItemFromPriced(existing OrderItem, priced PricedCheckoutItem) OrderItem {
	existing.ProductReference = priced.ProductReference
	existing.ProductName = priced.ProductName
	existing.ProductDetail = priced.ProductDetail
	existing.ProductOrigin = priced.ProductOrigin
	existing.ProductUnit = priced.ProductUnit
	existing.Quantity = priced.Quantity
	existing.UnitPrice = priced.UnitPrice
	existing.VATRate = priced.VATRate
	existing.LineHTExact = priced.LineHTExact
	existing.LineTotal = priced.LineTotal
	existing.PricingModel = priced.PricingModel
	existing.PackageWeightKG = copyOptionalString(priced.PackageWeightKG)
	return existing
}

func isAdminValidationConflict(err error) bool {
	return errors.Is(err, ErrInvalidOrderTransition) || errors.Is(err, ErrStockNotFound) ||
		errors.Is(err, ErrInsufficientStock) || errors.Is(err, ErrMalformedOrder)
}
