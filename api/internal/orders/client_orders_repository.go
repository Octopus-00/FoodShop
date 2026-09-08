package orders

import (
	"context"
	"errors"
	"math"

	"github.com/jackc/pgx/v5"
)

type ClientOrderRepository struct{ db adminOrderDB }

func NewClientOrderRepository(db adminOrderDB) *ClientOrderRepository {
	return &ClientOrderRepository{db: db}
}

const clientOrderSummaryColumns = `
    id, order_number, created_at, planned_delivery_date,
    status::text, payment_mode::text, payment_status::text, total_ttc_cents::text`

const (
	countClientOrdersByCustomerSQL = `SELECT COUNT(*) FROM orders WHERE customer_user_id=$1;`
	countClientOrdersByCompanySQL  = `SELECT COUNT(*) FROM orders WHERE company_id=(SELECT id FROM companies WHERE main_account_user_id=$1);`
	countClientOrdersByCreatorSQL  = `SELECT COUNT(*) FROM orders WHERE created_by_user_id=$1;`

	listClientOrdersByCustomerSQL = `SELECT` + clientOrderSummaryColumns + ` FROM orders
WHERE customer_user_id=$1 ORDER BY created_at DESC,id DESC OFFSET $2 LIMIT $3;`
	listClientOrdersByCompanySQL = `SELECT` + clientOrderSummaryColumns + ` FROM orders
WHERE company_id=(SELECT id FROM companies WHERE main_account_user_id=$1)
ORDER BY created_at DESC,id DESC OFFSET $2 LIMIT $3;`
	listClientOrdersByCreatorSQL = `SELECT` + clientOrderSummaryColumns + ` FROM orders
WHERE created_by_user_id=$1 ORDER BY created_at DESC,id DESC OFFSET $2 LIMIT $3;`
)

func (repository *ClientOrderRepository) ListClientOrders(
	ctx context.Context,
	ownership clientOrderOwnership,
	filter ClientOrderFilter,
) (ClientOrderPage, error) {
	offset, err := clientOrderOffset(filter)
	if err != nil {
		return ClientOrderPage{}, err
	}
	countQuery, listQuery, ok := clientOrderListQueries(ownership.Scope)
	if !ok {
		return ClientOrderPage{}, ErrClientOrdersForbidden
	}
	var total int64
	if err := repository.db.QueryRow(ctx, countQuery, ownership.UserID).Scan(&total); err != nil {
		return ClientOrderPage{}, newOrderRepositoryFailure("count client orders", err)
	}
	rows, err := repository.db.Query(ctx, listQuery, ownership.UserID, offset, filter.Limit)
	if err != nil {
		return ClientOrderPage{}, newOrderRepositoryFailure("list client orders", err)
	}
	defer rows.Close()
	items := make([]ClientOrderSummary, 0)
	for rows.Next() {
		var item ClientOrderSummary
		var status, paymentMode, paymentStatus, totalTTC string
		if err := rows.Scan(&item.ID, &item.OrderNumber, &item.CreatedAt, &item.PlannedDeliveryDate,
			&status, &paymentMode, &paymentStatus, &totalTTC); err != nil {
			return ClientOrderPage{}, newOrderRepositoryFailure("scan client order", err)
		}
		item.Status = OrderStatus(status)
		item.PaymentMode = PaymentMode(paymentMode)
		item.PaymentStatus = PaymentStatus(paymentStatus)
		item.TotalTTC, err = parsePersistedCents(totalTTC)
		if err != nil {
			return ClientOrderPage{}, newOrderRepositoryFailure("parse client order total", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ClientOrderPage{}, newOrderRepositoryFailure("iterate client orders", err)
	}
	return ClientOrderPage{Items: items, Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

func clientOrderOffset(filter ClientOrderFilter) (int64, error) {
	if filter.Page < 1 || filter.Limit < 1 || filter.Limit > 100 {
		return 0, ErrInvalidClientOrderFilter
	}
	page, limit := int64(filter.Page-1), int64(filter.Limit)
	if page > math.MaxInt64/limit {
		return 0, ErrInvalidClientOrderFilter
	}
	return page * limit, nil
}

func clientOrderListQueries(scope clientOrderScope) (string, string, bool) {
	switch scope {
	case clientOrdersByCustomer:
		return countClientOrdersByCustomerSQL, listClientOrdersByCustomerSQL, true
	case clientOrdersByCompanyMainAccount:
		return countClientOrdersByCompanySQL, listClientOrdersByCompanySQL, true
	case clientOrdersByCreator:
		return countClientOrdersByCreatorSQL, listClientOrdersByCreatorSQL, true
	default:
		return "", "", false
	}
}

const (
	getClientOrderByCustomerSQL = `SELECT` + orderReturningColumns + ` FROM orders WHERE id=$1 AND customer_user_id=$2;`
	getClientOrderByCompanySQL  = `SELECT` + orderReturningColumns + ` FROM orders WHERE id=$1 AND company_id=(SELECT id FROM companies WHERE main_account_user_id=$2);`
	getClientOrderByCreatorSQL  = `SELECT` + orderReturningColumns + ` FROM orders WHERE id=$1 AND created_by_user_id=$2;`
)

const getPublicOrderEventsSQL = `SELECT event_type::text,created_at FROM order_events
WHERE order_id=$1 AND event_type IN ('CREATED','VALIDATED','PREPARATION_STARTED','DELIVERY_STARTED','DELIVERED','CANCELLED')
ORDER BY created_at ASC,id ASC;`

func (repository *ClientOrderRepository) FindClientOrder(
	ctx context.Context,
	ownership clientOrderOwnership,
	orderID int64,
) (ClientOrderDetail, error) {
	query, ok := clientOrderDetailQuery(ownership.Scope)
	if !ok {
		return ClientOrderDetail{}, ErrClientOrdersForbidden
	}
	order, err := scanOrder(repository.db.QueryRow(ctx, query, orderID, ownership.UserID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ClientOrderDetail{}, ErrOrderNotFound
	}
	if err != nil {
		return ClientOrderDetail{}, newOrderRepositoryFailure("get client order", err)
	}
	store := &TransactionStore{db: repository.db}
	items, err := store.GetOrderItems(ctx, order.ID)
	if err != nil {
		return ClientOrderDetail{}, err
	}
	events, err := repository.publicEvents(ctx, order.ID)
	if err != nil {
		return ClientOrderDetail{}, err
	}
	return ClientOrderDetail{Order: order, Items: items, Events: events}, nil
}

func clientOrderDetailQuery(scope clientOrderScope) (string, bool) {
	switch scope {
	case clientOrdersByCustomer:
		return getClientOrderByCustomerSQL, true
	case clientOrdersByCompanyMainAccount:
		return getClientOrderByCompanySQL, true
	case clientOrdersByCreator:
		return getClientOrderByCreatorSQL, true
	default:
		return "", false
	}
}

func (repository *ClientOrderRepository) publicEvents(ctx context.Context, orderID int64) ([]PublicOrderEvent, error) {
	rows, err := repository.db.Query(ctx, getPublicOrderEventsSQL, orderID)
	if err != nil {
		return nil, newOrderRepositoryFailure("get public order events", err)
	}
	defer rows.Close()
	events := make([]PublicOrderEvent, 0)
	for rows.Next() {
		var event PublicOrderEvent
		var eventType string
		if err := rows.Scan(&eventType, &event.CreatedAt); err != nil {
			return nil, newOrderRepositoryFailure("scan public order event", err)
		}
		event.EventType = OrderEventType(eventType)
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, newOrderRepositoryFailure("iterate public order events", err)
	}
	return events, nil
}
