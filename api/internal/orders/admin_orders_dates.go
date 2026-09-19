package orders

import (
	"fmt"
	"time"
)

const adminOrdersTimezone = "Europe/Zurich"

// Dates are civil days in Zurich; the upper SQL bound is the next local midnight.
func adminOrderDateBounds(from, to string) (*time.Time, *time.Time, error) {
	if from == "" && to == "" {
		return nil, nil, nil
	}
	location, err := time.LoadLocation(adminOrdersTimezone)
	if err != nil {
		return nil, nil, fmt.Errorf("load admin orders timezone: %w", err)
	}
	parse := func(value string) (time.Time, error) {
		if len(value) != 10 || value[4] != '-' || value[7] != '-' {
			return time.Time{}, ErrInvalidAdminOrderFilter
		}
		for index, character := range []byte(value) {
			if index == 4 || index == 7 {
				continue
			}
			if character < '0' || character > '9' {
				return time.Time{}, ErrInvalidAdminOrderFilter
			}
		}
		day, err := time.ParseInLocation("2006-01-02", value, location)
		if err != nil || day.Year() == 0 || day.Format("2006-01-02") != value {
			return time.Time{}, ErrInvalidAdminOrderFilter
		}
		return day, nil
	}
	var start, end *time.Time
	if from != "" {
		day, err := parse(from)
		if err != nil {
			return nil, nil, err
		}
		start = &day
	}
	if to != "" {
		day, err := parse(to)
		if err != nil {
			return nil, nil, err
		}
		next := day.AddDate(0, 0, 1)
		end = &next
	}
	if from != "" && to != "" && from > to {
		return nil, nil, ErrInvalidAdminOrderFilter
	}
	return start, end, nil
}
