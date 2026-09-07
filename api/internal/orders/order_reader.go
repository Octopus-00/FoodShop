package orders

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var ErrInvalidOrderPage = errors.New("invalid order page")

type OrderPage struct {
	Limit  int
	Offset int
}

type OrderDetail struct {
	Order  Order
	Items  []OrderItem
	Events []OrderEvent
}

const getOrderSQL = `SELECT` + orderReturningColumns + `
FROM orders
WHERE id = $1;`

func (store *TransactionStore) GetOrder(ctx context.Context, orderID int64) (Order, error) {
	order, err := scanOrder(store.db.QueryRow(ctx, getOrderSQL, orderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrOrderNotFound
	}
	if err != nil {
		return Order{}, newOrderRepositoryFailure("get order", err)
	}
	return order, nil
}

const getOrderItemsSQL = `SELECT` + orderItemReturningColumns + `
FROM order_items
WHERE order_id = $1
ORDER BY id ASC;`

func (store *TransactionStore) GetOrderItems(ctx context.Context, orderID int64) ([]OrderItem, error) {
	rows, err := store.db.Query(ctx, getOrderItemsSQL, orderID)
	if err != nil {
		return nil, newOrderRepositoryFailure("get order items", err)
	}
	defer rows.Close()
	items := make([]OrderItem, 0)
	for rows.Next() {
		item, scanErr := scanOrderItem(rows)
		if scanErr != nil {
			return nil, newOrderRepositoryFailure("scan order item", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, newOrderRepositoryFailure("read order items", err)
	}
	return items, nil
}

const getOrderEventsSQL = `SELECT id, order_id, event_type::text, created_by_user_id,
       order_item_id, product_id, product_reference, product_name,
       quantity_before::text, quantity_after::text, created_at
FROM order_events
WHERE order_id = $1
ORDER BY created_at ASC, id ASC;`

func (store *TransactionStore) GetOrderEvents(ctx context.Context, orderID int64) ([]OrderEvent, error) {
	rows, err := store.db.Query(ctx, getOrderEventsSQL, orderID)
	if err != nil {
		return nil, newOrderRepositoryFailure("get order events", err)
	}
	defer rows.Close()
	events := make([]OrderEvent, 0)
	for rows.Next() {
		event, err := scanOrderEvent(rows)
		if err != nil {
			return nil, newOrderRepositoryFailure("scan order event", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, newOrderRepositoryFailure("read order events", err)
	}
	return events, nil
}

type orderEventRow interface {
	Scan(destinations ...any) error
}

func scanOrderEvent(row orderEventRow) (OrderEvent, error) {
	var event OrderEvent
	var eventType string
	var orderItemID, productID *int64
	var reference, name, beforeText, afterText *string
	if err := row.Scan(
		&event.ID, &event.OrderID, &eventType, &event.CreatedByUserID,
		&orderItemID, &productID, &reference, &name, &beforeText, &afterText,
		&event.CreatedAt,
	); err != nil {
		return OrderEvent{}, err
	}
	event.EventType = OrderEventType(eventType)
	if orderItemID != nil || productID != nil || reference != nil || name != nil || beforeText != nil || afterText != nil {
		if orderItemID == nil || productID == nil || reference == nil || name == nil {
			return OrderEvent{}, ErrInvalidOrderEvent
		}
		item := &OrderEventItemChange{OrderItemID: *orderItemID, ProductID: *productID, ProductReference: *reference, ProductName: *name}
		if beforeText != nil {
			quantity, err := ParseQuantity(*beforeText)
			if err != nil {
				return OrderEvent{}, ErrInvalidOrderEvent
			}
			item.QuantityBefore = copyQuantity(quantity)
		}
		if afterText != nil {
			quantity, err := ParseQuantity(*afterText)
			if err != nil {
				return OrderEvent{}, ErrInvalidOrderEvent
			}
			item.QuantityAfter = copyQuantity(quantity)
		}
		event.Item = item
	}
	if err := validateOrderEventInput(OrderEventInput{EventType: event.EventType, Item: event.Item}); err != nil {
		return OrderEvent{}, err
	}
	return event, nil
}

// GetOrderDetail compose les trois primitives sans introduire d'ownership.
// L'appelant choisit la transaction et contrôle auparavant l'accès à l'Order.
func (store *TransactionStore) GetOrderDetail(ctx context.Context, orderID int64) (OrderDetail, error) {
	order, err := store.GetOrder(ctx, orderID)
	if err != nil {
		return OrderDetail{}, err
	}
	items, err := store.GetOrderItems(ctx, orderID)
	if err != nil {
		return OrderDetail{}, err
	}
	events, err := store.GetOrderEvents(ctx, orderID)
	if err != nil {
		return OrderDetail{}, err
	}
	return OrderDetail{Order: order, Items: items, Events: events}, nil
}

const listOrdersByCustomerSQL = `SELECT` + orderReturningColumns + `
FROM orders
WHERE customer_user_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;`

const listOrdersByCompanySQL = `SELECT` + orderReturningColumns + `
FROM orders
WHERE company_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;`

const listOrdersByCreatorSQL = `SELECT` + orderReturningColumns + `
FROM orders
WHERE created_by_user_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;`

func (store *TransactionStore) ListByCustomer(ctx context.Context, customerUserID int64, page OrderPage) ([]Order, error) {
	return store.listOrders(ctx, "list by customer", listOrdersByCustomerSQL, customerUserID, page)
}

func (store *TransactionStore) ListByCompany(ctx context.Context, companyID int64, page OrderPage) ([]Order, error) {
	return store.listOrders(ctx, "list by company", listOrdersByCompanySQL, companyID, page)
}

func (store *TransactionStore) ListByCreator(ctx context.Context, creatorID int64, page OrderPage) ([]Order, error) {
	return store.listOrders(ctx, "list by creator", listOrdersByCreatorSQL, creatorID, page)
}

func (store *TransactionStore) listOrders(
	ctx context.Context,
	operation string,
	query string,
	ownerID int64,
	page OrderPage,
) ([]Order, error) {
	if page.Limit <= 0 || page.Offset < 0 {
		return nil, ErrInvalidOrderPage
	}
	rows, err := store.db.Query(ctx, query, ownerID, page.Limit, page.Offset)
	if err != nil {
		return nil, newOrderRepositoryFailure(operation, err)
	}
	defer rows.Close()
	orders := make([]Order, 0)
	for rows.Next() {
		order, scanErr := scanOrder(rows)
		if scanErr != nil {
			return nil, newOrderRepositoryFailure(operation+" scan", scanErr)
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, newOrderRepositoryFailure(operation+" rows", err)
	}
	return orders, nil
}
