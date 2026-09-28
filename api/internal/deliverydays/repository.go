package deliverydays

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (repository *Repository) Get(ctx context.Context) (Configuration, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Configuration{}, fmt.Errorf("delivery days begin read: %w", err)
	}
	defer tx.Rollback(ctx)
	result, err := readConfiguration(ctx, tx)
	if err != nil {
		return Configuration{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Configuration{}, fmt.Errorf("delivery days commit read: %w", err)
	}
	return result, nil
}

func (repository *Repository) Replace(ctx context.Context, expected time.Time, days []Day) (Configuration, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return Configuration{}, fmt.Errorf("delivery days begin write: %w", err)
	}
	defer tx.Rollback(ctx)

	// store_settings porte la version partagée de cette configuration globale.
	// Son verrou sérialise les remplacements concurrents ; cette mutation avance
	// la version sans modifier le fuseau ni le cutoff persistés sur la même ligne.
	var id int64
	var version time.Time
	if err = tx.QueryRow(ctx, `SELECT id,updated_at FROM store_settings FOR UPDATE`).Scan(&id, &version); errors.Is(err, pgx.ErrNoRows) {
		return Configuration{}, ErrSettingsMissing
	} else if err != nil {
		return Configuration{}, fmt.Errorf("delivery days lock settings: %w", err)
	}
	if !version.Equal(expected) {
		return Configuration{}, ErrStaleDeliveryDays
	}
	dayNumbers := make([]int16, 7)
	activeStates := make([]bool, 7)
	for index, day := range days {
		dayNumbers[index] = day.DayOfWeek
		activeStates[index] = day.Active
	}
	command, err := tx.Exec(ctx, `UPDATE delivery_days AS current
SET active=input.active,
    updated_at=GREATEST(NOW(),current.updated_at+INTERVAL '1 microsecond')
FROM unnest($1::smallint[],$2::boolean[]) AS input(day_of_week,active)
WHERE current.day_of_week=input.day_of_week`, dayNumbers, activeStates)
	if err != nil {
		return Configuration{}, fmt.Errorf("delivery days replace week: %w", err)
	}
	if command.RowsAffected() != 7 {
		return Configuration{}, ErrInvalidDeliveryDays
	}
	if err = tx.QueryRow(ctx, `UPDATE store_settings
SET updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE id=$1 RETURNING updated_at`, id).Scan(&version); err != nil {
		return Configuration{}, fmt.Errorf("delivery days advance version: %w", err)
	}
	result, err := readDays(ctx, tx, version)
	if err != nil {
		return Configuration{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Configuration{}, fmt.Errorf("delivery days commit write: %w", err)
	}
	return result, nil
}

type configurationQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readConfiguration(ctx context.Context, query configurationQuerier) (Configuration, error) {
	var version time.Time
	if err := query.QueryRow(ctx, `SELECT updated_at FROM store_settings`).Scan(&version); errors.Is(err, pgx.ErrNoRows) {
		return Configuration{}, ErrSettingsMissing
	} else if err != nil {
		return Configuration{}, fmt.Errorf("delivery days read version: %w", err)
	}
	return readDays(ctx, query, version)
}

func readDays(ctx context.Context, query configurationQuerier, version time.Time) (Configuration, error) {
	rows, err := query.Query(ctx, `SELECT day_of_week,active FROM delivery_days ORDER BY day_of_week`)
	if err != nil {
		return Configuration{}, fmt.Errorf("delivery days read week: %w", err)
	}
	defer rows.Close()
	result := Configuration{Version: version, Days: make([]Day, 0, 7)}
	seen := [8]bool{}
	hasActiveDay := false
	for rows.Next() {
		var day Day
		if err = rows.Scan(&day.DayOfWeek, &day.Active); err != nil {
			return Configuration{}, fmt.Errorf("delivery days scan week: %w", err)
		}
		if day.DayOfWeek < 1 || day.DayOfWeek > 7 || seen[day.DayOfWeek] {
			return Configuration{}, ErrInvalidDeliveryDays
		}
		seen[day.DayOfWeek] = true
		hasActiveDay = hasActiveDay || day.Active
		result.Days = append(result.Days, day)
	}
	if err = rows.Err(); err != nil {
		return Configuration{}, fmt.Errorf("delivery days iterate week: %w", err)
	}
	if len(result.Days) != 7 || !hasActiveDay {
		return Configuration{}, ErrInvalidDeliveryDays
	}
	return result, nil
}
