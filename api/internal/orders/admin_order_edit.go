package orders

import (
	"context"
	"time"

	"foodshop/api/internal/catalogaudience"
)

// AdminOrderEditor est le contrat minimal de la frontière HTTP.
type AdminOrderEditor interface {
	AddOrderItem(context.Context, int64, int64, int64, string, time.Time) (OrderDetail, error)
	UpdateOrderItem(context.Context, int64, int64, int64, string, time.Time) (OrderDetail, error)
	RemoveOrderItem(context.Context, int64, int64, int64, time.Time) (OrderDetail, error)
}

type AdminOrderEditService struct {
	transactions Transactor
	now          func() time.Time
}

func NewAdminOrderEditService(transactions Transactor) *AdminOrderEditService {
	return &AdminOrderEditService{transactions: transactions, now: time.Now}
}

// AddOrderItem ne fait pas confiance à une projection de recherche Admin : la
// transaction recharge Product, audience, promotion et Stock, puis recalcule
// aussi les snapshots et totaux des lignes actives déjà présentes.
func (service *AdminOrderEditService) AddOrderItem(ctx context.Context, actorID, orderID, productID int64, quantityText string, expected time.Time) (OrderDetail, error) {
	quantity, err := ParseQuantity(quantityText)
	if err != nil || actorID <= 0 || orderID <= 0 || productID <= 0 || expected.IsZero() {
		if err != nil {
			return OrderDetail{}, err
		}
		return OrderDetail{}, ErrMalformedOrder
	}
	return service.edit(ctx, actorID, orderID, expected, func(store *TransactionStore, audience catalogaudience.Audience, items []OrderItem, logicalNow time.Time) error {
		if len(items) >= maxCheckoutItems {
			return ErrTooManyItems
		}
		for _, item := range items {
			if item.ProductID != nil && *item.ProductID == productID {
				return ErrDuplicateOrderProduct
			}
		}
		productIDCopy := productID
		candidate := OrderItem{OrderID: orderID, ProductID: &productIDCopy, Quantity: quantity, PricingModel: LinePricingModelPackageV2}
		repriced, totals, err := repricePendingOrder(ctx, store, audience, append(items, candidate), logicalNow, false)
		if err != nil {
			return err
		}
		added := repriced[len(repriced)-1]
		if !added.Refresh {
			return ErrProductInactive
		}
		created, err := store.InsertOrderItems(ctx, orderID, []CreateOrderItemRecord{createOrderItemRecord(added.Priced)})
		if err != nil {
			return mapAdminOrderEditWriteError(err)
		}
		if len(created) != 1 {
			return ErrMalformedOrder
		}
		for _, line := range repriced[:len(repriced)-1] {
			if line.Refresh {
				if err := store.UpdateOrderItemSnapshot(ctx, orderID, line.Existing.ID, line.Priced); err != nil {
					return err
				}
			}
		}
		event, err := NewItemAddedEventInput(created[0].ID, productID, added.Priced.ProductReference, added.Priced.ProductName, quantity)
		if err != nil {
			return err
		}
		if _, err := store.InsertDetailedOrderEvent(ctx, orderID, actorID, event); err != nil {
			return err
		}
		return store.UpdatePendingOrderTotals(ctx, orderID, totals, logicalNow)
	})
}

func (service *AdminOrderEditService) UpdateOrderItem(ctx context.Context, actorID, orderID, itemID int64, quantityText string, expected time.Time) (OrderDetail, error) {
	quantity, err := ParseQuantity(quantityText)
	if err != nil || actorID <= 0 || orderID <= 0 || itemID <= 0 || expected.IsZero() {
		if err != nil {
			return OrderDetail{}, err
		}
		return OrderDetail{}, ErrMalformedOrder
	}
	return service.edit(ctx, actorID, orderID, expected, func(store *TransactionStore, audience catalogaudience.Audience, items []OrderItem, logicalNow time.Time) error {
		index := orderItemIndex(items, itemID)
		if index < 0 {
			return ErrOrderItemNotFound
		}
		before := items[index]
		if before.ProductID == nil {
			return ErrProductInactive
		}
		if before.Quantity.milliUnits == quantity.milliUnits {
			return ErrInvalidQuantitySyntax
		}
		items[index].Quantity = quantity
		repriced, totals, err := repricePendingOrder(ctx, store, audience, items, logicalNow, false)
		if err != nil {
			return err
		}
		if !repriced[index].Refresh {
			return ErrProductInactive
		}
		for _, line := range repriced {
			if line.Refresh {
				if err := store.UpdateOrderItemSnapshot(ctx, orderID, line.Existing.ID, line.Priced); err != nil {
					return err
				}
			}
		}
		event, err := NewItemUpdatedEventInput(itemID, *before.ProductID, before.ProductReference, before.ProductName, before.Quantity, quantity)
		if err != nil {
			return err
		}
		if _, err := store.InsertDetailedOrderEvent(ctx, orderID, actorID, event); err != nil {
			return err
		}
		return store.UpdatePendingOrderTotals(ctx, orderID, totals, logicalNow)
	})
}

