// Package deliverydays administre les jours globaux de livraison Company.
package deliverydays

import "time"

type Day struct {
	DayOfWeek int16
	Active    bool
}

type Configuration struct {
	Version time.Time
	Days    []Day
}

type UpdateInput struct {
	ExpectedVersion time.Time
	Days            []Day
}
