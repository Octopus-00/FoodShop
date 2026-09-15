package orders

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCreditSettlementOwnerForOrderUsesEconomicOwner(t *testing.T) {
	companyID := int64(9)
	for _, test := range []struct {
		name  string
		order Order
	}{
		{name: "Individual", order: Order{CustomerUserID: 7, CreatedByUserID: 7}},
		{name: "Company main account", order: Order{CustomerUserID: 7, CompanyID: &companyID, CreatedByUserID: 7}},
		{name: "Employee-created Company", order: Order{CustomerUserID: 7, CompanyID: &companyID, CreatedByUserID: 11}},
	} {
		t.Run(test.name, func(t *testing.T) {
			owner := creditSettlementOwnerForOrder(test.order)
			if test.order.CompanyID == nil {
				if owner.UserID == nil || *owner.UserID != test.order.CustomerUserID || owner.CompanyID != nil {
					t.Fatalf("owner=%+v", owner)
				}
				return
			}
			if owner.CompanyID == nil || *owner.CompanyID != companyID || owner.UserID != nil {
				t.Fatalf("owner=%+v", owner)
			}
		})
	}
}

func TestSettleAndValidateOrderAppliesPaymentOnlyForFullCoverage(t *testing.T) {
	logicalNow := time.Date(2026, 9, 15, 15, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name       string
		applied    string
		due        string
		operations string
	}{
		{name: "no Credit Note", applied: "0", due: "1000", operations: "settle,validate,event:VALIDATED"},
		{name: "partial Credit Note", applied: "600", due: "400", operations: "settle,validate,event:VALIDATED"},
		{name: "full Credit Note", applied: "1000", due: "0", operations: "settle,validate,event:VALIDATED,paid,event:PAYMENT_SETTLED_BY_CREDIT"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &validationSettlementStoreDouble{settlement: CreditSettlement{
				CreditApplied: settlementCents(t, test.applied), AmountDue: settlementCents(t, test.due),
			}}
			userID := int64(8)
			err := settleAndValidateOrder(context.Background(), store,
				CreditSettlementInvoice{ID: 12, TotalTTC: settlementCents(t, "1000")},
				CreditSettlementOwner{UserID: &userID}, 4, 3, logicalNow)
			if err != nil {
				t.Fatal(err)
			}
			if got := joinValidationOperations(store.operations); got != test.operations {
				t.Fatalf("operations=%s want=%s", got, test.operations)
			}
			if store.settlementCalls != 1 || store.invoice.ID != 12 || store.owner.UserID == nil || *store.owner.UserID != userID {
				t.Fatalf("settlement calls/input=%d/%+v/%+v", store.settlementCalls, store.invoice, store.owner)
			}
			if store.paidCalls > 0 && !store.paidAt.Equal(logicalNow) {
				t.Fatalf("paid timestamp=%s", store.paidAt)
			}
			for _, event := range store.events {
				if event.actorID != 3 || event.eventType == OrderEventPaymentReceived {
					t.Fatalf("event=%+v", event)
				}
			}
		})
	}
}

func TestSettleAndValidateOrderStopsAtEveryFailure(t *testing.T) {
	failure := errors.New("validation settlement failure")
	for _, test := range []struct {
		name       string
		failAt     string
		due        string
		operations string
	}{
		{name: "settlement", failAt: "settle", due: "400", operations: "settle"},
		{name: "set validated", failAt: "validate", due: "400", operations: "settle,validate"},
		{name: "validated event", failAt: "event:VALIDATED", due: "400", operations: "settle,validate,event:VALIDATED"},
		{name: "set paid", failAt: "paid", due: "0", operations: "settle,validate,event:VALIDATED,paid"},
		{name: "settlement event", failAt: "event:PAYMENT_SETTLED_BY_CREDIT", due: "0", operations: "settle,validate,event:VALIDATED,paid,event:PAYMENT_SETTLED_BY_CREDIT"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &validationSettlementStoreDouble{
				settlement: CreditSettlement{AmountDue: settlementCents(t, test.due)}, failAt: test.failAt, failure: failure,
			}
			ownerID := int64(5)
			err := settleAndValidateOrder(context.Background(), store,
				CreditSettlementInvoice{ID: 2, TotalTTC: settlementCents(t, "1000")},
				CreditSettlementOwner{UserID: &ownerID}, 7, 9, time.Now())
			if !errors.Is(err, failure) || joinValidationOperations(store.operations) != test.operations {
				t.Fatalf("error/operations=%v/%s", err, joinValidationOperations(store.operations))
			}
		})
	}
}

type validationEventCall struct {
	eventType OrderEventType
	actorID   int64
}

type validationSettlementStoreDouble struct {
	settlement      CreditSettlement
	failAt          string
	failure         error
	operations      []string
	settlementCalls int
	paidCalls       int
	invoice         CreditSettlementInvoice
	owner           CreditSettlementOwner
	paidAt          time.Time
	events          []validationEventCall
}

func (store *validationSettlementStoreDouble) SettleInvoiceCredits(
	_ context.Context,
	invoice CreditSettlementInvoice,
	owner CreditSettlementOwner,
) (CreditSettlement, error) {
	store.operations = append(store.operations, "settle")
	store.settlementCalls++
	store.invoice, store.owner = invoice, owner
	if store.failAt == "settle" {
		return CreditSettlement{}, store.failure
	}
	return store.settlement, nil
}

func (store *validationSettlementStoreDouble) SetOrderValidated(context.Context, int64) error {
	store.operations = append(store.operations, "validate")
	if store.failAt == "validate" {
		return store.failure
	}
	return nil
}

func (store *validationSettlementStoreDouble) InsertOrderEvent(
	_ context.Context,
	_ int64,
	eventType OrderEventType,
	actorID int64,
) (OrderEvent, error) {
	operation := "event:" + string(eventType)
	store.operations = append(store.operations, operation)
	store.events = append(store.events, validationEventCall{eventType: eventType, actorID: actorID})
	if store.failAt == operation {
		return OrderEvent{}, store.failure
	}
	return OrderEvent{EventType: eventType, CreatedByUserID: &actorID}, nil
}

func (store *validationSettlementStoreDouble) SetOrderPaid(_ context.Context, _ int64, updatedAt time.Time) error {
	store.operations = append(store.operations, "paid")
	store.paidCalls++
	store.paidAt = updatedAt
	if store.failAt == "paid" {
		return store.failure
	}
	return nil
}

func joinValidationOperations(operations []string) string {
	return strings.Join(operations, ",")
}
