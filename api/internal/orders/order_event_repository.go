package orders

import "context"

const insertDetailedOrderEventSQL = `INSERT INTO order_events (
    order_id, event_type, created_by_user_id,
    order_item_id, product_id, product_reference, product_name,
    quantity_before, quantity_after
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
RETURNING id, order_id, event_type::text, created_by_user_id,
          order_item_id, product_id, product_reference, product_name,
          quantity_before::text, quantity_after::text, created_at;`

// InsertDetailedOrderEvent persiste une commande déjà structurée et validée.
// Les constructeurs dédiés évitent aux futurs services de composer les NULL.
func (store *TransactionStore) InsertDetailedOrderEvent(
	ctx context.Context,
	orderID, actorID int64,
	input OrderEventInput,
) (OrderEvent, error) {
	if orderID <= 0 || actorID <= 0 || validateOrderEventInput(input) != nil {
		return OrderEvent{}, ErrInvalidOrderEvent
	}
	item := input.Item
	var before, after *string
	if item.QuantityBefore != nil {
		value := item.QuantityBefore.PostgreSQLString()
		before = &value
	}
	if item.QuantityAfter != nil {
		value := item.QuantityAfter.PostgreSQLString()
		after = &value
	}
	row := store.db.QueryRow(ctx, insertDetailedOrderEventSQL,
		orderID, input.EventType, actorID,
		item.OrderItemID, item.ProductID, item.ProductReference, item.ProductName,
		before, after,
	)
	event, err := scanOrderEvent(row)
	if err != nil {
		return OrderEvent{}, mapOrderWriteError("insert detailed order event", err)
	}
	return event, nil
}
