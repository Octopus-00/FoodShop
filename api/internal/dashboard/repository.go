package dashboard

import (
	"context"
	"fmt"
	"time"

	"foodshop/api/internal/stock"
	"github.com/jackc/pgx/v5"
)

type dashboardDB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type Repository struct{ db dashboardDB }

func NewRepository(db dashboardDB) *Repository { return &Repository{db: db} }

const summarySQL = `SELECT
    (SELECT COUNT(*) FROM orders WHERE status='PENDING'),
    (SELECT COUNT(*) FROM products WHERE active=TRUE),
    (SELECT COUNT(*) FROM products p LEFT JOIN stocks s ON s.product_id=p.id
       WHERE ` + stock.ActiveCriticalPredicateSQL + `),
    (SELECT COUNT(*) FROM product_promotions pp JOIN products p ON p.id=pp.product_id
       WHERE p.active=TRUE AND pp.active=TRUE
         AND (pp.starts_at IS NULL OR pp.starts_at <= $1)
         AND (pp.ends_at IS NULL OR $1 < pp.ends_at)),
    (SELECT COUNT(*) FROM users WHERE active=TRUE);`

const recentOrdersSQL = `SELECT id,order_number,COALESCE(customer_name,''),
    CASE WHEN company_id IS NULL THEN 'INDIVIDUAL' ELSE 'COMPANY' END,
    total_ttc_cents::text,status::text,created_at
FROM orders ORDER BY created_at DESC,id DESC LIMIT 5;`

const statusCountsSQL = `WITH statuses(status,position) AS (VALUES
 ('PENDING'::order_status,1),('VALIDATED',2),('PREPARATION',3),
 ('DELIVERY',4),('DELIVERED',5),('CANCELLED',6))
SELECT statuses.status::text,COUNT(orders.id)
FROM statuses LEFT JOIN orders ON orders.status=statuses.status
GROUP BY statuses.status,statuses.position ORDER BY statuses.position;`

const criticalStockSQL = `SELECT p.id,p.reference,p.name,p.unit::text,s.quantity::text,p.minimum_stock::text
FROM products p LEFT JOIN stocks s ON s.product_id=p.id
WHERE ` + stock.ActiveCriticalPredicateSQL + `
ORDER BY (s.product_id IS NOT NULL),COALESCE(s.quantity,0),p.id LIMIT 5;`

// Load produit une photographie READ COMMITTED. Une erreur dans n'importe quel
// bloc refuse le Dashboard entier plutôt que d'inventer des zéros.
func (repository *Repository) Load(ctx context.Context, now time.Time) (Dashboard, error) {
	var result Dashboard
	if err := repository.db.QueryRow(ctx, summarySQL, now).Scan(&result.Summary.PendingOrders, &result.Summary.ActiveProducts, &result.Summary.CriticalStockProducts, &result.Summary.ActivePromotions, &result.Summary.ActiveUsers); err != nil {
		return Dashboard{}, failure("summary", err)
	}
	rows, err := repository.db.Query(ctx, recentOrdersSQL)
	if err != nil {
		return Dashboard{}, failure("recent orders", err)
	}
	defer rows.Close()
	result.RecentOrders = []RecentOrder{}
	for rows.Next() {
		var item RecentOrder
		if err := rows.Scan(&item.ID, &item.OrderNumber, &item.CustomerDisplayName, &item.CustomerType, &item.TotalTTCCents, &item.Status, &item.CreatedAt); err != nil {
			return Dashboard{}, failure("scan recent order", err)
		}
		result.RecentOrders = append(result.RecentOrders, item)
	}
	if err := rows.Err(); err != nil {
		return Dashboard{}, failure("read recent orders", err)
	}
	rows.Close()
	rows, err = repository.db.Query(ctx, statusCountsSQL)
	if err != nil {
		return Dashboard{}, failure("status counts", err)
	}
	defer rows.Close()
	result.OrdersByStatus = []StatusCount{}
	for rows.Next() {
		var item StatusCount
		if err := rows.Scan(&item.Status, &item.Count); err != nil {
			return Dashboard{}, failure("scan status count", err)
		}
		result.OrdersByStatus = append(result.OrdersByStatus, item)
	}
	if err := rows.Err(); err != nil {
		return Dashboard{}, failure("read status counts", err)
	}
	rows.Close()
	rows, err = repository.db.Query(ctx, criticalStockSQL)
	if err != nil {
		return Dashboard{}, failure("critical stock", err)
	}
	defer rows.Close()
	result.CriticalStock = []CriticalStockProduct{}
	for rows.Next() {
		var item CriticalStockProduct
		if err := rows.Scan(&item.ID, &item.Reference, &item.Name, &item.Unit, &item.Quantity, &item.MinimumStock); err != nil {
			return Dashboard{}, failure("scan critical stock", err)
		}
		result.CriticalStock = append(result.CriticalStock, item)
	}
	if err := rows.Err(); err != nil {
		return Dashboard{}, failure("read critical stock", err)
	}
	return result, nil
}

type repositoryFailure struct {
	operation string
	cause     error
}

func (failure repositoryFailure) Error() string {
	return fmt.Sprintf("dashboard repository: %s failed", failure.operation)
}
func (failure repositoryFailure) Unwrap() error   { return failure.cause }
func failure(operation string, cause error) error { return repositoryFailure{operation, cause} }
