// Package schedule porte le planning hebdomadaire global du Shop Company.
package schedule

import "time"

type Range struct {
	Start string
	End   string
}

type Day struct {
	DayOfWeek int16
	Ranges    []Range
}

type Schedule struct {
	Timezone string
	Version  time.Time
	Days     []Day
}

type UpdateInput struct {
	ExpectedVersion time.Time
	Days            []Day
}
