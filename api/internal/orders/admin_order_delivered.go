package orders

import (
	"context"
	"time"
)

// AdminOrderDeliveredMarker est la frontière minimale utilisée par le Handler HTTP.
type AdminOrderDeliveredMarker interface {
	MarkOrderDelivered(context.Context, int64, int64, time.Time) error
}

type AdminOrderDeliveredService struct {
	transactions Transactor
	now          func() time.Time
}

func NewAdminOrderDeliveredService(transactions Transactor) *AdminOrderDeliveredService {
	return &AdminOrderDeliveredService{transactions: transactions, now: time.Now}
}

// MarkOrderDelivered effectue l'unique transition DELIVERY vers DELIVERED.
// Le verrou Order sérialise les mutations concurrentes et la transaction garantit
// que le changement de statut et son événement sont validés ensemble.
func (service *AdminOrderDeliveredService) MarkOrderDelivered(ctx context.Context, actorID, orderID int64, expectedUpdatedAt time.Time) error {
	if actorID <= 0 || orderID <= 0 || expectedUpdatedAt.IsZero() {
		return ErrMalformedOrder
	}
	logicalNow := service.now().UTC()
	return service.transactions.WithinTransaction(ctx, func(store *TransactionStore) error {
		order, err := store.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status != OrderStatusDelivery {
			return ErrInvalidOrderTransition
		}
		if !order.UpdatedAt.Equal(expectedUpdatedAt) {
			return ErrStaleOrder
		}
		if !logicalNow.After(order.UpdatedAt) {
			logicalNow = order.UpdatedAt.Add(time.Microsecond)
		}
		if err := store.SetOrderDelivered(ctx, orderID, logicalNow); err != nil {
			return err
		}
		_, err = store.InsertOrderEvent(ctx, orderID, OrderEventDelivered, actorID)
		return err
	})
}
