package shopexceptions

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxRanges = 16

var (
	ErrInvalidInput = errors.New("invalid company shop exception")
	ErrDateExists   = errors.New("company shop exception date exists")
	ErrStale        = errors.New("stale company shop exception")
	ErrNotFound     = errors.New("company shop exception not found")
	timePattern     = regexp.MustCompile(`^(\d{2}):(\d{2})$`)
)

type Store interface {
	List(context.Context) ([]Exception, error)
	Create(context.Context, time.Time, *string, []Range) (Exception, error)
	Update(context.Context, int64, time.Time, *string, []Range, time.Time) (Exception, error)
	Delete(context.Context, int64, time.Time) error
}

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

func (service *Service) List(ctx context.Context) ([]Exception, error) {
	return service.store.List(ctx)
}

func (service *Service) Create(ctx context.Context, input CreateInput) (Exception, error) {
	date, reason, ranges, err := validate(input.ExceptionDate, input.Reason, input.Ranges)
	if err != nil {
		return Exception{}, err
	}
	return service.store.Create(ctx, date, reason, ranges)
}

func (service *Service) Update(ctx context.Context, input UpdateInput) (Exception, error) {
	if input.ID <= 0 || input.ExpectedUpdatedAt.IsZero() {
		return Exception{}, ErrInvalidInput
	}
	date, reason, ranges, err := validate(input.ExceptionDate, input.Reason, input.Ranges)
	if err != nil {
		return Exception{}, err
	}
	return service.store.Update(ctx, input.ID, date, reason, ranges, input.ExpectedUpdatedAt)
}

func (service *Service) Delete(ctx context.Context, input DeleteInput) error {
	if input.ID <= 0 || input.ExpectedUpdatedAt.IsZero() {
		return ErrInvalidInput
	}
	return service.store.Delete(ctx, input.ID, input.ExpectedUpdatedAt)
}

func validate(rawDate string, rawReason *string, input []Range) (time.Time, *string, []Range, error) {
	// La date est civile et sera interprétée dans le fuseau global du Shop. La
	// présence de l'exception remplace toute la journée récurrente ; zéro plage
	// signifie donc fermé, tandis que les plages fournies décrivent l'ouverture.
	date, err := time.Parse("2006-01-02", rawDate)
	if err != nil || date.Year() < 1 || date.Format("2006-01-02") != rawDate || len(input) > MaxRanges {
		return time.Time{}, nil, nil, ErrInvalidInput
	}
	reason := normalizeReason(rawReason)
	if reason != nil && (!utf8.ValidString(*reason) || utf8.RuneCountInString(*reason) > 500) {
		return time.Time{}, nil, nil, ErrInvalidInput
	}
	ranges := append([]Range(nil), input...)
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].Start == ranges[j].Start {
			return ranges[i].End < ranges[j].End
		}
		return ranges[i].Start < ranges[j].Start
	})
	previousEnd := -1
	for _, current := range ranges {
		start, ok := parseTime(current.Start, false)
		if !ok {
			return time.Time{}, nil, nil, ErrInvalidInput
		}
		end, ok := parseTime(current.End, true)
		if !ok || start >= end || start <= previousEnd {
			return time.Time{}, nil, nil, ErrInvalidInput
		}
		previousEnd = end
	}
	return date, reason, ranges, nil
}

func normalizeReason(raw *string) *string {
	if raw == nil {
		return nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil
	}
	return &value
}

func parseTime(value string, allowMidnightEnd bool) (int, bool) {
	parts := timePattern.FindStringSubmatch(value)
	if parts == nil {
		return 0, false
	}
	hour, _ := strconv.Atoi(parts[1])
	minute, _ := strconv.Atoi(parts[2])
	if minute > 59 || hour > 23 {
		if allowMidnightEnd && hour == 24 && minute == 0 {
			return 24 * 60, true
		}
		return 0, false
	}
	return hour*60 + minute, true
}
