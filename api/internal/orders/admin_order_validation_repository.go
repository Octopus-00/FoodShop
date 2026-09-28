package orders

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

const lockOrderSQL = `SELECT` + orderReturningColumns + `
FROM orders
WHERE id = $1
FOR UPDATE;`

func (store *TransactionStore) LockOrder(ctx context.Context, orderID int64) (Order, error) {
	order, err := scanOrder(store.db.QueryRow(ctx, lockOrderSQL, orderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrOrderNotFound
	}
	if err != nil {
		return Order{}, newOrderRepositoryFailure("lock order", err)
	}
	return order, nil
}

const consumeStockSQL = `WITH changed AS (
    UPDATE stocks
    SET quantity = quantity - $2::numeric,
        updated_at = NOW()
    WHERE product_id = $1
      AND quantity >= $2::numeric
    RETURNING quantity + $2::numeric AS quantity_before, quantity AS quantity_after
)
INSERT INTO stock_movements (
    product_id, movement_type, quantity, quantity_before, quantity_after,
    reason, created_by, product_reference, product_name, order_item_id
)
SELECT $1, 'SALE', $2::numeric, quantity_before, quantity_after,
       'Validation commande', $3, $4, $5, $6
FROM changed;`

// ConsumeStockForOrderItem lie le débit conditionnel et son mouvement SALE dans
// une seule instruction. Une quantité devenue insuffisante n'écrit donc ni
// nouveau solde ni historique partiel.
func (store *TransactionStore) ConsumeStockForOrderItem(ctx context.Context, item OrderItem, actorID int64) error {
	if item.ProductID == nil {
		return ErrMalformedOrder
	}
	tag, err := store.db.Exec(ctx, consumeStockSQL, *item.ProductID, item.Quantity.PostgreSQLString(), actorID, item.ProductReference, item.ProductName, item.ID)
	if err != nil {
		return mapOrderWriteError("consume stock", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInsufficientStock
	}
	return nil
}

const setOrderValidatedSQL = `UPDATE orders
SET status = 'VALIDATED', updated_at = NOW()
WHERE id = $1 AND status = 'PENDING';`

func (store *TransactionStore) SetOrderValidated(ctx context.Context, orderID int64) error {
	tag, err := store.db.Exec(ctx, setOrderValidatedSQL, orderID)
	if err != nil {
		return mapOrderWriteError("validate order", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidOrderTransition
	}
	return nil
}

const insertOrderEventSQL = `INSERT INTO order_events (order_id, event_type, created_by_user_id)
VALUES ($1,$2,$3)
RETURNING id, order_id, event_type::text, created_by_user_id, created_at;`

func (store *TransactionStore) InsertOrderEvent(ctx context.Context, orderID int64, eventType OrderEventType, actorID int64) (OrderEvent, error) {
	var event OrderEvent
	var storedType string
	err := store.db.QueryRow(ctx, insertOrderEventSQL, orderID, eventType, actorID).Scan(&event.ID, &event.OrderID, &storedType, &event.CreatedByUserID, &event.CreatedAt)
	if err != nil {
		return OrderEvent{}, mapOrderWriteError("insert order event", err)
	}
	event.EventType = OrderEventType(storedType)
	return event, nil
}
