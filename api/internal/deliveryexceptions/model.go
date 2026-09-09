// Package deliveryexceptions administre les décisions datées du calendrier de livraison.
package deliveryexceptions

import "time"

type Exception struct {
	ID            int64
	ExceptionDate time.Time
	Available     bool
	Reason        *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type CreateInput struct {
	ExceptionDate string
	Available     bool
	Reason        *string
}

type UpdateInput struct {
	ID                int64
	ExceptionDate     string
	Available         bool
	Reason            *string
	ExpectedUpdatedAt time.Time
}

type DeleteInput struct {
	ID                int64
	ExpectedUpdatedAt time.Time
}
