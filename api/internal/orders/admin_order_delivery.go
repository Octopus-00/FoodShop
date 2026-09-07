package orders

import (
	"context"
	"time"
)

// AdminOrderDeliveryStarter est la frontière minimale utilisée par le Handler HTTP.
type AdminOrderDeliveryStarter interface {
	StartOrderDelivery(context.Context, int64, int64, time.Time) error
}

type AdminOrderDeliveryService struct {
	transactions Transactor
	now          func() time.Time
}

func NewAdminOrderDeliveryService(transactions Transactor) *AdminOrderDeliveryService {
	return &AdminOrderDeliveryService{transactions: transactions, now: time.Now}
}

// StartOrderDelivery effectue l'unique transition PREPARATION vers DELIVERY.
// Le verrou Order sérialise les mutations concurrentes et la transaction garantit
// que le changement de statut et son événement sont validés ensemble.
func (service *AdminOrderDeliveryService) StartOrderDelivery(ctx context.Context, actorID, orderID int64, expectedUpdatedAt time.Time) error {
	if actorID <= 0 || orderID <= 0 || expectedUpdatedAt.IsZero() {
		return ErrMalformedOrder
	}
	logicalNow := service.now().UTC()
	return service.transactions.WithinTransaction(ctx, func(store *TransactionStore) error {
		order, err := store.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status != OrderStatusPreparation {
			return ErrInvalidOrderTransition
		}
		if !order.UpdatedAt.Equal(expectedUpdatedAt) {
			return ErrStaleOrder
		}
		if !logicalNow.After(order.UpdatedAt) {
			logicalNow = order.UpdatedAt.Add(time.Microsecond)
		}
		if err := store.SetOrderDelivery(ctx, orderID, logicalNow); err != nil {
			return err
		}
		_, err = store.InsertOrderEvent(ctx, orderID, OrderEventDeliveryStarted, actorID)
		return err
	})
}