func (service *AdminOrderEditService) RemoveOrderItem(ctx context.Context, actorID, orderID, itemID int64, expected time.Time) (OrderDetail, error) {
	if actorID <= 0 || orderID <= 0 || itemID <= 0 || expected.IsZero() {
		return OrderDetail{}, ErrMalformedOrder
	}
	return service.edit(ctx, actorID, orderID, expected, func(store *TransactionStore, audience catalogaudience.Audience, items []OrderItem, logicalNow time.Time) error {
		index := orderItemIndex(items, itemID)
		if index < 0 {
			return ErrOrderItemNotFound
		}
		if len(items) <= 1 {
			return ErrLastOrderItem
		}
		removed := items[index]
		if removed.ProductID == nil {
			return ErrProductNotFound
		}
		remaining := append(append([]OrderItem(nil), items[:index]...), items[index+1:]...)
		repriced, totals, err := repricePendingOrder(ctx, store, audience, remaining, logicalNow, false)
		if err != nil {
			return err
		}
		event, err := NewItemRemovedEventInput(itemID, *removed.ProductID, removed.ProductReference, removed.ProductName, removed.Quantity)
		if err != nil {
			return err
		}
		if _, err := store.InsertDetailedOrderEvent(ctx, orderID, actorID, event); err != nil {
			return err
		}
		if err := store.DeleteOrderItem(ctx, orderID, itemID); err != nil {
			return err
		}
		for _, line := range repriced {
			if line.Refresh {
				if err := store.UpdateOrderItemSnapshot(ctx, orderID, line.Existing.ID, line.Priced); err != nil {
					return err
				}
			}
		}
		return store.UpdatePendingOrderTotals(ctx, orderID, totals, logicalNow)
	})
}

// edit est la frontière commune des mutations de lignes. Le verrou Order fige
// le statut PENDING et la version réellement observée par l'Admin avant de
// relire les lignes. Ces éditions vérifient le Stock courant sans le consommer ;
// le minimum et la consommation définitive restent à la validation.
func (service *AdminOrderEditService) edit(ctx context.Context, actorID, orderID int64, expected time.Time, mutation func(*TransactionStore, catalogaudience.Audience, []OrderItem, time.Time) error) (OrderDetail, error) {
	logicalNow := service.now().UTC()
	var detail OrderDetail
	err := service.transactions.WithinTransaction(ctx, func(store *TransactionStore) error {
		order, err := store.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status != OrderStatusPending {
			return ErrInvalidOrderTransition
		}
		if !order.UpdatedAt.Equal(expected) {
			return ErrStaleOrder
		}
		if !logicalNow.After(order.UpdatedAt) {
			logicalNow = order.UpdatedAt.Add(time.Microsecond)
		}
		items, err := store.GetOrderItems(ctx, orderID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return ErrMalformedOrder
		}
		if err := mutation(store, catalogaudience.ForOrder(order.CompanyID), items, logicalNow); err != nil {
			return err
		}
		detail, err = store.GetOrderDetail(ctx, orderID)
		return err
	})
	return detail, err
}

func orderItemIndex(items []OrderItem, itemID int64) int {
	for index := range items {
		if items[index].ID == itemID {
			return index
		}
	}
	return -1
}

func createOrderItemRecord(item PricedCheckoutItem) CreateOrderItemRecord {
	return CreateOrderItemRecord{ProductID: item.ProductID, ProductReference: item.ProductReference, ProductName: item.ProductName, ProductDetail: item.ProductDetail, ProductOrigin: item.ProductOrigin, ProductUnit: item.ProductUnit, Quantity: item.Quantity, UnitPrice: item.UnitPrice, VATRate: item.VATRate, LineHTExact: item.LineHTExact, LineTotal: item.LineTotal, PricingModel: item.PricingModel, PackageWeightKG: copyOptionalString(item.PackageWeightKG)}
}
