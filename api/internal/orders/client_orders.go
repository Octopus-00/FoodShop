package orders

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalidClientOrderFilter = errors.New("invalid client order filter")
	ErrClientOrdersForbidden    = errors.New("client orders forbidden")
)

// ClientOrderIdentity contient uniquement les faits de session nécessaires à
// la sélection de la règle d'ownership. Les permissions Employee courantes ne
// font volontairement pas partie de cette lecture historique.
type ClientOrderIdentity struct {
	UserID       int64
	Role         string
	CustomerType string
}

type clientOrderScope uint8

const (
	clientOrdersByCustomer clientOrderScope = iota + 1
	clientOrdersByCompanyMainAccount
	clientOrdersByCreator
)

type clientOrderOwnership struct {
	Scope  clientOrderScope
	UserID int64
}

type ClientOrderFilter struct {
	Page  int
	Limit int
}

type ClientOrderSummary struct {
	ID                  int64
	OrderNumber         string
	CreatedAt           time.Time
	PlannedDeliveryDate time.Time
	Status              OrderStatus
	PaymentMode         PaymentMode
	PaymentStatus       PaymentStatus
	TotalTTC            Cents
}

type ClientOrderPage struct {
	Items []ClientOrderSummary
	Page  int
	Limit int
	Total int64
}

type PublicOrderEvent struct {
	EventType OrderEventType
	CreatedAt time.Time
}

type ClientOrderDetail struct {
	Order  Order
	Items  []OrderItem
	Events []PublicOrderEvent
}

type ClientOrderStore interface {
	ListClientOrders(context.Context, clientOrderOwnership, ClientOrderFilter) (ClientOrderPage, error)
	FindClientOrder(context.Context, clientOrderOwnership, int64) (ClientOrderDetail, error)
}

type ClientOrderService struct{ store ClientOrderStore }

func NewClientOrderService(store ClientOrderStore) *ClientOrderService {
	return &ClientOrderService{store: store}
}

func (service *ClientOrderService) List(
	ctx context.Context,
	identity ClientOrderIdentity,
	filter ClientOrderFilter,
) (ClientOrderPage, error) {
	ownership, err := clientOwnership(identity)
	if err != nil {
		return ClientOrderPage{}, err
	}
	return service.store.ListClientOrders(ctx, ownership, filter)
}

func (service *ClientOrderService) Get(
	ctx context.Context,
	identity ClientOrderIdentity,
	orderID int64,
) (ClientOrderDetail, error) {
	ownership, err := clientOwnership(identity)
	if err != nil {
		return ClientOrderDetail{}, err
	}
	return service.store.FindClientOrder(ctx, ownership, orderID)
}

func clientOwnership(identity ClientOrderIdentity) (clientOrderOwnership, error) {
	if identity.UserID <= 0 {
		return clientOrderOwnership{}, ErrClientOrdersForbidden
	}
	switch {
	case identity.Role == "USER" && identity.CustomerType == "INDIVIDUAL":
		return clientOrderOwnership{Scope: clientOrdersByCustomer, UserID: identity.UserID}, nil
	case identity.Role == "USER" && identity.CustomerType == "COMPANY":
		return clientOrderOwnership{Scope: clientOrdersByCompanyMainAccount, UserID: identity.UserID}, nil
	case identity.Role == "EMPLOYEE":
		return clientOrderOwnership{Scope: clientOrdersByCreator, UserID: identity.UserID}, nil
	default:
		return clientOrderOwnership{}, ErrClientOrdersForbidden
	}
}
