package claims

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/orders"
)

func TestCreateClaimRejectsInvalidCommandsBeforeTransaction(t *testing.T) {
	valid := validCreateClaimCommand()
	tooLong := strings.Repeat("é", 1001)
	invalidUTF8 := string([]byte{0xff})
	zero := valid
	zero.AdminUserID = 0
	badOrder := valid
	badOrder.OrderID = 0
	badItem := valid
	badItem.OrderItemID = 0
	badReason := valid
	badReason.Reason = "UNKNOWN"
	otherNil := valid
	otherNil.Reason, otherNil.Description = ClaimReasonOther, nil
	blank := " \t\n"
	otherBlank := valid
	otherBlank.Reason, otherBlank.Description = ClaimReasonOther, &blank
	longDescription := valid
	longDescription.Description = &tooLong
	badUTF8 := valid
	badUTF8.Description = &invalidUTF8
	badQuantity := valid
	badQuantity.ClaimedQuantity = "1.0000"

	tests := []struct {
		name string
		cmd  CreateClaimCommand
		want error
	}{
		{"admin id", zero, ErrAdminNotAllowed},
		{"order id", badOrder, ErrOrderNotFound},
		{"item id", badItem, ErrOrderItemNotFound},
		{"reason", badReason, ErrInvalidReason},
		{"other nil", otherNil, ErrDescriptionRequired},
		{"other blank", otherBlank, ErrDescriptionRequired},
		{"description unicode length", longDescription, ErrDescriptionTooLong},
		{"description utf8", badUTF8, ErrDescriptionTooLong},
		{"quantity", badQuantity, ErrInvalidQuantity},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tx := &transactionDouble{store: validCreationStore(t)}
			_, err := NewService(tx, &readerDouble{}).CreateClaim(context.Background(), test.cmd)
			if !errors.Is(err, test.want) || tx.calls != 0 {
				t.Fatalf("error/calls=%v/%d want %v/0", err, tx.calls, test.want)
			}
		})
	}
}

func TestCreateClaimRunsTheLockedWorkflowAndReturnsTheInsertedClaim(t *testing.T) {
	store := validCreationStore(t)
	description := "Emballage ouvert"
	command := validCreateClaimCommand()
	command.Description = &description
	tx := &transactionDouble{store: store}

	claim, err := NewService(tx, &readerDouble{}).CreateClaim(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	if tx.calls != 1 || !tx.committed || tx.rolledBack || claim.ID != store.inserted.ID {
		t.Fatalf("transaction/result=%d/%t/%t/%+v", tx.calls, tx.committed, tx.rolledBack, claim)
	}
	wantOrder := []string{"admin", "order", "item", "capacity", "claim", "event"}
	if strings.Join(store.operations, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("operations=%v", store.operations)
	}
	if store.record.OrderID != command.OrderID || store.record.OrderItemID != command.OrderItemID ||
		store.record.Reason != command.Reason || store.record.Description != command.Description ||
		store.record.CreatedByAdminUserID != command.AdminUserID ||
		store.record.ClaimedQuantity.PostgreSQLString() != "1.250" {
		t.Fatalf("record=%+v", store.record)
	}
	if store.event.ClaimID != claim.ID || store.event.EventType != ClaimEventCreated ||
		store.event.CreatedByAdminUserID != command.AdminUserID || !store.event.CreatedAt.Equal(claim.CreatedAt) ||
		store.eventCalls != 1 {
		t.Fatalf("event/calls=%+v/%d", store.event, store.eventCalls)
	}
}

func TestCreateClaimPreservesDescriptionAndAcceptsDecimalKG(t *testing.T) {
	description := "  texte conservé  "
	command := validCreateClaimCommand()
	command.Reason = ClaimReasonOther
	command.Description = &description
	store := validCreationStore(t)

	if _, err := NewService(&transactionDouble{store: store}, &readerDouble{}).CreateClaim(context.Background(), command); err != nil {
		t.Fatal(err)
	}
	if store.record.Description == nil || *store.record.Description != description {
		t.Fatalf("description=%v", store.record.Description)
	}
}

func TestCreateClaimMapsUnitAndCapacityFailures(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*creationStoreDouble, *CreateClaimCommand)
		want      error
	}{
		{"fractional piece", func(store *creationStoreDouble, _ *CreateClaimCommand) { store.item.ProductUnit = "PIECE" }, ErrInvalidQuantity},
		{"capacity", func(store *creationStoreDouble, _ *CreateClaimCommand) { store.available = false }, ErrClaimQuantityExceeded},
		{"admin", func(store *creationStoreDouble, _ *CreateClaimCommand) { store.adminErr = ErrAdminNotAllowed }, ErrAdminNotAllowed},
		{"order absent", func(store *creationStoreDouble, _ *CreateClaimCommand) { store.orderErr = ErrOrderNotFound }, ErrOrderNotFound},
		{"not delivered", func(store *creationStoreDouble, _ *CreateClaimCommand) {
			store.orderStatus = orders.OrderStatusDelivery
		}, ErrOrderNotDelivered},
		{"item absent", func(store *creationStoreDouble, _ *CreateClaimCommand) { store.itemErr = ErrOrderItemNotFound }, ErrOrderItemNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := validCreationStore(t)
			command := validCreateClaimCommand()
			test.configure(store, &command)
			tx := &transactionDouble{store: store}
			_, err := NewService(tx, &readerDouble{}).CreateClaim(context.Background(), command)
			if !errors.Is(err, test.want) || tx.committed || !tx.rolledBack {
				t.Fatalf("error/commit/rollback=%v/%t/%t", err, tx.committed, tx.rolledBack)
			}
		})
	}
}

