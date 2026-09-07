package orders

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrInvalidAdminOrderFilter = errors.New("invalid admin order filter")

// AdminOrderSummary est une projection de liste : elle conserve les snapshots
// historiques utiles sans charger les lignes et événements de chaque commande.
type AdminOrderSummary struct {
	ID                  int64
	OrderNumber         string
	CustomerType        string
	CustomerDisplayName string
	CompanyName         *string
	Status              OrderStatus
	PaymentMode         PaymentMode
	PaymentStatus       PaymentStatus
	TotalTTC            Cents
	CreatedAt           time.Time
	PlannedDeliveryDate time.Time
}

type AdminOrderFilter struct {
	Page   int
	Limit  int
	Status *OrderStatus
}

type AdminOrderPage struct {
	Items []AdminOrderSummary
	Page  int
	Limit int
	Total int64
}

type AdminOrderLister interface {
	ListAdminOrders(context.Context, AdminOrderFilter) (AdminOrderPage, error)
}

type AdminOrderDetailFinder interface {
	FindAdminOrderDetail(context.Context, int64) (OrderDetail, error)
}

type adminOrderDB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type AdminOrderRepository struct{ db adminOrderDB }

func NewAdminOrderRepository(db adminOrderDB) *AdminOrderRepository {
	return &AdminOrderRepository{db: db}
}

// FindAdminOrderDetail réutilise les trois lectures déterministes du domaine :
// Order, tous ses Items, puis ses Events. Aucune requête n'est faite par ligne.
func (repository *AdminOrderRepository) FindAdminOrderDetail(ctx context.Context, orderID int64) (OrderDetail, error) {
	if orderID <= 0 {
		return OrderDetail{}, ErrOrderNotFound
	}
	return (&TransactionStore{db: repository.db}).GetOrderDetail(ctx, orderID)
}

const countAdminOrdersSQL = `SELECT COUNT(*)
FROM orders
WHERE ($1::order_status IS NULL OR status = $1);`

const listAdminOrdersSQL = `SELECT
    id,
    order_number,
    CASE WHEN company_id IS NULL THEN 'INDIVIDUAL' ELSE 'COMPANY' END,
    COALESCE(customer_name, ''),
    CASE WHEN company_id IS NULL THEN NULL ELSE customer_name END,
    status::text,
    payment_mode::text,
    payment_status::text,
    total_ttc_cents::text,
    created_at,
    planned_delivery_date
FROM orders
WHERE ($1::order_status IS NULL OR status = $1)
ORDER BY created_at DESC, id DESC
OFFSET $2 LIMIT $3;`

// ListAdminOrders effectue toujours deux requêtes, indépendamment du nombre de
// résultats : un COUNT et une projection paginée sans chargement des OrderItems.
func (repository *AdminOrderRepository) ListAdminOrders(ctx context.Context, filter AdminOrderFilter) (AdminOrderPage, error) {
	offset, err := adminOrderOffset(filter.Page, filter.Limit)
	if err != nil || !validAdminOrderStatus(filter.Status) {
		return AdminOrderPage{}, ErrInvalidAdminOrderFilter
	}

	var status any
	if filter.Status != nil {
		status = string(*filter.Status)
	}
	var total int64
	if err := repository.db.QueryRow(ctx, countAdminOrdersSQL, status).Scan(&total); err != nil {
		return AdminOrderPage{}, newOrderRepositoryFailure("count admin orders", err)
	}
	rows, err := repository.db.Query(ctx, listAdminOrdersSQL, status, offset, filter.Limit)
	if err != nil {
		return AdminOrderPage{}, newOrderRepositoryFailure("list admin orders", err)
	}
	defer rows.Close()

	items := make([]AdminOrderSummary, 0)
	for rows.Next() {
		var item AdminOrderSummary
		var statusText, paymentMode, paymentStatus, totalTTC string
		if err := rows.Scan(&item.ID, &item.OrderNumber, &item.CustomerType,
			&item.CustomerDisplayName, &item.CompanyName, &statusText, &paymentMode,
			&paymentStatus, &totalTTC, &item.CreatedAt, &item.PlannedDeliveryDate); err != nil {
			return AdminOrderPage{}, newOrderRepositoryFailure("scan admin order", err)
		}
		item.Status = OrderStatus(statusText)
		item.PaymentMode = PaymentMode(paymentMode)
		item.PaymentStatus = PaymentStatus(paymentStatus)
		item.TotalTTC, err = parsePersistedCents(totalTTC)
		if err != nil {
			return AdminOrderPage{}, newOrderRepositoryFailure("parse admin order total", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return AdminOrderPage{}, newOrderRepositoryFailure("iterate admin orders", err)
	}
	return AdminOrderPage{Items: items, Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

func adminOrderOffset(page, limit int) (int64, error) {
	if page < 1 || limit < 1 || limit > 100 {
		return 0, ErrInvalidAdminOrderFilter
	}
	p, l := int64(page-1), int64(limit)
	if p > math.MaxInt64/l {
		return 0, ErrInvalidAdminOrderFilter
	}
	return p * l, nil
}

func validAdminOrderStatus(status *OrderStatus) bool {
	if status == nil {
		return true
	}
	switch *status {
	case OrderStatusPending, OrderStatusValidated, OrderStatusPreparation,
		OrderStatusDelivery, OrderStatusDelivered, OrderStatusCancelled:
		return true
	default:
		return false
	}
}
