package orders

import (
	"context"
	"time"
)

// AdminOrderPreparationStarter est la frontière minimale utilisée par le Handler HTTP.
type AdminOrderPreparationStarter interface {
	StartOrderPreparation(context.Context, int64, int64, time.Time) error
}

type AdminOrderPreparationService struct {
	transactions Transactor
	now          func() time.Time
}

func NewAdminOrderPreparationService(transactions Transactor) *AdminOrderPreparationService {
	return &AdminOrderPreparationService{transactions: transactions, now: time.Now}
}

// StartOrderPreparation effectue l'unique transition VALIDATED vers PREPARATION.
// Le verrou Order sérialise les mutations concurrentes et la transaction garantit
// que le changement de statut et son événement sont validés ensemble.
func (service *AdminOrderPreparationService) StartOrderPreparation(ctx context.Context, actorID, orderID int64, expectedUpdatedAt time.Time) error {
	if actorID <= 0 || orderID <= 0 || expectedUpdatedAt.IsZero() {
		return ErrMalformedOrder
	}
	logicalNow := service.now().UTC()
	return service.transactions.WithinTransaction(ctx, func(store *TransactionStore) error {
		order, err := store.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status != OrderStatusValidated {
			return ErrInvalidOrderTransition
		}
		if !order.UpdatedAt.Equal(expectedUpdatedAt) {
			return ErrStaleOrder
		}
		if !logicalNow.After(order.UpdatedAt) {
			logicalNow = order.UpdatedAt.Add(time.Microsecond)
		}
		if err := store.SetOrderPreparation(ctx, orderID, logicalNow); err != nil {
			return err
		}
		_, err = store.InsertOrderEvent(ctx, orderID, OrderEventPreparationStarted, actorID)
		return err
	})
}
