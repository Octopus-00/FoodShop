package orders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// DeliveryConfigurationQuerier est la frontière SQL minimale requise pour
// charger la configuration de livraison depuis une transaction existante.
type DeliveryConfigurationQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

const loadStoreSettingsSQL = `SELECT timezone, company_order_cutoff::text
FROM store_settings
ORDER BY id
LIMIT 2;`

const loadDeliveryDaysSQL = `SELECT day_of_week, active
FROM delivery_days
ORDER BY day_of_week;`

const loadDeliveryDateExceptionsSQL = `SELECT exception_date::text, available
FROM delivery_date_exceptions
WHERE exception_date BETWEEN $1 AND $2
ORDER BY exception_date;`

// LoadDeliveryConfiguration lit un snapshot de configuration au moyen de la
// transaction courante. fromDate désigne la première date locale pertinente.
func (store *TransactionStore) LoadDeliveryConfiguration(
	ctx context.Context,
	fromDate time.Time,
) (DeliveryConfiguration, error) {
	return LoadDeliveryConfiguration(ctx, store.db, fromDate)
}

// LoadDeliveryConfiguration lit l'unique configuration de livraison au moyen
// du querier fourni. fromDate désigne la première date locale pertinente.
func LoadDeliveryConfiguration(
	ctx context.Context,
	db DeliveryConfigurationQuerier,
	fromDate time.Time,
) (DeliveryConfiguration, error) {
	configuration, err := loadStoreSettings(ctx, db)
	if err != nil {
		return DeliveryConfiguration{}, err
	}
	if err := loadDeliveryDays(ctx, db, &configuration); err != nil {
		return DeliveryConfiguration{}, err
	}
	if err := loadDeliveryDateExceptions(ctx, db, fromDate, &configuration); err != nil {
		return DeliveryConfiguration{}, err
	}
	if _, err := validateDeliveryConfiguration(configuration); err != nil {
		return DeliveryConfiguration{}, err
	}
	return configuration, nil
}

func loadStoreSettings(ctx context.Context, db DeliveryConfigurationQuerier) (DeliveryConfiguration, error) {
	rows, err := db.Query(ctx, loadStoreSettingsSQL)
	if err != nil {
		return DeliveryConfiguration{}, newDeliveryRepositoryFailure("load store settings", err)
	}
	defer rows.Close()

	settings := make([]DeliveryConfiguration, 0, 2)
	for rows.Next() {
		var timezone, cutoffText string
		if err := rows.Scan(&timezone, &cutoffText); err != nil {
			return DeliveryConfiguration{}, newDeliveryRepositoryFailure("scan store settings", err)
		}
		cutoff, err := parseLocalTime(cutoffText)
		if err != nil {
			return DeliveryConfiguration{}, ErrInvalidDeliveryConfiguration
		}
		settings = append(settings, DeliveryConfiguration{Timezone: timezone, CompanyOrderCutoff: cutoff})
	}
	if err := rows.Err(); err != nil {
		return DeliveryConfiguration{}, newDeliveryRepositoryFailure("read store settings", err)
	}
	if len(settings) == 0 {
		return DeliveryConfiguration{}, ErrDeliveryConfigurationMissing
	}
	if len(settings) != 1 {
		return DeliveryConfiguration{}, ErrInvalidDeliveryConfiguration
	}
	if _, err := time.LoadLocation(settings[0].Timezone); err != nil {
		return DeliveryConfiguration{}, ErrInvalidDeliveryConfiguration
	}
	return settings[0], nil
}

func loadDeliveryDays(
	ctx context.Context,
	db DeliveryConfigurationQuerier,
	configuration *DeliveryConfiguration,
) error {
	rows, err := db.Query(ctx, loadDeliveryDaysSQL)
	if err != nil {
		return newDeliveryRepositoryFailure("load delivery days", err)
	}
	defer rows.Close()
	for rows.Next() {
		var day int16
		var active bool
		if err := rows.Scan(&day, &active); err != nil {
			return newDeliveryRepositoryFailure("scan delivery day", err)
		}
		if day < 1 || day > 7 {
			return ErrInvalidDeliveryConfiguration
		}
		configuration.ActiveWeekdays[day-1] = active
	}
	if err := rows.Err(); err != nil {
		return newDeliveryRepositoryFailure("read delivery days", err)
	}
	return nil
}

func loadDeliveryDateExceptions(
	ctx context.Context,
	db DeliveryConfigurationQuerier,
	fromDate time.Time,
	configuration *DeliveryConfiguration,
) error {
	location, err := time.LoadLocation(configuration.Timezone)
	if err != nil {
		return ErrInvalidDeliveryConfiguration
	}
	fromDateText := fromDate.In(location).Format("2006-01-02")
	throughDateText := fromDate.In(location).AddDate(0, 0, maxDeliverySearchDays).Format("2006-01-02")
	rows, err := db.Query(ctx, loadDeliveryDateExceptionsSQL, fromDateText, throughDateText)
	if err != nil {
		return newDeliveryRepositoryFailure("load delivery date exceptions", err)
	}
	defer rows.Close()
	for rows.Next() {
		var dateText string
		var available bool
		if err := rows.Scan(&dateText, &available); err != nil {
			return newDeliveryRepositoryFailure("scan delivery date exception", err)
		}
		date, err := time.ParseInLocation("2006-01-02", dateText, location)
		if err != nil {
			return ErrInvalidDeliveryConfiguration
		}
		configuration.DeliveryDateExceptions = append(configuration.DeliveryDateExceptions, DeliveryDateException{
			Date: date, Available: available,
		})
	}
	if err := rows.Err(); err != nil {
		return newDeliveryRepositoryFailure("read delivery date exceptions", err)
	}
	return nil
}

func parseLocalTime(value string) (LocalTime, error) {
	parsed, err := time.Parse("15:04:05.999999", value)
	if err != nil {
		return LocalTime{}, err
	}
	return LocalTime{microsecondsSinceMidnight: localTimeMicroseconds(parsed)}, nil
}

type deliveryRepositoryFailure struct {
	operation string
	cause     error
}

func (failure deliveryRepositoryFailure) Error() string {
	return fmt.Sprintf("orders delivery repository: %s failed", failure.operation)
}

func (failure deliveryRepositoryFailure) Unwrap() error { return failure.cause }

func newDeliveryRepositoryFailure(operation string, cause error) error {
	if errors.Is(cause, ErrDeliveryConfigurationMissing) || errors.Is(cause, ErrInvalidDeliveryConfiguration) {
		return cause
	}
	return deliveryRepositoryFailure{operation: operation, cause: cause}
}