func TestCreateClaimRollsBackWhenCreatedEventFails(t *testing.T) {
	store := validCreationStore(t)
	store.eventErr = errors.New("event unavailable")
	tx := &transactionDouble{store: store}

	claim, err := NewService(tx, &readerDouble{}).CreateClaim(context.Background(), validCreateClaimCommand())
	if err == nil || claim.ID != 0 || tx.committed || !tx.rolledBack || store.eventCalls != 1 {
		t.Fatalf("claim/error/transaction=%+v/%v/%t/%t", claim, err, tx.committed, tx.rolledBack)
	}
}

func TestListClaimsValidatesFiltersAndDelegates(t *testing.T) {
	validStatus, invalidStatus := ClaimStatusOpen, ClaimStatus("BAD")
	zeroOrder := int64(0)
	invalid := []ClaimFilter{
		{Page: 0, Limit: 10}, {Page: 1, Limit: 0}, {Page: 1, Limit: 101},
		{Page: math.MaxInt, Limit: 100}, {Page: 1, Limit: 10, Status: &invalidStatus},
		{Page: 1, Limit: 10, OrderID: &zeroOrder},
	}
	reader := &readerDouble{}
	service := NewService(&transactionDouble{}, reader)
	for _, filter := range invalid {
		if _, err := service.ListClaims(context.Background(), filter); !errors.Is(err, ErrInvalidClaimFilter) {
			t.Fatalf("filter=%+v error=%v", filter, err)
		}
	}
	want := ClaimPage{Page: 2, Limit: 20, Total: 42}
	reader.page = want
	got, err := service.ListClaims(context.Background(), ClaimFilter{Page: 2, Limit: 20, Status: &validStatus})
	if err != nil || got.Total != want.Total || reader.listCalls != 1 {
		t.Fatalf("page/error/calls=%+v/%v/%d", got, err, reader.listCalls)
	}
}

func TestGetClaimLoadsDetailAndEvents(t *testing.T) {
	reader := &readerDouble{detail: ClaimDetail{Summary: ClaimSummary{Claim: Claim{ID: 9}}}, events: []ClaimEvent{{ID: 11}}}
	service := NewService(&transactionDouble{}, reader)
	if _, err := service.GetClaim(context.Background(), 0); !errors.Is(err, ErrClaimNotFound) {
		t.Fatalf("invalid id error=%v", err)
	}
	detail, err := service.GetClaim(context.Background(), 9)
	if err != nil || len(detail.Events) != 1 || detail.Events[0].ID != 11 || reader.getCalls != 1 || reader.eventCalls != 1 {
		t.Fatalf("detail/error/calls=%+v/%v/%d/%d", detail, err, reader.getCalls, reader.eventCalls)
	}
	reader.getErr = ErrClaimNotFound
	if _, err := service.GetClaim(context.Background(), 10); !errors.Is(err, ErrClaimNotFound) || reader.eventCalls != 1 {
		t.Fatalf("missing error/events=%v/%d", err, reader.eventCalls)
	}
}

