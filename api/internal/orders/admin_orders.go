package orders

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	Page         int
	Limit        int
	Status       *OrderStatus
	Query        string
	CustomerType *OrderCustomerType
	CreatedFrom  string
	CreatedTo    string
}

type AdminOrderCursorFilter struct {
	Limit        int
	Status       *OrderStatus
	Query        string
	CustomerType *OrderCustomerType
	CreatedFrom  string
	CreatedTo    string
	Anchor       *AdminOrderCursorPosition
	Direction    AdminOrderCursorDirection
}

type AdminOrderCursorPosition struct {
	CreatedAt time.Time
	ID        int64
}

type AdminOrderCursorDirection string

const (
	AdminOrderCursorNext     AdminOrderCursorDirection = "next"
	AdminOrderCursorPrevious AdminOrderCursorDirection = "previous"
)

type AdminOrderCursorPage struct {
	Items       []AdminOrderSummary
	Limit       int
	HasNext     bool
	HasPrevious bool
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

type AdminOrderCursorLister interface {
	ListAdminOrdersCursor(context.Context, AdminOrderCursorFilter) (AdminOrderCursorPage, error)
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
// Order et OrderItems portent les snapshots historiques, tandis que les Events
// racontent les actions successives autour de l'état courant. Les Product,
// Profile et Company actuels ne reconstruisent jamais une ancienne commande.
// Aucune requête n'est faite par ligne.
func (repository *AdminOrderRepository) FindAdminOrderDetail(ctx context.Context, orderID int64) (OrderDetail, error) {
	if orderID <= 0 {
		return OrderDetail{}, ErrOrderNotFound
	}
	detail, err := (&TransactionStore{db: repository.db}).GetOrderDetail(ctx, orderID)
	if err != nil {
		return OrderDetail{}, err
	}
	if detail.Order.CustomerType == nil {
		return OrderDetail{}, newOrderRepositoryFailure("admin order customer type", errors.New("missing historical customer type"))
	}
	return detail, nil
}

const countAdminOrdersSQL = `SELECT COUNT(*)
FROM orders
WHERE ($1::order_status IS NULL OR status = $1);`

const listAdminOrdersSQL = `SELECT
    id,
    order_number,
    customer_type::text,
    COALESCE(customer_name, ''),
    CASE WHEN customer_type='COMPANY' THEN customer_name ELSE NULL END,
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

const adminOrdersProjectionSQL = `SELECT
    id,
    order_number,
    customer_type::text,
    COALESCE(customer_name, ''),
    CASE WHEN customer_type='COMPANY' THEN customer_name ELSE NULL END,
    status::text,
    payment_mode::text,
    payment_status::text,
    total_ttc_cents::text,
    created_at,
    planned_delivery_date
FROM orders`

const adminOrdersSearchPredicate = `($2::text IS NULL OR order_number ILIKE $2 ESCAPE '\' OR customer_name ILIKE $3 ESCAPE '\')`

const countSearchAdminOrdersSQL = `SELECT COUNT(*) FROM orders
WHERE ($1::order_status IS NULL OR status = $1) AND ` + adminOrdersSearchPredicate

const listSearchAdminOrdersSQL = adminOrdersProjectionSQL + `
WHERE ($1::order_status IS NULL OR status = $1) AND ` + adminOrdersSearchPredicate + `
ORDER BY created_at DESC, id DESC OFFSET $4 LIMIT $5`

const listAdminOrdersCursorNextSQL = adminOrdersProjectionSQL + `
WHERE ($1::order_status IS NULL OR status = $1)
AND ` + adminOrdersSearchPredicate + `
AND ($4::timestamptz IS NULL OR (created_at, id) < ($4, $5))
ORDER BY created_at DESC, id DESC LIMIT $6`

const listAdminOrdersCursorPreviousSQL = adminOrdersProjectionSQL + `
WHERE ($1::order_status IS NULL OR status = $1)
AND ` + adminOrdersSearchPredicate + `
AND (created_at, id) > ($4, $5)
ORDER BY created_at ASC, id ASC LIMIT $6`

// ListAdminOrders effectue toujours deux requêtes, indépendamment du nombre de
// résultats : un COUNT et une projection paginée sans chargement des OrderItems.
func (repository *AdminOrderRepository) ListAdminOrders(ctx context.Context, filter AdminOrderFilter) (AdminOrderPage, error) {
	offset, err := adminOrderOffset(filter.Page, filter.Limit)
	if err != nil || !validAdminOrderStatus(filter.Status) || !validAdminOrderQuery(filter.Query) {
		return AdminOrderPage{}, ErrInvalidAdminOrderFilter
	}
	var status any
	if filter.Status != nil {
		status = string(*filter.Status)
	}
	var total int64
	countSQL := countAdminOrdersSQL
	listSQL := listAdminOrdersSQL
	countArgs := []any{status}
	listArgs := []any{status, offset, filter.Limit}
	if filter.Query != "" {
		prefix, contains := adminOrderSearchPatterns(filter.Query)
		countSQL = countSearchAdminOrdersSQL
		listSQL = listSearchAdminOrdersSQL
		countArgs = []any{status, prefix, contains}
		listArgs = []any{status, prefix, contains, offset, filter.Limit}
	}
	additionalSQL, additionalArgs, err := adminOrderAdditionalPredicates(filter.CustomerType, filter.CreatedFrom, filter.CreatedTo, len(countArgs)+1)
	if err != nil {
		return AdminOrderPage{}, err
	}
	if additionalSQL != "" {
		base := `WHERE ($1::order_status IS NULL OR status = $1)`
		if filter.Query != "" {
			base += ` AND ` + adminOrdersSearchPredicate
		}
		filterArgs := append([]any(nil), countArgs...)
		filterArgs = append(filterArgs, additionalArgs...)
		countSQL = `SELECT COUNT(*) FROM orders ` + base + additionalSQL
		listSQL = adminOrdersProjectionSQL + "\n" + base + additionalSQL +
			fmt.Sprintf("\nORDER BY created_at DESC, id DESC OFFSET $%d LIMIT $%d", len(filterArgs)+1, len(filterArgs)+2)
		countArgs = filterArgs
		listArgs = append(append([]any(nil), filterArgs...), offset, filter.Limit)
	}
	if err := repository.db.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return AdminOrderPage{}, newOrderRepositoryFailure("count admin orders", err)
	}
	rows, err := repository.db.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return AdminOrderPage{}, newOrderRepositoryFailure("list admin orders", err)
	}
	items, err := readAdminOrderSummaries(rows)
	if err != nil {
		return AdminOrderPage{}, err
	}
	return AdminOrderPage{Items: items, Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

// ListAdminOrdersCursor conserve l'ordre métier created_at DESC, id DESC ; l'ID
// départage deux commandes créées au même instant. L'ancre est indissociable
// des filtres validés par le fingerprint du curseur.
func (repository *AdminOrderRepository) ListAdminOrdersCursor(ctx context.Context, filter AdminOrderCursorFilter) (AdminOrderCursorPage, error) {
	if filter.Limit < 1 || filter.Limit > 100 || !validAdminOrderStatus(filter.Status) || !validAdminOrderQuery(filter.Query) ||
		(filter.Direction != AdminOrderCursorNext && filter.Direction != AdminOrderCursorPrevious) ||
		(filter.Anchor == nil && filter.Direction != AdminOrderCursorNext) ||
		(filter.Anchor != nil && (filter.Anchor.ID <= 0 || filter.Anchor.CreatedAt.IsZero())) {
		return AdminOrderCursorPage{}, ErrInvalidAdminOrderFilter
	}
	additionalSQL, additionalArgs, err := adminOrderAdditionalPredicates(filter.CustomerType, filter.CreatedFrom, filter.CreatedTo, 4)
	if err != nil {
		return AdminOrderCursorPage{}, err
	}
	var status any
	if filter.Status != nil {
		status = string(*filter.Status)
	}
	var prefix, contains any
	if filter.Query != "" {
		prefix, contains = adminOrderSearchPatterns(filter.Query)
	}
	var createdAt, id any
	if filter.Anchor != nil {
		createdAt, id = filter.Anchor.CreatedAt, filter.Anchor.ID
	}
	query := listAdminOrdersCursorNextSQL
	if filter.Direction == AdminOrderCursorPrevious {
		query = listAdminOrdersCursorPreviousSQL
	}
	args := []any{status, prefix, contains}
	if additionalSQL != "" {
		anchorIndex := len(args) + len(additionalArgs) + 1
		comparison, ordering := "<", "DESC"
		if filter.Direction == AdminOrderCursorPrevious {
			comparison, ordering = ">", "ASC"
		}
		query = adminOrdersProjectionSQL + "\nWHERE ($1::order_status IS NULL OR status = $1)\nAND " +
			adminOrdersSearchPredicate + additionalSQL +
			fmt.Sprintf("\nAND ($%d::timestamptz IS NULL OR (created_at, id) %s ($%d, $%d))\nORDER BY created_at %s, id %s LIMIT $%d",
				anchorIndex, comparison, anchorIndex, anchorIndex+1, ordering, ordering, anchorIndex+2)
		args = append(args, additionalArgs...)
	}
	args = append(args, createdAt, id, filter.Limit+1)
	rows, err := repository.db.Query(ctx, query, args...)
	if err != nil {
		return AdminOrderCursorPage{}, newOrderRepositoryFailure("list admin orders cursor", err)
	}
	items, err := readAdminOrderSummaries(rows)
	if err != nil {
		return AdminOrderCursorPage{}, err
	}
	extra := len(items) > filter.Limit
	if extra {
		items = items[:filter.Limit]
	}
	page := AdminOrderCursorPage{Items: items, Limit: filter.Limit}
	if filter.Direction == AdminOrderCursorPrevious {
		for left, right := 0, len(items)-1; left < right; left, right = left+1, right-1 {
			items[left], items[right] = items[right], items[left]
		}
		page.HasPrevious, page.HasNext = extra, len(items) > 0
	} else {
		page.HasPrevious, page.HasNext = filter.Anchor != nil && len(items) > 0, extra
	}
	return page, nil
}

func readAdminOrderSummaries(rows pgx.Rows) ([]AdminOrderSummary, error) {
	defer rows.Close()
	items := make([]AdminOrderSummary, 0)
	for rows.Next() {
		var item AdminOrderSummary
		var statusText, paymentMode, paymentStatus, totalTTC string
		if err := rows.Scan(&item.ID, &item.OrderNumber, &item.CustomerType,
			&item.CustomerDisplayName, &item.CompanyName, &statusText, &paymentMode,
			&paymentStatus, &totalTTC, &item.CreatedAt, &item.PlannedDeliveryDate); err != nil {
			return nil, newOrderRepositoryFailure("scan admin order", err)
		}
		item.Status = OrderStatus(statusText)
		item.PaymentMode = PaymentMode(paymentMode)
		item.PaymentStatus = PaymentStatus(paymentStatus)
		var err error
		item.TotalTTC, err = parsePersistedCents(totalTTC)
		if err != nil {
			return nil, newOrderRepositoryFailure("parse admin order total", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, newOrderRepositoryFailure("iterate admin orders", err)
	}
	return items, nil
}

func adminOrderSearchPatterns(query string) (string, string) {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	return escaped + "%", "%" + escaped + "%"
}

func canonicalAdminOrderQuery(query string) (string, bool) {
	if !utf8.ValidString(query) {
		return "", false
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return "", true
	}
	length := utf8.RuneCountInString(query)
	if length < 2 || length > 100 {
		return "", false
	}
	for _, character := range query {
		if unicode.IsControl(character) {
			return "", false
		}
	}
	return query, true
}

func validAdminOrderQuery(query string) bool {
	canonical, ok := canonicalAdminOrderQuery(query)
	return ok && canonical == query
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

func validAdminOrderCustomerType(customerType *OrderCustomerType) bool {
	return customerType == nil || *customerType == OrderCustomerTypeIndividual || *customerType == OrderCustomerTypeCompany
}

func adminOrderAdditionalPredicates(customerType *OrderCustomerType, from, to string, firstParameter int) (string, []any, error) {
	if !validAdminOrderCustomerType(customerType) {
		return "", nil, ErrInvalidAdminOrderFilter
	}
	fromInstant, toExclusive, err := adminOrderDateBounds(from, to)
	if err != nil {
		return "", nil, err
	}
	var sql strings.Builder
	args := make([]any, 0, 3)
	if customerType != nil {
		fmt.Fprintf(&sql, "\nAND customer_type = $%d::customer_type", firstParameter+len(args))
		args = append(args, string(*customerType))
	}
	if fromInstant != nil {
		fmt.Fprintf(&sql, "\nAND created_at >= $%d::timestamptz", firstParameter+len(args))
		args = append(args, *fromInstant)
	}
	if toExclusive != nil {
		fmt.Fprintf(&sql, "\nAND created_at < $%d::timestamptz", firstParameter+len(args))
		args = append(args, *toExclusive)
	}
	return sql.String(), args, nil
}
