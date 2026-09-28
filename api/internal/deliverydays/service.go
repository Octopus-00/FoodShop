package deliverydays

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalidDeliveryDays = errors.New("invalid delivery days")
	ErrStaleDeliveryDays   = errors.New("stale delivery days")
	ErrSettingsMissing     = errors.New("store settings missing")
)

type Store interface {
	Get(context.Context) (Configuration, error)
	Replace(context.Context, time.Time, []Day) (Configuration, error)
}

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

func (service *Service) Get(ctx context.Context) (Configuration, error) {
	return service.store.Get(ctx)
}

func (service *Service) Update(ctx context.Context, input UpdateInput) (Configuration, error) {
	// Delivery Days répond à « quel jour livrer ? », indépendamment du Shop
	// Schedule qui décide si une commande peut être passée maintenant. La version
	// garantit que l'Admin remplace bien la semaine qu'il a observée.
	if input.ExpectedVersion.IsZero() {
		return Configuration{}, ErrInvalidDeliveryDays
	}
	days, err := validateDays(input.Days)
	if err != nil {
		return Configuration{}, err
	}
	return service.store.Replace(ctx, input.ExpectedVersion, days)
}

func validateDays(input []Day) ([]Day, error) {
	if len(input) != 7 {
		return nil, ErrInvalidDeliveryDays
	}
	result := make([]Day, 7)
	seen := [8]bool{}
	active := false
	for _, day := range input {
		if day.DayOfWeek < 1 || day.DayOfWeek > 7 || seen[day.DayOfWeek] {
			return nil, ErrInvalidDeliveryDays
		}
		seen[day.DayOfWeek] = true
		result[day.DayOfWeek-1] = day
		active = active || day.Active
	}
	if !active {
		return nil, ErrInvalidDeliveryDays
	}
	return result, nil
}
