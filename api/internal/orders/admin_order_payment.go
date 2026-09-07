package orders

import (
	"context"
	"time"
)

// AdminOrderPaymentMarker est la frontière minimale utilisée par le Handler.
type AdminOrderPaymentMarker interface {
	MarkOrderPaid(context.Context, int64, int64, time.Time) error
}

type AdminOrderPaymentService struct {
	transactions Transactor
	now          func() time.Time
}

func NewAdminOrderPaymentService(transactions Transactor) *AdminOrderPaymentService {
	return &AdminOrderPaymentService{transactions: transactions, now: time.Now}
}

// MarkOrderPaid conserve orders.payment_status comme autorité unique. Le verrou
// Order sérialise les confirmations concurrentes et toutes les écritures sont
// validées ou annulées ensemble par la transaction.
func (service *AdminOrderPaymentService) MarkOrderPaid(ctx context.Context, actorID, orderID int64, expectedUpdatedAt time.Time) error {
	if actorID <= 0 || orderID <= 0 || expectedUpdatedAt.IsZero() {
		return ErrMalformedOrder
	}
	logicalNow := service.now().UTC()
	return service.transactions.WithinTransaction(ctx, func(store *TransactionStore) error {
		order, err := store.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if !orderStatusAllowsPayment(order.Status) {
			return ErrPaymentOrderState
		}
		if order.PaymentStatus == PaymentStatusPaid {
			return ErrPaymentAlreadyRecorded
		}
		// OVERDUE ne possède encore aucun workflow FoodShop : cette étape ne crée
		// donc que la transition exacte PENDING vers PAID.
		if order.PaymentStatus != PaymentStatusPending {
			return ErrPaymentOrderState
		}
		if !order.UpdatedAt.Equal(expectedUpdatedAt) {
			return ErrStaleOrder
		}
		if err := store.RequireOrderInvoice(ctx, orderID); err != nil {
			return err
		}
		if !logicalNow.After(order.UpdatedAt) {
			logicalNow = order.UpdatedAt.Add(time.Microsecond)
		}
		if err := store.SetOrderPaid(ctx, orderID, logicalNow); err != nil {
			return err
		}
		_, err = store.InsertOrderEvent(ctx, orderID, OrderEventPaymentReceived, actorID)
		return err
	})
}

func orderStatusAllowsPayment(status OrderStatus) bool {
	switch status {
	case OrderStatusValidated, OrderStatusPreparation, OrderStatusDelivery, OrderStatusDelivered:
		return true
	default:
		return false
	}
}
