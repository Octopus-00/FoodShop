package stock

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
)

var ErrInvalidQuery = errors.New("invalid stock query")

type stockDB interface {
	Begin(context.Context) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}
type Repository struct{ db stockDB }

func NewRepository(db stockDB) *Repository { return &Repository{db: db} }

const filteredStockWhere = `(` + VisibleProductPredicateSQL + `)
AND ($1='' OR p.reference ILIKE $1 ESCAPE '\' OR p.name ILIKE $1 ESCAPE '\')
AND ($2=FALSE OR (` + CriticalPredicateSQL + `))`
const countSQL = `SELECT COUNT(DISTINCT p.id) FROM products p LEFT JOIN stocks s ON s.product_id=p.id WHERE ` + filteredStockWhere + `;`
const listSQL = `SELECT p.id,p.reference,p.name,p.unit::text,s.quantity::text,p.minimum_stock::text,
 (` + CriticalPredicateSQL + `) AS critical
FROM products p LEFT JOIN stocks s ON s.product_id=p.id WHERE ` + filteredStockWhere + `
ORDER BY (` + CriticalPredicateSQL + `) DESC,
 CASE WHEN (` + CriticalPredicateSQL + `) THEN (s.product_id IS NOT NULL) ELSE TRUE END,
 CASE WHEN (` + CriticalPredicateSQL + `) THEN COALESCE(s.quantity,0) END,
 LOWER(p.name),p.id OFFSET $3 LIMIT $4;`

// Count applique les mêmes filtres que List sans charger une page de lignes.
func Count(ctx context.Context, db CounterDB, query Query) (int64, error) {
	pattern := ""
	if query.Search != "" {
		pattern = "%" + escapeLike(query.Search) + "%"
	}
	var total int64
	if err := db.QueryRow(ctx, countSQL, pattern, query.CriticalOnly).Scan(&total); err != nil {
		return 0, failure("count", err)
	}
	return total, nil
}

func (repository *Repository) List(ctx context.Context, query Query) (Page, error) {
	offset, err := offset(query.Page, query.Limit)
	if err != nil || len([]rune(query.Search)) > 100 {
		return Page{}, ErrInvalidQuery
	}
	pattern := ""
	if query.Search != "" {
		pattern = "%" + escapeLike(query.Search) + "%"
	}
	total, err := Count(ctx, repository.db, query)
	if err != nil {
		return Page{}, err
	}
	rows, err := repository.db.Query(ctx, listSQL, pattern, query.CriticalOnly, offset, query.Limit)
	if err != nil {
		return Page{}, failure("list", err)
	}
	defer rows.Close()
	items := make([]Item, 0)
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ProductID, &item.Reference, &item.Name, &item.Unit, &item.Quantity, &item.MinimumStock, &item.Critical); err != nil {
			return Page{}, failure("scan", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, failure("iterate", err)
	}
	return Page{Items: items, Page: query.Page, Limit: query.Limit, Total: total}, nil
}
func offset(page, limit int) (int64, error) {
	if page < 1 || limit < 1 || limit > 100 {
		return 0, ErrInvalidQuery
	}
	p, l := int64(page-1), int64(limit)
	if p > math.MaxInt64/l {
		return 0, ErrInvalidQuery
	}
	return p * l, nil
}
func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

type repositoryFailure struct {
	operation string
	cause     error
}

func (f repositoryFailure) Error() string {
	return fmt.Sprintf("stock repository: %s failed", f.operation)
}
func (f repositoryFailure) Unwrap() error         { return f.cause }
func failure(operation string, cause error) error { return repositoryFailure{operation, cause} }

