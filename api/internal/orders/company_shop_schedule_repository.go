package orders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"foodshop/api/internal/schedule"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const loadCompanyShopDaySQL = `SELECT settings.timezone,
       hours.open_time::text,
       hours.close_time::text
FROM store_settings AS settings
LEFT JOIN store_hours AS hours
  ON hours.day_of_week = EXTRACT(ISODOW FROM ($1::timestamptz AT TIME ZONE settings.timezone))::SMALLINT
ORDER BY settings.id, hours.open_time;`

type companyShopDay struct {
	Timezone string
	Ranges   []schedule.Range
}

// LoadCompanyShopDay lit le fuseau et les seules plages du jour local dans une
// unique requête SQL. Le snapshot de statement empêche de mélanger deux
// versions du planning lors d'un PUT Admin concurrent.
func (store *TransactionStore) LoadCompanyShopDay(ctx context.Context, logicalNow time.Time) (companyShopDay, error) {
	rows, err := store.db.Query(ctx, loadCompanyShopDaySQL, logicalNow)
	if err != nil {
		return companyShopDay{}, newCompanyShopScheduleRepositoryFailure("load day", err)
	}
	defer rows.Close()

	result := companyShopDay{Ranges: []schedule.Range{}}
	foundSettings := false
	for rows.Next() {
		var timezone string
		var start, end pgtype.Text
		if err = rows.Scan(&timezone, &start, &end); err != nil {
			return companyShopDay{}, newCompanyShopScheduleRepositoryFailure("scan day", err)
		}
		if foundSettings && timezone != result.Timezone {
			return companyShopDay{}, ErrInvalidDeliveryConfiguration
		}
		foundSettings = true
		result.Timezone = timezone
		if start.Valid != end.Valid {
			return companyShopDay{}, ErrInvalidDeliveryConfiguration
		}
		if start.Valid {
			result.Ranges = append(result.Ranges, schedule.Range{Start: start.String, End: end.String})
		}
	}
	if err = rows.Err(); err != nil {
		return companyShopDay{}, newCompanyShopScheduleRepositoryFailure("read day", err)
	}
	if !foundSettings {
		return companyShopDay{}, ErrDeliveryConfigurationMissing
	}
	return result, nil
}

type companyShopScheduleRepositoryFailure struct {
	operation string
	cause     error
}

func (failure companyShopScheduleRepositoryFailure) Error() string {
	return fmt.Sprintf("orders company shop schedule repository: %s failed", failure.operation)
}

func (failure companyShopScheduleRepositoryFailure) Unwrap() error { return failure.cause }

func newCompanyShopScheduleRepositoryFailure(operation string, cause error) error {
	if errors.Is(cause, pgx.ErrNoRows) {
		return ErrDeliveryConfigurationMissing
	}
	return companyShopScheduleRepositoryFailure{operation: operation, cause: cause}
}
