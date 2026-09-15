package claims

import (
	"context"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/orders"
)

type CreationStore interface {
	LockAdmin(context.Context, int64) error
	LockOrder(context.Context, int64) (orders.OrderStatus, error)
	LockOrderItem(context.Context, int64, int64) (LockedOrderItem, error)
	CheckClaimCapacity(context.Context, int64, orders.Quantity, orders.Quantity) (bool, error)
	InsertClaim(context.Context, CreateClaimRecord) (Claim, error)
	InsertClaimEvent(context.Context, CreateClaimEventRecord) (ClaimEvent, error)
}

type Transactor interface {
	WithinTransaction(context.Context, func(CreationStore) error) error
}

type Reader interface {
	ListClaims(context.Context, ClaimFilter) (ClaimPage, error)
	GetClaim(context.Context, int64) (ClaimDetail, error)
	ListClaimEvents(context.Context, int64) ([]ClaimEvent, error)
}

type LockedOrderItem struct {
	Quantity    orders.Quantity
	ProductUnit string
}

type CreateClaimRecord struct {
	OrderID              int64
	OrderItemID          int64
	Reason               ClaimReason
	Description          *string
	ClaimedQuantity      orders.Quantity
	CreatedByAdminUserID int64
}

type CreateClaimEventRecord struct {
	ClaimID              int64
	EventType            ClaimEventType
	CreatedByAdminUserID int64
	CreatedAt            time.Time
}

type Service struct {
	transactions Transactor
	reader       Reader
}

func NewService(transactions Transactor, reader Reader) *Service {
	return &Service{transactions: transactions, reader: reader}
}

func (service *Service) CreateClaim(ctx context.Context, command CreateClaimCommand) (Claim, error) {
	quantity, err := validateCreateClaimCommand(command)
	if err != nil {
		return Claim{}, err
	}

	var created Claim
	err = service.transactions.WithinTransaction(ctx, func(store CreationStore) error {
		if err := store.LockAdmin(ctx, command.AdminUserID); err != nil {
			return err
		}
		status, err := store.LockOrder(ctx, command.OrderID)
		if err != nil {
			return err
		}
		if status != orders.OrderStatusDelivered {
			return ErrOrderNotDelivered
		}
		item, err := store.LockOrderItem(ctx, command.OrderID, command.OrderItemID)
		if err != nil {
			return err
		}
		if err := orders.ValidateQuantityForUnit(quantity, item.ProductUnit); err != nil {
			return ErrInvalidQuantity
		}
		available, err := store.CheckClaimCapacity(ctx, command.OrderItemID, quantity, item.Quantity)
		if err != nil {
			return err
		}
		if !available {
			return ErrClaimQuantityExceeded
		}
		created, err = store.InsertClaim(ctx, CreateClaimRecord{
			OrderID: command.OrderID, OrderItemID: command.OrderItemID, Reason: command.Reason,
			Description: command.Description, ClaimedQuantity: quantity, CreatedByAdminUserID: command.AdminUserID,
		})
		if err != nil {
			return err
		}
		_, err = store.InsertClaimEvent(ctx, CreateClaimEventRecord{
			ClaimID: created.ID, EventType: ClaimEventCreated,
			CreatedByAdminUserID: command.AdminUserID, CreatedAt: created.CreatedAt,
		})
		return err
	})
	if err != nil {
		return Claim{}, err
	}
	return created, nil
}

func (service *Service) ListClaims(ctx context.Context, filter ClaimFilter) (ClaimPage, error) {
	if _, err := claimOffset(filter); err != nil {
		return ClaimPage{}, err
	}
	return service.reader.ListClaims(ctx, filter)
}

func (service *Service) GetClaim(ctx context.Context, claimID int64) (ClaimDetail, error) {
	if claimID <= 0 {
		return ClaimDetail{}, ErrClaimNotFound
	}
	detail, err := service.reader.GetClaim(ctx, claimID)
	if err != nil {
		return ClaimDetail{}, err
	}
	events, err := service.reader.ListClaimEvents(ctx, claimID)
	if err != nil {
		return ClaimDetail{}, err
	}
	detail.Events = events
	return detail, nil
}

func validateCreateClaimCommand(command CreateClaimCommand) (orders.Quantity, error) {
	if command.AdminUserID <= 0 {
		return orders.Quantity{}, ErrAdminNotAllowed
	}
	if command.OrderID <= 0 {
		return orders.Quantity{}, ErrOrderNotFound
	}
	if command.OrderItemID <= 0 {
		return orders.Quantity{}, ErrOrderItemNotFound
	}
	if !command.Reason.Valid() {
		return orders.Quantity{}, ErrInvalidReason
	}
	if command.Description != nil {
		if !utf8.ValidString(*command.Description) || utf8.RuneCountInString(*command.Description) > 1000 {
			return orders.Quantity{}, ErrDescriptionTooLong
		}
	}
	if command.Reason == ClaimReasonOther && (command.Description == nil || strings.TrimSpace(*command.Description) == "") {
		return orders.Quantity{}, ErrDescriptionRequired
	}
	quantity, err := orders.ParseQuantity(command.ClaimedQuantity)
	if err != nil {
		return orders.Quantity{}, ErrInvalidQuantity
	}
	return quantity, nil
}

func claimOffset(filter ClaimFilter) (int64, error) {
	if filter.Page < 1 || filter.Limit < 1 || filter.Limit > 100 ||
		(filter.Status != nil && !filter.Status.Valid()) ||
		(filter.OrderID != nil && *filter.OrderID <= 0) {
		return 0, ErrInvalidClaimFilter
	}
	page, limit := int64(filter.Page-1), int64(filter.Limit)
	if page > math.MaxInt64/limit {
		return 0, ErrInvalidClaimFilter
	}
	return page * limit, nil
}
