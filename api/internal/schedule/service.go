package schedule

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"time"
)

var (
	ErrInvalidSchedule = errors.New("invalid shop schedule")
	ErrStaleSchedule   = errors.New("stale shop schedule")
	ErrScheduleMissing = errors.New("shop schedule settings missing")
	timePattern        = regexp.MustCompile(`^(\d{2}):(\d{2})$`)
)

type Store interface {
	Get(context.Context) (Schedule, error)
	Replace(context.Context, time.Time, []Day) (Schedule, error)
}

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

func (service *Service) Get(ctx context.Context) (Schedule, error) {
	return service.store.Get(ctx)
}

func (service *Service) Update(ctx context.Context, input UpdateInput) (Schedule, error) {
	// Le Shop Schedule est une semaine globale, pas une propriété de Company.
	// ExpectedVersion protège le remplacement intégral contre une autre édition.
	if input.ExpectedVersion.IsZero() {
		return Schedule{}, ErrInvalidSchedule
	}
	days, err := validateAndSort(input.Days)
	if err != nil {
		return Schedule{}, err
	}
	return service.store.Replace(ctx, input.ExpectedVersion, days)
}

func validateAndSort(input []Day) ([]Day, error) {
	// Une journée sans plage est fermée. Plusieurs plages sont admises, mais
	// triées puis refusées si elles se chevauchent ou se touchent ; 24:00 n'est
	// accepté que comme borne de fin.
	if len(input) != 7 {
		return nil, ErrInvalidSchedule
	}
	result := make([]Day, 7)
	seen := [8]bool{}
	for _, day := range input {
		if day.DayOfWeek < 1 || day.DayOfWeek > 7 || seen[day.DayOfWeek] {
			return nil, ErrInvalidSchedule
		}
		seen[day.DayOfWeek] = true
		ranges := append([]Range(nil), day.Ranges...)
		sort.Slice(ranges, func(i, j int) bool { return ranges[i].Start < ranges[j].Start })
		previousEnd := -1
		for _, current := range ranges {
			start, ok := parseTime(current.Start, false)
			if !ok {
				return nil, ErrInvalidSchedule
			}
			end, ok := parseTime(current.End, true)
			if !ok || start >= end || start <= previousEnd {
				return nil, ErrInvalidSchedule
			}
			previousEnd = end
		}
		result[day.DayOfWeek-1] = Day{DayOfWeek: day.DayOfWeek, Ranges: ranges}
	}
	return result, nil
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
