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

const loadCompanyShopDaySQL = `WITH local_shop_day AS (
    SELECT settings.id AS settings_id,
           settings.timezone,
           EXTRACT(ISODOW FROM ($1::timestamptz AT TIME ZONE settings.timezone))::SMALLINT AS day_of_week,
           exception.id AS exception_id
    FROM store_settings AS settings
    LEFT JOIN company_shop_date_exceptions AS exception
      ON exception.exception_date = ($1::timestamptz AT TIME ZONE settings.timezone)::DATE
)
SELECT day.timezone,
       effective.open_time::text,
       effective.close_time::text
FROM local_shop_day AS day
LEFT JOIN LATERAL (
    SELECT special.open_time,
           special.close_time
    FROM company_shop_date_exception_ranges AS special
    WHERE special.exception_id = day.exception_id

    UNION ALL

    SELECT weekly.open_time,
           weekly.close_time
    FROM store_hours AS weekly
    WHERE day.exception_id IS NULL
      AND weekly.day_of_week = day.day_of_week
) AS effective ON TRUE
ORDER BY day.settings_id, effective.open_time;`

type CompanyShopDay struct {
	Timezone string
	Ranges   []schedule.Range
}

// Alias privé conservé pour les doubles unitaires historiques du Checkout.
type companyShopDay = CompanyShopDay

// LoadCompanyShopDay lit le fuseau et les plages effectives de la date locale
// dans une requête unique. Un parent d'exception, même sans plage, remplace le
// planning hebdomadaire. Le snapshot de statement empêche de combiner deux
// versions concurrentes de ces calendriers.
func (store *TransactionStore) LoadCompanyShopDay(ctx context.Context, logicalNow time.Time) (CompanyShopDay, error) {
	return LoadCompanyShopDay(ctx, store.db, logicalNow)
}

// LoadCompanyShopDay est la lecture partagée par Checkout et la frontière
// Shop/Catalogue. Elle évite deux interprétations concurrentes du calendrier.
func LoadCompanyShopDay(ctx context.Context, db interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, logicalNow time.Time) (CompanyShopDay, error) {
	rows, err := db.Query(ctx, loadCompanyShopDaySQL, logicalNow)
	if err != nil {
		return CompanyShopDay{}, newCompanyShopScheduleRepositoryFailure("load day", err)
	}
	defer rows.Close()

	result := CompanyShopDay{Ranges: []schedule.Range{}}
	foundSettings := false
	for rows.Next() {
		var timezone string
		var start, end pgtype.Text
		if err = rows.Scan(&timezone, &start, &end); err != nil {
			return CompanyShopDay{}, newCompanyShopScheduleRepositoryFailure("scan day", err)
		}
		if foundSettings && timezone != result.Timezone {
			return CompanyShopDay{}, ErrInvalidDeliveryConfiguration
		}
		foundSettings = true
		result.Timezone = timezone
		if start.Valid != end.Valid {
			return CompanyShopDay{}, ErrInvalidDeliveryConfiguration
		}
		if start.Valid {
			result.Ranges = append(result.Ranges, schedule.Range{Start: start.String, End: end.String})
		}
	}
	if err = rows.Err(); err != nil {
		return CompanyShopDay{}, newCompanyShopScheduleRepositoryFailure("read day", err)
	}
	if !foundSettings {
		return CompanyShopDay{}, ErrDeliveryConfigurationMissing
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