const lockProductForAdjustmentSQL = `SELECT p.reference,p.name,p.unit::text,p.minimum_stock::text
FROM products p WHERE p.id=$1 AND (` + VisibleProductPredicateSQL + `) FOR UPDATE;`
const lockStockForAdjustmentSQL = `SELECT quantity::text FROM stocks WHERE product_id=$1 FOR UPDATE;`
const insertAdjustmentStockSQL = `INSERT INTO stocks(product_id,quantity) VALUES($1,$2::numeric);`
const updateAdjustmentStockSQL = `UPDATE stocks SET quantity=$2::numeric,updated_at=NOW() WHERE product_id=$1;`
const insertAdjustmentMovementSQL = `INSERT INTO stock_movements(
 product_id,movement_type,quantity,quantity_before,quantity_after,created_by,product_reference,product_name
) VALUES($1,$2::stock_movement_type,$3::numeric,$4::numeric,$5::numeric,$6,$7,$8);`
const readAdjustedStockSQL = `SELECT p.id,p.reference,p.name,p.unit::text,s.quantity::text,p.minimum_stock::text,
 (` + CriticalPredicateSQL + `) AS critical
FROM products p JOIN stocks s ON s.product_id=p.id WHERE p.id=$1;`

func (repository *Repository) Adjust(ctx context.Context, command AdjustmentCommand) (Item, error) {
	// Stock courant et mouvement forment un seul changement métier : la valeur
	// attendue protège l'écran Admin contre une écriture concurrente, puis la
	// nouvelle valeur et son journal sont commités ensemble.
	tx, err := repository.db.Begin(ctx)
	if err != nil {
		return Item{}, failure("adjust begin", err)
	}
	defer tx.Rollback(ctx)

	item := Item{ProductID: command.ProductID}
	if err = tx.QueryRow(ctx, lockProductForAdjustmentSQL, command.ProductID).Scan(&item.Reference, &item.Name, &item.Unit, &item.MinimumStock); errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrProductNotFound
	} else if err != nil {
		return Item{}, failure("adjust lock product", err)
	}

	before := Quantity{}
	var beforeText string
	err = tx.QueryRow(ctx, lockStockForAdjustmentSQL, command.ProductID).Scan(&beforeText)
	stockExists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Item{}, failure("adjust lock stock", err)
	}
	if stockExists {
		before, err = ParseQuantity(beforeText)
		if err != nil {
			return Item{}, failure("adjust parse stock", err)
		}
		if command.ExpectedQuantity == nil || !before.Equal(*command.ExpectedQuantity) {
			return Item{}, ErrStockConflict
		}
	} else if command.ExpectedQuantity != nil {
		return Item{}, ErrStockConflict
	}
	validDirection := command.MovementType == MovementAdjustment && !before.Equal(command.Quantity) ||
		(command.MovementType == MovementReceipt || command.MovementType == MovementReturn) && command.Quantity.GreaterThan(before) ||
		command.MovementType == MovementLoss && command.Quantity.LessThan(before)
	if !validDirection {
		return Item{}, ErrInvalidDirection
	}

	if stockExists {
		if _, err = tx.Exec(ctx, updateAdjustmentStockSQL, command.ProductID, command.Quantity.PostgreSQLString()); err != nil {
			return Item{}, failure("adjust update stock", err)
		}
	} else if _, err = tx.Exec(ctx, insertAdjustmentStockSQL, command.ProductID, command.Quantity.PostgreSQLString()); err != nil {
		return Item{}, failure("adjust insert stock", err)
	}
	delta := command.Quantity.absoluteDifference(before)
	if _, err = tx.Exec(ctx, insertAdjustmentMovementSQL, command.ProductID, command.MovementType, delta.PostgreSQLString(), before.PostgreSQLString(), command.Quantity.PostgreSQLString(), command.AdminUserID, item.Reference, item.Name); err != nil {
		return Item{}, failure("adjust movement", err)
	}
	if err = tx.QueryRow(ctx, readAdjustedStockSQL, command.ProductID).Scan(&item.ProductID, &item.Reference, &item.Name, &item.Unit, &item.Quantity, &item.MinimumStock, &item.Critical); err != nil {
		return Item{}, failure("adjust read result", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Item{}, failure("adjust commit", err)
	}
	return item, nil
}
