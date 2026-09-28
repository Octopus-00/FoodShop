package orders

import (
	"context"
	"time"

	"foodshop/api/internal/packaging"
)

// AdminOrderDeliveredMarker est la frontière minimale utilisée par le Handler HTTP.
type AdminOrderDeliveredMarker interface {
	MarkOrderDelivered(context.Context, int64, int64, AdminOrderDeliveredRequest) error
}

type DeliveredPackaging struct {
	PackagingTypeID   int64
	DeliveredQuantity int64
	ReturnedQuantity  int64
}

type AdminOrderDeliveredRequest struct {
	ExpectedUpdatedAt time.Time
	PackagingProvided bool
	Packaging         []DeliveredPackaging
}

type AdminOrderDeliveredService struct {
	transactions Transactor
	now          func() time.Time
}

func NewAdminOrderDeliveredService(transactions Transactor) *AdminOrderDeliveredService {
	return &AdminOrderDeliveredService{transactions: transactions, now: time.Now}
}

// MarkOrderDelivered effectue l'unique transition DELIVERY vers DELIVERED.
// Pour une Company, les snapshots de consignes de l'Invoice et les mouvements
// Packaging DELIVERY/RETURN appartiennent à la même transaction que le statut
// et l'événement. Une Order Individual refuse ce bilan de consignes.
func (service *AdminOrderDeliveredService) MarkOrderDelivered(ctx context.Context, actorID, orderID int64, request AdminOrderDeliveredRequest) error {
	if actorID <= 0 || orderID <= 0 || request.ExpectedUpdatedAt.IsZero() || invalidDeliveredPackagingShape(request.Packaging) {
		return ErrMalformedOrder
	}
	logicalNow := service.now().UTC()
	return service.transactions.WithinTransaction(ctx, func(store *TransactionStore) error {
		order, err := store.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status != OrderStatusDelivery {
			return ErrInvalidOrderTransition
		}
		if !order.UpdatedAt.Equal(request.ExpectedUpdatedAt) {
			return ErrStaleOrder
		}
		if !logicalNow.After(order.UpdatedAt) {
			logicalNow = order.UpdatedAt.Add(time.Microsecond)
		}
		if order.CompanyID == nil {
			if request.PackagingProvided {
				return ErrInvalidPackaging
			}
		} else {
			if !request.PackagingProvided {
				return ErrInvalidPackaging
			}
			invoiceID, err := store.FindAuthoritativeInvoiceID(ctx, orderID)
			if err != nil {
				return err
			}
			types, err := store.LockActivePackagingTypes(ctx)
			if err != nil {
				return err
			}
			ordered, err := matchDeliveredPackaging(types, request.Packaging)
			if err != nil {
				return err
			}
			for index, item := range ordered {
				typeSnapshot := types[index]
				if err := store.InsertInvoicePackagingLine(ctx, invoiceID, typeSnapshot, item); err != nil {
					return err
				}
				if item.DeliveredQuantity > 0 {
					if err := store.InsertPackagingMovement(ctx, *order.CompanyID, orderID, item.PackagingTypeID, "DELIVERY", item.DeliveredQuantity, actorID, logicalNow); err != nil {
						return err
					}
				}
				if item.ReturnedQuantity > 0 {
					if err := store.InsertPackagingMovement(ctx, *order.CompanyID, orderID, item.PackagingTypeID, "RETURN", -item.ReturnedQuantity, actorID, logicalNow); err != nil {
						return err
					}
				}
			}
		}
		if err := store.SetOrderDelivered(ctx, orderID, logicalNow); err != nil {
			return err
		}
		_, err = store.InsertOrderEventAt(ctx, orderID, OrderEventDelivered, actorID, logicalNow)
		return err
	})
}

func invalidDeliveredPackagingShape(items []DeliveredPackaging) bool {
	seen := make(map[int64]struct{}, len(items))
	for _, item := range items {
		if item.PackagingTypeID <= 0 || item.DeliveredQuantity < 0 || item.ReturnedQuantity < 0 {
			return true
		}
		if _, duplicate := seen[item.PackagingTypeID]; duplicate {
			return true
		}
		seen[item.PackagingTypeID] = struct{}{}
	}
	return false
}

func matchDeliveredPackaging(types []packaging.Type, items []DeliveredPackaging) ([]DeliveredPackaging, error) {
	if len(types) != len(items) {
		return nil, ErrInvalidPackaging
	}
	byID := make(map[int64]DeliveredPackaging, len(items))
	for _, item := range items {
		byID[item.PackagingTypeID] = item
	}
	ordered := make([]DeliveredPackaging, len(types))
	for index, itemType := range types {
		item, exists := byID[itemType.ID]
		if !exists {
			return nil, ErrInvalidPackaging
		}
		ordered[index] = item
	}
	return ordered, nil
}
