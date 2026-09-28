package shopexceptions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (repository *Repository) List(ctx context.Context) ([]Exception, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("company shop exceptions begin list: %w", err)
	}
	defer tx.Rollback(ctx)
	items, err := readAll(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("company shop exceptions commit list: %w", err)
	}
	return items, nil
}

func (repository *Repository) Create(ctx context.Context, date time.Time, reason *string, ranges []Range) (Exception, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return Exception{}, fmt.Errorf("company shop exception begin create: %w", err)
	}
	defer tx.Rollback(ctx)
	var id int64
	if err = tx.QueryRow(ctx, `INSERT INTO company_shop_date_exceptions(exception_date,reason) VALUES($1,$2) RETURNING id`, date, reason).Scan(&id); err != nil {
		return Exception{}, classifyWrite("create parent", err)
	}
	if err = insertRanges(ctx, tx, id, ranges); err != nil {
		return Exception{}, err
	}
	result, err := readOne(ctx, tx, id)
	if err != nil {
		return Exception{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Exception{}, classifyWrite("commit create", err)
	}
	return result, nil
}

func (repository *Repository) Update(ctx context.Context, id int64, date time.Time, reason *string, ranges []Range, expected time.Time) (Exception, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return Exception{}, fmt.Errorf("company shop exception begin update: %w", err)
	}
	defer tx.Rollback(ctx)
	// Le verrou garde le parent et ses plages dans une même version atomique.
	// ExpectedUpdatedAt empêche d'écraser une exception modifiée depuis sa lecture.
	var current time.Time
	if err = tx.QueryRow(ctx, `SELECT updated_at FROM company_shop_date_exceptions WHERE id=$1 FOR UPDATE`, id).Scan(&current); errors.Is(err, pgx.ErrNoRows) {
		return Exception{}, ErrNotFound
	} else if err != nil {
		return Exception{}, fmt.Errorf("company shop exception lock update: %w", err)
	}
	if !current.Equal(expected) {
		return Exception{}, ErrStale
	}
	if _, err = tx.Exec(ctx, `UPDATE company_shop_date_exceptions SET exception_date=$2,reason=$3,updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=$1`, id, date, reason); err != nil {
		return Exception{}, classifyWrite("update parent", err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM company_shop_date_exception_ranges WHERE exception_id=$1`, id); err != nil {
		return Exception{}, fmt.Errorf("company shop exception clear ranges: %w", err)
	}
	if err = insertRanges(ctx, tx, id, ranges); err != nil {
		return Exception{}, err
	}
	result, err := readOne(ctx, tx, id)
	if err != nil {
		return Exception{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Exception{}, classifyWrite("commit update", err)
	}
	return result, nil
}

func (repository *Repository) Delete(ctx context.Context, id int64, expected time.Time) error {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("company shop exception begin delete: %w", err)
	}
	defer tx.Rollback(ctx)
	var current time.Time
	if err = tx.QueryRow(ctx, `SELECT updated_at FROM company_shop_date_exceptions WHERE id=$1 FOR UPDATE`, id).Scan(&current); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return fmt.Errorf("company shop exception lock delete: %w", err)
	}
	if !current.Equal(expected) {
		return ErrStale
	}
	if _, err = tx.Exec(ctx, `DELETE FROM company_shop_date_exceptions WHERE id=$1`, id); err != nil {
		return fmt.Errorf("company shop exception delete: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("company shop exception commit delete: %w", err)
	}
	return nil
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readAll(ctx context.Context, query querier) ([]Exception, error) {
	rows, err := query.Query(ctx, `SELECT id,exception_date,reason,created_at,updated_at FROM company_shop_date_exceptions ORDER BY exception_date,id`)
	if err != nil {
		return nil, fmt.Errorf("company shop exceptions list parents: %w", err)
	}
	items := make([]Exception, 0)
	positions := make(map[int64]int)
	for rows.Next() {
		var item Exception
		if err = rows.Scan(&item.ID, &item.ExceptionDate, &item.Reason, &item.CreatedAt, &item.UpdatedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("company shop exceptions scan parent: %w", err)
		}
		item.Ranges = []Range{}
		positions[item.ID] = len(items)
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("company shop exceptions iterate parents: %w", err)
	}
	ranges, err := query.Query(ctx, `SELECT exception_id,open_time::text,close_time::text FROM company_shop_date_exception_ranges ORDER BY exception_id,open_time,close_time`)
	if err != nil {
		return nil, fmt.Errorf("company shop exceptions list ranges: %w", err)
	}
	defer ranges.Close()
	for ranges.Next() {
		var id int64
		var start, end string
		if err = ranges.Scan(&id, &start, &end); err != nil {
			return nil, fmt.Errorf("company shop exceptions scan range: %w", err)
		}
		position, exists := positions[id]
		if !exists {
			return nil, errors.New("company shop exception range without visible parent")
		}
		start, okStart := publicTime(start, false)
		end, okEnd := publicTime(end, true)
		if !okStart || !okEnd {
			return nil, errors.New("company shop exception contains unsupported time precision")
		}
		items[position].Ranges = append(items[position].Ranges, Range{Start: start, End: end})
	}
	if err = ranges.Err(); err != nil {
		return nil, fmt.Errorf("company shop exceptions iterate ranges: %w", err)
	}
	return items, nil
}

func readOne(ctx context.Context, query querier, id int64) (Exception, error) {
	var item Exception
	if err := query.QueryRow(ctx, `SELECT id,exception_date,reason,created_at,updated_at FROM company_shop_date_exceptions WHERE id=$1`, id).Scan(&item.ID, &item.ExceptionDate, &item.Reason, &item.CreatedAt, &item.UpdatedAt); errors.Is(err, pgx.ErrNoRows) {
		return Exception{}, ErrNotFound
	} else if err != nil {
		return Exception{}, fmt.Errorf("company shop exception read parent: %w", err)
	}
	item.Ranges = []Range{}
	rows, err := query.Query(ctx, `SELECT open_time::text,close_time::text FROM company_shop_date_exception_ranges WHERE exception_id=$1 ORDER BY open_time,close_time`, id)
	if err != nil {
		return Exception{}, fmt.Errorf("company shop exception read ranges: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var start, end string
		if err = rows.Scan(&start, &end); err != nil {
			return Exception{}, fmt.Errorf("company shop exception scan range: %w", err)
		}
		start, okStart := publicTime(start, false)
		end, okEnd := publicTime(end, true)
		if !okStart || !okEnd {
			return Exception{}, errors.New("company shop exception contains unsupported time precision")
		}
		item.Ranges = append(item.Ranges, Range{Start: start, End: end})
	}
	return item, rows.Err()
}

func insertRanges(ctx context.Context, tx pgx.Tx, id int64, ranges []Range) error {
	for _, value := range ranges {
		if _, err := tx.Exec(ctx, `INSERT INTO company_shop_date_exception_ranges(exception_id,open_time,close_time) VALUES($1,$2::time,$3::time)`, id, value.Start, value.End); err != nil {
			return classifyWrite("insert range", err)
		}
	}
	return nil
}

func classifyWrite(operation string, err error) error {
	var postgres *pgconn.PgError
	if errors.As(err, &postgres) {
		if postgres.Code == "23505" && postgres.ConstraintName == "uq_company_shop_date_exceptions_date" {
			return ErrDateExists
		}
		if postgres.Code == "23514" || postgres.Code == "23P01" || postgres.Code == "23503" {
			return ErrInvalidInput
		}
	}
	return fmt.Errorf("company shop exception %s: %w", operation, err)
}

func publicTime(value string, allowMidnightEnd bool) (string, bool) {
	if strings.HasSuffix(value, ":00") {
		value = strings.TrimSuffix(value, ":00")
	}
	_, valid := parseTime(value, allowMidnightEnd)
	return value, valid
}