func validCreateClaimCommand() CreateClaimCommand {
	return CreateClaimCommand{AdminUserID: 1, OrderID: 2, OrderItemID: 3, ClaimedQuantity: "1.250", Reason: ClaimReasonQualityProblem}
}

func validCreationStore(t *testing.T) *creationStoreDouble {
	t.Helper()
	ordered, err := orders.ParseQuantity("10.000")
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := orders.ParseQuantity("1.250")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)
	return &creationStoreDouble{
		orderStatus: orders.OrderStatusDelivered,
		item:        LockedOrderItem{Quantity: ordered, ProductUnit: "KG"},
		available:   true,
		inserted: Claim{ID: 4, OrderID: 2, OrderItemID: 3, Reason: ClaimReasonQualityProblem,
			Status: ClaimStatusOpen, ClaimedQuantity: claimed, CreatedByAdminUserID: 1, CreatedAt: now, UpdatedAt: now},
	}
}

type transactionDouble struct {
	store      *creationStoreDouble
	calls      int
	committed  bool
	rolledBack bool
}

func (tx *transactionDouble) WithinTransaction(ctx context.Context, fn func(CreationStore) error) error {
	tx.calls++
	err := fn(tx.store)
	if err != nil {
		tx.rolledBack = true
		return err
	}
	tx.committed = true
	return nil
}

type creationStoreDouble struct {
	operations  []string
	adminErr    error
	orderStatus orders.OrderStatus
	orderErr    error
	item        LockedOrderItem
	itemErr     error
	available   bool
	capacityErr error
	record      CreateClaimRecord
	inserted    Claim
	insertErr   error
	event       CreateClaimEventRecord
	eventCalls  int
	eventErr    error
}

func (store *creationStoreDouble) LockAdmin(context.Context, int64) error {
	store.operations = append(store.operations, "admin")
	return store.adminErr
}
func (store *creationStoreDouble) LockOrder(context.Context, int64) (orders.OrderStatus, error) {
	store.operations = append(store.operations, "order")
	return store.orderStatus, store.orderErr
}
func (store *creationStoreDouble) LockOrderItem(context.Context, int64, int64) (LockedOrderItem, error) {
	store.operations = append(store.operations, "item")
	return store.item, store.itemErr
}
func (store *creationStoreDouble) CheckClaimCapacity(context.Context, int64, orders.Quantity, orders.Quantity) (bool, error) {
	store.operations = append(store.operations, "capacity")
	return store.available, store.capacityErr
}
func (store *creationStoreDouble) InsertClaim(_ context.Context, record CreateClaimRecord) (Claim, error) {
	store.operations = append(store.operations, "claim")
	store.record = record
	return store.inserted, store.insertErr
}
func (store *creationStoreDouble) InsertClaimEvent(_ context.Context, event CreateClaimEventRecord) (ClaimEvent, error) {
	store.operations = append(store.operations, "event")
	store.event, store.eventCalls = event, store.eventCalls+1
	return ClaimEvent{}, store.eventErr
}

type readerDouble struct {
	page       ClaimPage
	listErr    error
	listCalls  int
	detail     ClaimDetail
	getErr     error
	getCalls   int
	events     []ClaimEvent
	eventsErr  error
	eventCalls int
}

func (reader *readerDouble) ListClaims(context.Context, ClaimFilter) (ClaimPage, error) {
	reader.listCalls++
	return reader.page, reader.listErr
}
func (reader *readerDouble) GetClaim(context.Context, int64) (ClaimDetail, error) {
	reader.getCalls++
	return reader.detail, reader.getErr
}
func (reader *readerDouble) ListClaimEvents(context.Context, int64) ([]ClaimEvent, error) {
	reader.eventCalls++
	return reader.events, reader.eventsErr
}
