package deliveryexceptions

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidInput = errors.New("invalid delivery exception")
	ErrDateExists   = errors.New("delivery exception date exists")
	ErrStale        = errors.New("stale delivery exception")
	ErrNotFound     = errors.New("delivery exception not found")
)

type Store interface {
	List(context.Context) ([]Exception, error)
	Create(context.Context, time.Time, bool, *string) (Exception, error)
	Update(context.Context, int64, time.Time, bool, *string, time.Time) (Exception, error)
	Delete(context.Context, int64, time.Time) error
}

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

func (service *Service) List(ctx context.Context) ([]Exception, error) {
	return service.store.List(ctx)
}

func (service *Service) Create(ctx context.Context, input CreateInput) (Exception, error) {
	date, reason, err := validate(input.ExceptionDate, input.Reason)
	if err != nil {
		return Exception{}, err
	}
	return service.store.Create(ctx, date, input.Available, reason)
}

func (service *Service) Update(ctx context.Context, input UpdateInput) (Exception, error) {
	if input.ID <= 0 || input.ExpectedUpdatedAt.IsZero() {
		return Exception{}, ErrInvalidInput
	}
	date, reason, err := validate(input.ExceptionDate, input.Reason)
	if err != nil {
		return Exception{}, err
	}
	return service.store.Update(ctx, input.ID, date, input.Available, reason, input.ExpectedUpdatedAt)
}

func (service *Service) Delete(ctx context.Context, input DeleteInput) error {
	if input.ID <= 0 || input.ExpectedUpdatedAt.IsZero() {
		return ErrInvalidInput
	}
	return service.store.Delete(ctx, input.ID, input.ExpectedUpdatedAt)
}

func validate(rawDate string, rawReason *string) (time.Time, *string, error) {
	// Une exception vise une date civile du calendrier de livraison, sans heure
	// ni instant UTC. Le calcul Orders l'interprétera dans le fuseau persistant et
	// lui donnera priorité sur le weekday régulier de cette date.
	date, err := time.Parse("2006-01-02", rawDate)
	if err != nil || date.Year() < 1 || date.Format("2006-01-02") != rawDate {
		return time.Time{}, nil, ErrInvalidInput
	}
	if rawReason == nil {
		return date, nil, nil
	}
	reason := strings.TrimSpace(*rawReason)
	if reason == "" {
		return date, nil, nil
	}
	if !utf8.ValidString(reason) || utf8.RuneCountInString(reason) > 500 {
		return time.Time{}, nil, ErrInvalidInput
	}
	return date, &reason, nil
}
