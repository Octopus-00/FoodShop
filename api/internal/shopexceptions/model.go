// Package shopexceptions administre les exceptions datées d'ouverture du Shop Company.
package shopexceptions

import "time"

type Range struct {
	Start string
	End   string
}

type Exception struct {
	ID            int64
	ExceptionDate time.Time
	Reason        *string
	Ranges        []Range
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type CreateInput struct {
	ExceptionDate string
	Reason        *string
	Ranges        []Range
}

type UpdateInput struct {
	ID                int64
	ExceptionDate     string
	Reason            *string
	Ranges            []Range
	ExpectedUpdatedAt time.Time
}

type DeleteInput struct {
	ID                int64
	ExpectedUpdatedAt time.Time
}
