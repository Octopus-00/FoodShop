package orders

import (
	"context"
	"time"
)

func (store *TransactionStore) SetOrderDelivered(ctx context.Context, orderID int64, updatedAt time.Time) error {
	tag, err := store.db.Exec(ctx, `UPDATE orders
SET status='DELIVERED', updated_at=$2
WHERE id=$1 AND status='DELIVERY'`, orderID, updatedAt)
	if err != nil {
		return mapOrderWriteError("mark order delivered", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidOrderTransition
	}
	return nil
}

func (store *TransactionStore) InsertOrderEventAt(ctx context.Context, orderID int64, eventType OrderEventType, actorID int64, occurredAt time.Time) (OrderEvent, error) {
	var event OrderEvent
	var storedType string
	err := store.db.QueryRow(ctx, `INSERT INTO order_events (order_id,event_type,created_by_user_id,created_at)
VALUES ($1,$2,$3,$4)
RETURNING id,order_id,event_type::text,created_by_user_id,created_at`, orderID, eventType, actorID, occurredAt).
		Scan(&event.ID, &event.OrderID, &storedType, &event.CreatedByUserID, &event.CreatedAt)
	if err != nil {
		return OrderEvent{}, mapOrderWriteError("insert delivered order event", err)
	}
	event.EventType = OrderEventType(storedType)
	return event, nil
}
