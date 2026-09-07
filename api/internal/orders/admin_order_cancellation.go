package orders

import (
	"context"
	"time"
)

// AdminOrderCanceller est la frontière minimale utilisée par le Handler HTTP.
type AdminOrderCanceller interface {
	CancelOrder(context.Context, int64, int64, time.Time) error
}

type AdminOrderCancellationService struct {
	transactions Transactor
	now          func() time.Time
}

func NewAdminOrderCancellationService(transactions Transactor) *AdminOrderCancellationService {
	return &AdminOrderCancellationService{transactions: transactions, now: time.Now}
}

// CancelOrder effectue l'unique transition PENDING/PENDING vers
// CANCELLED/PENDING. Aucun stock, mouvement, article, total ou document n'est
// modifié : le verrou Order sérialise la décision et l'événement associé.
func (service *AdminOrderCancellationService) CancelOrder(ctx context.Context, actorID, orderID int64, expectedUpdatedAt time.Time) error {
	if actorID <= 0 || orderID <= 0 || expectedUpdatedAt.IsZero() {
		return ErrMalformedOrder
	}
	logicalNow := service.now().UTC()
	return service.transactions.WithinTransaction(ctx, func(store *TransactionStore) error {
		order, err := store.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status == OrderStatusCancelled {
			return ErrOrderAlreadyCancelled
		}
		if order.Status != OrderStatusPending {
			return ErrInvalidOrderTransition
		}
		if order.PaymentStatus != PaymentStatusPending {
			return ErrCancellationPaymentState
		}
		if !order.UpdatedAt.Equal(expectedUpdatedAt) {
			return ErrStaleOrder
		}
		if !logicalNow.After(order.UpdatedAt) {
			logicalNow = order.UpdatedAt.Add(time.Microsecond)
		}
		if err := store.SetOrderCancelled(ctx, orderID, logicalNow); err != nil {
			return err
		}
		_, err = store.InsertOrderEvent(ctx, orderID, OrderEventCancelled, actorID)
		return err
	})
}
