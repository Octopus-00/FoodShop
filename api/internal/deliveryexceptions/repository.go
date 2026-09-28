package deliveryexceptions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (repository *Repository) List(ctx context.Context) ([]Exception, error) {
	rows, err := repository.pool.Query(ctx, `SELECT id,exception_date,available,reason,created_at,updated_at
FROM delivery_date_exceptions ORDER BY exception_date,id`)
	if err != nil {
		return nil, fmt.Errorf("delivery exceptions list: %w", err)
	}
	defer rows.Close()
	items := make([]Exception, 0)
	for rows.Next() {
		item, scanErr := scanException(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("delivery exceptions scan: %w", scanErr)
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("delivery exceptions iterate: %w", err)
	}
	return items, nil
}

func (repository *Repository) Create(ctx context.Context, date time.Time, available bool, reason *string) (Exception, error) {
	row := repository.pool.QueryRow(ctx, `INSERT INTO delivery_date_exceptions(exception_date,available,reason)
VALUES($1,$2,$3) RETURNING id,exception_date,available,reason,created_at,updated_at`, date, available, reason)
	item, err := scanException(row)
	if isDateConflict(err) {
		return Exception{}, ErrDateExists
	}
	if err != nil {
		return Exception{}, fmt.Errorf("delivery exception create: %w", err)
	}
	return item, nil
}

func (repository *Repository) Update(ctx context.Context, id int64, date time.Time, available bool, reason *string, expected time.Time) (Exception, error) {
	// updated_at représente la version observée par l'Admin : zéro ligne modifiée
	// distingue ensuite une écriture périmée d'une exception supprimée.
	row := repository.pool.QueryRow(ctx, `UPDATE delivery_date_exceptions
SET exception_date=$2,available=$3,reason=$4,
    updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE id=$1 AND updated_at=$5
RETURNING id,exception_date,available,reason,created_at,updated_at`, id, date, available, reason, expected)
	item, err := scanException(row)
	if isDateConflict(err) {
		return Exception{}, ErrDateExists
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Exception{}, repository.staleOrNotFound(ctx, id)
	}
	if err != nil {
		return Exception{}, fmt.Errorf("delivery exception update: %w", err)
	}
	return item, nil
}

func (repository *Repository) Delete(ctx context.Context, id int64, expected time.Time) error {
	command, err := repository.pool.Exec(ctx, `DELETE FROM delivery_date_exceptions WHERE id=$1 AND updated_at=$2`, id, expected)
	if err != nil {
		return fmt.Errorf("delivery exception delete: %w", err)
	}
	if command.RowsAffected() == 0 {
		return repository.staleOrNotFound(ctx, id)
	}
	return nil
}

func (repository *Repository) staleOrNotFound(ctx context.Context, id int64) error {
	var exists bool
	if err := repository.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM delivery_date_exceptions WHERE id=$1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("delivery exception existence: %w", err)
	}
	if exists {
		return ErrStale
	}
	return ErrNotFound
}

type rowScanner interface{ Scan(...any) error }

func scanException(row rowScanner) (Exception, error) {
	var item Exception
	err := row.Scan(&item.ID, &item.ExceptionDate, &item.Available, &item.Reason, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func isDateConflict(err error) bool {
	var postgres *pgconn.PgError
	return errors.As(err, &postgres) && postgres.Code == "23505" && postgres.ConstraintName == "uq_delivery_date_exceptions_date"
}
