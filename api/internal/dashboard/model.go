package dashboard

import (
	"context"
	"time"
)

type Summary struct {
	PendingOrders, ActiveProducts, CriticalStockProducts, ActivePromotions, ActiveUsers int64
}

type RecentOrder struct {
	ID                                                                    int64
	OrderNumber, CustomerDisplayName, CustomerType, TotalTTCCents, Status string
	CreatedAt                                                             time.Time
}

type StatusCount struct {
	Status string
	Count  int64
}

type CriticalStockProduct struct {
	ID                                  int64
	Reference, Name, Unit, MinimumStock string
	Quantity                            *string
}

type Dashboard struct {
	Summary        Summary
	RecentOrders   []RecentOrder
	OrdersByStatus []StatusCount
	CriticalStock  []CriticalStockProduct
}

type Reader interface {
	Load(context.Context, time.Time) (Dashboard, error)
}
