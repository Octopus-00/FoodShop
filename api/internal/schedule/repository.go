package schedule

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (repository *Repository) Get(ctx context.Context) (Schedule, error) {
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Schedule{}, fmt.Errorf("shop schedule begin read: %w", err)
	}
	defer tx.Rollback(ctx)
	result, err := readSchedule(ctx, tx, false)
	if err != nil {
		return Schedule{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Schedule{}, fmt.Errorf("shop schedule commit read: %w", err)
	}
	return result, nil
}

func (repository *Repository) Replace(ctx context.Context, expected time.Time, days []Day) (Schedule, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return Schedule{}, fmt.Errorf("shop schedule begin write: %w", err)
	}
	defer tx.Rollback(ctx)

	// Le verrou du singleton store_settings sérialise les remplacements du
	// planning. Seules les plages store_hours changent : le fuseau et le cutoff
	// restent la configuration métier persistée déjà en place.
	var id int64
	var timezone string
	var version time.Time
	if err = tx.QueryRow(ctx, `SELECT id,timezone,updated_at FROM store_settings FOR UPDATE`).Scan(&id, &timezone, &version); errors.Is(err, pgx.ErrNoRows) {
		return Schedule{}, ErrScheduleMissing
	} else if err != nil {
		return Schedule{}, fmt.Errorf("shop schedule lock settings: %w", err)
	}
	if !version.Equal(expected) {
		return Schedule{}, ErrStaleSchedule
	}
	if _, err = tx.Exec(ctx, `DELETE FROM store_hours`); err != nil {
		return Schedule{}, fmt.Errorf("shop schedule clear ranges: %w", err)
	}
	for _, day := range days {
		for _, value := range day.Ranges {
			if _, err = tx.Exec(ctx, `INSERT INTO store_hours(day_of_week,open_time,close_time) VALUES($1,$2::time,$3::time)`, day.DayOfWeek, value.Start, value.End); err != nil {
				return Schedule{}, fmt.Errorf("shop schedule insert range: %w", err)
			}
		}
	}
	if err = tx.QueryRow(ctx, `UPDATE store_settings SET updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=$1 RETURNING updated_at`, id).Scan(&version); err != nil {
		return Schedule{}, fmt.Errorf("shop schedule advance version: %w", err)
	}
	result, err := readRanges(ctx, tx, timezone, version)
	if err != nil {
		return Schedule{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Schedule{}, fmt.Errorf("shop schedule commit write: %w", err)
	}
	return result, nil
}

type scheduleQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readSchedule(ctx context.Context, query scheduleQuerier, lock bool) (Schedule, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	var timezone string
	var version time.Time
	if err := query.QueryRow(ctx, `SELECT timezone,updated_at FROM store_settings`+suffix).Scan(&timezone, &version); errors.Is(err, pgx.ErrNoRows) {
		return Schedule{}, ErrScheduleMissing
	} else if err != nil {
		return Schedule{}, fmt.Errorf("shop schedule read settings: %w", err)
	}
	return readRanges(ctx, query, timezone, version)
}

func readRanges(ctx context.Context, query scheduleQuerier, timezone string, version time.Time) (Schedule, error) {
	result := Schedule{Timezone: timezone, Version: version, Days: make([]Day, 7)}
	for index := range result.Days {
		result.Days[index] = Day{DayOfWeek: int16(index + 1), Ranges: []Range{}}
	}
	rows, err := query.Query(ctx, `SELECT day_of_week,open_time::text,close_time::text FROM store_hours ORDER BY day_of_week,open_time`)
	if err != nil {
		return Schedule{}, fmt.Errorf("shop schedule read ranges: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var day int16
		var start, end string
		if err = rows.Scan(&day, &start, &end); err != nil {
			return Schedule{}, fmt.Errorf("shop schedule scan range: %w", err)
		}
		if day < 1 || day > 7 {
			return Schedule{}, errors.New("shop schedule contains invalid day")
		}
		start, okStart := publicTime(start, false)
		end, okEnd := publicTime(end, true)
		if !okStart || !okEnd {
			return Schedule{}, errors.New("shop schedule contains unsupported precision")
		}
		result.Days[day-1].Ranges = append(result.Days[day-1].Ranges, Range{Start: start, End: end})
	}
	if err = rows.Err(); err != nil {
		return Schedule{}, fmt.Errorf("shop schedule iterate ranges: %w", err)
	}
	return result, nil
}

func publicTime(value string, allowMidnightEnd bool) (string, bool) {
	if strings.HasSuffix(value, ":00") {
		value = strings.TrimSuffix(value, ":00")
	}
	_, valid := parseTime(value, allowMidnightEnd)
	return value, valid
}
