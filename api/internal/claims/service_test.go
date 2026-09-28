package claims

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/orders"
)

// Les doubles transactionnels injectent un échec à chaque étape du workflow. La suite vérifie ainsi
// l'ordre des invariants et que toute erreur empêche les écritures suivantes ou déclenche le
// rollback attendu.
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
		{"fractional PACKAGE_V2 kg", func(store *creationStoreDouble, _ *CreateClaimCommand) {
			store.item.PricingModel = orders.LinePricingModelPackageV2
		}, ErrInvalidQuantity},
		{"capacity", func(store *creationStoreDouble, _ *CreateClaimCommand) { store.available = false }, ErrClaimQuantityExceeded},
		{"admin", func(store *creationStoreDouble, _ *CreateClaimCommand) { store.adminErr = ErrAdminNotAllowed }, ErrAdminNotAllowed},
		{"order absent", func(store *creationStoreDouble, _ *CreateClaimCommand) { store.orderErr = ErrOrderNotFound }, ErrOrderNotFound},
		{"not delivered", func(store *creationStoreDouble, _ *CreateClaimCommand) {
			store.order.Status = orders.OrderStatusDelivery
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
	validOrderID := int64(1)
	emptyOrderNumber, invalidOrderNumber, validOrderNumber := "", "FS-20260911-short", "FS-20260911-ZSEIGQ"
	invalid := []ClaimFilter{
		{Page: 0, Limit: 10}, {Page: 1, Limit: 0}, {Page: 1, Limit: 101},
		{Page: math.MaxInt, Limit: 100}, {Page: 1, Limit: 10, Status: &invalidStatus},
		{Page: 1, Limit: 10, OrderID: &zeroOrder},
		{Page: 1, Limit: 10, OrderNumber: &emptyOrderNumber},
		{Page: 1, Limit: 10, OrderNumber: &invalidOrderNumber},
		{Page: 1, Limit: 10, OrderID: &validOrderID, OrderNumber: &validOrderNumber},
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
	got, err := service.ListClaims(context.Background(), ClaimFilter{Page: 2, Limit: 20, Status: &validStatus, OrderNumber: &validOrderNumber})
	if err != nil || got.Total != want.Total || reader.listCalls != 1 {
		t.Fatalf("page/error/calls=%+v/%v/%d", got, err, reader.listCalls)
	}
}

func TestGetClaimLoadsDetailAndEvents(t *testing.T) {
	reader := &readerDouble{detail: ClaimDetail{Summary: ClaimSummary{Claim: Claim{ID: 9, Status: ClaimStatusOpen}}}, events: []ClaimEvent{{ID: 11}}}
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

func TestResolveClaimRejectsInvalidCommandsBeforeTransaction(t *testing.T) {
	tooLong := strings.Repeat("é", 1001)
	invalidUTF8 := string([]byte{0xff})
	tests := []struct {
		name   string
		accept *AcceptClaimCommand
		refuse *RefuseClaimCommand
		want   error
	}{
		{"accept admin", &AcceptClaimCommand{ClaimID: 4, OutcomeType: ClaimOutcomeCreditNote}, nil, ErrAdminNotAllowed},
		{"accept claim", &AcceptClaimCommand{AdminUserID: 1, OutcomeType: ClaimOutcomeCreditNote}, nil, ErrClaimNotFound},
		{"accept outcome", &AcceptClaimCommand{AdminUserID: 1, ClaimID: 4, OutcomeType: "REFUND"}, nil, ErrInvalidOutcome},
		{"accept comment length", &AcceptClaimCommand{AdminUserID: 1, ClaimID: 4, OutcomeType: ClaimOutcomeCreditNote, DecisionComment: &tooLong}, nil, ErrInvalidDecisionComment},
		{"refuse admin", nil, &RefuseClaimCommand{ClaimID: 4}, ErrAdminNotAllowed},
		{"refuse claim", nil, &RefuseClaimCommand{AdminUserID: 1}, ErrClaimNotFound},
		{"refuse comment utf8", nil, &RefuseClaimCommand{AdminUserID: 1, ClaimID: 4, DecisionComment: &invalidUTF8}, ErrInvalidDecisionComment},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tx := &transactionDouble{store: validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil)}
			var err error
			if test.accept != nil {
				_, err = NewService(tx, &readerDouble{}).AcceptClaim(context.Background(), *test.accept)
			} else {
				_, err = NewService(tx, &readerDouble{}).RefuseClaim(context.Background(), *test.refuse)
			}
			if !errors.Is(err, test.want) || tx.calls != 0 {
				t.Fatalf("error/calls=%v/%d want %v/0", err, tx.calls, test.want)
			}
		})
	}
}

func TestAcceptClaimRunsAtomicWorkflowForBothOutcomes(t *testing.T) {
	for _, outcomeType := range []ClaimOutcomeType{ClaimOutcomeCreditNote, ClaimOutcomeReplacement} {
		t.Run(string(outcomeType), func(t *testing.T) {
			comment := "  décision conservée  "
			store := validResolutionStore(t, ClaimStatusAccepted, outcomeType, &comment)
			tx := &transactionDouble{store: store}
			detail, err := NewService(tx, &readerDouble{}).AcceptClaim(context.Background(), AcceptClaimCommand{
				AdminUserID: 1, ClaimID: 4, OutcomeType: outcomeType, DecisionComment: &comment,
			})
			if err != nil || !tx.committed || tx.rolledBack || detail.Outcome == nil || detail.Outcome.OutcomeType != outcomeType {
				t.Fatalf("detail/error/transaction=%+v/%v/%t/%t", detail, err, tx.committed, tx.rolledBack)
			}
			wantOperations := "admin,lock-claim,resolve,outcome,event,detail"
			if outcomeType == ClaimOutcomeCreditNote {
				wantOperations = "admin,lock-claim,order,credit-owner,item,invoice,credit-quantity,resolve,outcome,credit-note,event,detail"
			} else {
				wantOperations = "admin,lock-claim,order,item,replacement-product,resolve,outcome,replacement,replacement-event,event,detail"
			}
			if got := strings.Join(store.operations, ","); got != wantOperations {
				t.Fatalf("operations=%s", got)
			}
			stamp := *store.resolved.ResolvedAt
			if store.resolveRecord.Status != ClaimStatusAccepted || store.resolveRecord.DecisionComment == nil ||
				*store.resolveRecord.DecisionComment != comment || store.outcomeRecord.OutcomeType != outcomeType ||
				!store.outcomeRecord.CreatedAt.Equal(stamp) || store.event.EventType != ClaimEventAccepted ||
				!store.event.CreatedAt.Equal(stamp) {
				t.Fatalf("resolve/outcome/event=%+v/%+v/%+v", store.resolveRecord, store.outcomeRecord, store.event)
			}
			if outcomeType == ClaimOutcomeCreditNote &&
				(store.creditNoteRecord.ClaimOutcomeID != store.outcome.ID ||
					store.creditNoteRecord.SourceInvoiceID != store.sourceInvoiceID ||
					store.creditNoteRecord.OwnerUserID == nil ||
					store.creditNoteRecord.InitialAmount.PostgreSQLString() != "269" ||
					!store.creditNoteRecord.CreatedAt.Equal(stamp)) {
				t.Fatalf("Credit Note record=%+v", store.creditNoteRecord)
			} else if outcomeType == ClaimOutcomeReplacement &&
				(store.replacementProductID != *store.item.ProductID ||
					store.replacementRecord.ClaimOutcomeID != store.outcome.ID ||
					store.replacementRecord.ProductID != *store.item.ProductID ||
					store.replacementRecord.ProductReference != store.item.ProductReference ||
					store.replacementRecord.ProductName != store.item.ProductName ||
					store.replacementRecord.ProductUnit != store.item.ProductUnit ||
					store.replacementRecord.Quantity.PostgreSQLString() != "1.250" ||
					store.replacementRecord.DeliveryAddress != store.order.DeliveryAddress ||
					!store.replacementRecord.CreatedAt.Equal(stamp) ||
					store.replacementEvent.ReplacementID != store.replacement.ID ||
					store.replacementEvent.AdminUserID != 1 ||
					!store.replacementEvent.CreatedAt.Equal(stamp) || store.creditOwnerUserID != nil) {
				t.Fatalf("Replacement record/event=%+v/%+v", store.replacementRecord, store.replacementEvent)
			}
		})
	}
}

func TestAcceptReplacementRejectsAnUnavailableProductBeforeResolution(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure func(*creationStoreDouble)
	}{
		{"deleted OrderItem Product", func(store *creationStoreDouble) { store.item.ProductID = nil }},
		{"Product deleted before lock", func(store *creationStoreDouble) { store.replacementProductErr = ErrReplacementProductUnavailable }},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeReplacement, nil)
			test.configure(store)
			tx := &transactionDouble{store: store}
			_, err := NewService(tx, &readerDouble{}).AcceptClaim(context.Background(), AcceptClaimCommand{
				AdminUserID: 1, ClaimID: 4, OutcomeType: ClaimOutcomeReplacement,
			})
			if !errors.Is(err, ErrReplacementProductUnavailable) || tx.committed || !tx.rolledBack ||
				store.resolveRecord.ClaimID != 0 || store.outcomeRecord.ClaimID != 0 || store.eventCalls != 0 {
				t.Fatalf("error/transaction/writes=%v/%t/%t/%+v/%+v/%d", err, tx.committed,
					tx.rolledBack, store.resolveRecord, store.outcomeRecord, store.eventCalls)
			}
		})
	}
}

func TestAcceptCreditNoteCalculatesTheCumulativeMarginalAmount(t *testing.T) {
	store := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil)
	current := mustClaimQuantity(t, "0.500")
	before := mustClaimQuantity(t, "0.500")
	after := mustClaimQuantity(t, "1.000")
	store.lockedClaim.ClaimedQuantity = current
	store.resolved.ClaimedQuantity = current
	store.detail.Summary.Claim.ClaimedQuantity = current
	store.creditQuantityRange = CreditQuantityRange{Before: &before, After: after}
	amount := mustClaimCents(t, "107")
	store.creditNote.InitialAmount = amount
	store.creditNote.RemainingAmount = amount
	store.detail.CreditNote.InitialAmount = amount
	store.detail.CreditNote.RemainingAmount = amount

	if _, err := NewService(&transactionDouble{store: store}, &readerDouble{}).AcceptClaim(
		context.Background(), AcceptClaimCommand{AdminUserID: 1, ClaimID: 4, OutcomeType: ClaimOutcomeCreditNote},
	); err != nil {
		t.Fatal(err)
	}
	if store.creditNoteRecord.InitialAmount.PostgreSQLString() != "107" {
		t.Fatalf("marginal Credit Note=%s", store.creditNoteRecord.InitialAmount.PostgreSQLString())
	}
}

func TestAcceptCreditNoteUsesPackageV2WeightSnapshot(t *testing.T) {
	store := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil)
	claimed := mustClaimQuantity(t, "2")
	weight := "1.500"
	store.lockedClaim.ClaimedQuantity = claimed
	store.resolved.ClaimedQuantity = claimed
	store.detail.Summary.Claim.ClaimedQuantity = claimed
	store.item.PricingModel = orders.LinePricingModelPackageV2
	store.item.PackageWeightKG = &weight
	store.item.UnitPrice = mustClaimPrice(t, 3500)
	store.item.VATRate = mustClaimVATRate(t, "0")
	store.creditQuantityRange = CreditQuantityRange{After: claimed}
	amount, err := orders.ParseCents("10500")
	if err != nil {
		t.Fatal(err)
	}
	store.creditNote.InitialAmount, store.creditNote.RemainingAmount = amount, amount
	store.detail.CreditNote.InitialAmount, store.detail.CreditNote.RemainingAmount = amount, amount

	tx := &transactionDouble{store: store}
	_, err = NewService(tx, &readerDouble{}).AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: 1, ClaimID: 4, OutcomeType: ClaimOutcomeCreditNote,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := store.creditNoteRecord.InitialAmount.PostgreSQLString(); got != "10500" {
		t.Fatalf("Credit Note PACKAGE_V2=%s", got)
	}
}

func TestAcceptCreditNoteLocksTheEconomicOwner(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure func(*creationStoreDouble)
	}{
		{
			name: "Individual owner User",
			configure: func(store *creationStoreDouble) {
				store.creditOwnerUserID = nil
			},
		},
		{
			name: "Employee-created Company owner Company",
			configure: func(store *creationStoreDouble) {
				companyID := int64(12)
				store.order.OwnerUserID = nil
				store.order.OwnerCompanyID = &companyID
				store.creditNote.OwnerUserID = nil
				store.creditNote.OwnerCompanyID = &companyID
				store.detail.CreditNote.OwnerUserID = nil
				store.detail.CreditNote.OwnerCompanyID = &companyID
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil)
			test.configure(store)
			if _, err := NewService(&transactionDouble{store: store}, &readerDouble{}).AcceptClaim(
				context.Background(), AcceptClaimCommand{AdminUserID: 1, ClaimID: 4, OutcomeType: ClaimOutcomeCreditNote},
			); err != nil {
				t.Fatal(err)
			}
			if store.order.OwnerUserID != nil {
				if store.creditOwnerUserID == nil || *store.creditOwnerUserID != *store.order.OwnerUserID || store.creditOwnerCompanyID != nil {
					t.Fatalf("locked owner=%v/%v", store.creditOwnerUserID, store.creditOwnerCompanyID)
				}
			} else if store.creditOwnerCompanyID == nil || *store.creditOwnerCompanyID != *store.order.OwnerCompanyID || store.creditOwnerUserID != nil {
				t.Fatalf("locked owner=%v/%v", store.creditOwnerUserID, store.creditOwnerCompanyID)
			}
		})
	}
}

func TestAcceptCreditNoteRollsBackWhenOwnerLockFails(t *testing.T) {
	ownerLockErr := errors.New("owner lock failed")
	store := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil)
	store.creditOwnerErr = ownerLockErr
	tx := &transactionDouble{store: store}

	_, err := NewService(tx, &readerDouble{}).AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: 1, ClaimID: 4, OutcomeType: ClaimOutcomeCreditNote,
	})
	if !errors.Is(err, ownerLockErr) || tx.committed || !tx.rolledBack {
		t.Fatalf("error/transaction=%v/%t/%t", err, tx.committed, tx.rolledBack)
	}
	if got := strings.Join(store.operations, ","); got != "admin,lock-claim,order,credit-owner" {
		t.Fatalf("operations=%s", got)
	}
	if store.eventCalls != 0 || store.outcomeRecord.ClaimID != 0 || store.creditNoteRecord.ClaimOutcomeID != 0 {
		t.Fatalf("writes after owner lock failure: event=%d outcome=%+v credit=%+v",
			store.eventCalls, store.outcomeRecord, store.creditNoteRecord)
	}
}

func TestAcceptCreditNoteRejectsAnAmountBelowOneCentBeforeResolution(t *testing.T) {
	store := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil)
	quantity := mustClaimQuantity(t, "0.001")
	store.lockedClaim.ClaimedQuantity = quantity
	store.item.UnitPrice = mustClaimPrice(t, 1)
	store.item.VATRate = mustClaimVATRate(t, "0")
	store.creditQuantityRange = CreditQuantityRange{After: quantity}
	tx := &transactionDouble{store: store}

	_, err := NewService(tx, &readerDouble{}).AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: 1, ClaimID: 4, OutcomeType: ClaimOutcomeCreditNote,
	})
	if !errors.Is(err, ErrCreditNoteAmountTooSmall) || tx.committed || !tx.rolledBack {
		t.Fatalf("error/transaction=%v/%t/%t", err, tx.committed, tx.rolledBack)
	}
	if got := strings.Join(store.operations, ","); got != "admin,lock-claim,order,credit-owner,item,invoice,credit-quantity" {
		t.Fatalf("operations=%s", got)
	}
}

func TestPrepareReplacementRejectsInvalidIdentifiersBeforeTransaction(t *testing.T) {
	for _, test := range []struct {
		name    string
		command PrepareReplacementCommand
		want    error
	}{
		{"Admin", PrepareReplacementCommand{ReplacementID: 12}, ErrAdminNotAllowed},
		{"Replacement", PrepareReplacementCommand{AdminUserID: 1}, ErrReplacementNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			tx := &transactionDouble{}
			_, err := NewService(tx, &readerDouble{}).PrepareReplacement(context.Background(), test.command)
			if !errors.Is(err, test.want) || tx.calls != 0 {
				t.Fatalf("error/calls=%v/%d", err, tx.calls)
			}
		})
	}
}

func TestPrepareReplacementRunsTheIndividualWorkflowWithOnePostgreSQLInstant(t *testing.T) {
	store := validPreparationStore(t)
	tx := &transactionDouble{store: store}

	detail, err := NewService(tx, &readerDouble{}).PrepareReplacement(context.Background(), PrepareReplacementCommand{
		AdminUserID: 1, ReplacementID: store.lockedReplacement.ID,
	})
	if err != nil || !tx.committed || tx.rolledBack || detail.Replacement == nil ||
		detail.Replacement.Status != ReplacementStatusPrepared {
		t.Fatalf("detail/error/transaction=%+v/%v/%t/%t", detail, err, tx.committed, tx.rolledBack)
	}
	if got := strings.Join(store.operations, ","); got != "admin,lock-replacement,time,stock,prepare,replacement-event,detail" {
		t.Fatalf("operations=%s", got)
	}
	if store.consumeRecord.ReplacementID != store.lockedReplacement.ID ||
		store.consumeRecord.ProductID != *store.lockedReplacement.ProductID ||
		store.consumeRecord.ProductReference != store.lockedReplacement.ProductReference ||
		store.consumeRecord.ProductName != store.lockedReplacement.ProductName ||
		store.consumeRecord.Quantity.PostgreSQLString() != store.lockedReplacement.Quantity.PostgreSQLString() ||
		store.consumeRecord.AdminUserID != 1 || !store.consumeRecord.CreatedAt.Equal(store.currentTime) {
		t.Fatalf("Stock record=%+v", store.consumeRecord)
	}
	if store.prepareRecord.ReplacementID != store.lockedReplacement.ID || store.prepareRecord.AdminUserID != 1 ||
		!store.prepareRecord.PreparedAt.Equal(store.currentTime) ||
		store.prepareRecord.PlannedDeliveryDate.Format("2006-01-02") != "2026-09-16" {
		t.Fatalf("Prepare record=%+v", store.prepareRecord)
	}
	if store.replacementEvent.EventType != ReplacementEventPrepared ||
		!store.replacementEvent.CreatedAt.Equal(store.currentTime) {
		t.Fatalf("event=%+v", store.replacementEvent)
	}
	if slices.Contains(store.operations, "delivery") {
		t.Fatal("Individual preparation loaded Company delivery configuration")
	}
}

func TestPrepareReplacementUsesTheSharedCompanyCalendar(t *testing.T) {
	store := validPreparationStore(t)
	companyID := int64(21)
	store.lockedReplacement.CompanyID = &companyID
	store.deliveryConfiguration = orders.DeliveryConfiguration{Timezone: "Europe/Zurich"}
	for index := range store.deliveryConfiguration.ActiveWeekdays {
		store.deliveryConfiguration.ActiveWeekdays[index] = true
	}
	setPreparedDetail(t, store, time.Date(2026, 9, 17, 0, 0, 0, 0, time.FixedZone("Europe/Zurich", 2*60*60)))

	_, err := NewService(&transactionDouble{store: store}, &readerDouble{}).PrepareReplacement(
		context.Background(), PrepareReplacementCommand{AdminUserID: 1, ReplacementID: store.lockedReplacement.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(store.operations, ","); got != "admin,lock-replacement,time,delivery,stock,prepare,replacement-event,detail" {
		t.Fatalf("operations=%s", got)
	}
	if store.prepareRecord.PlannedDeliveryDate.Format("2006-01-02") != "2026-09-17" {
		t.Fatalf("planned date=%s", store.prepareRecord.PlannedDeliveryDate)
	}
}

func TestPrepareReplacementRejectsMissingAndTerminalReplacements(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure func(*creationStoreDouble)
		want      error
	}{
		{"Admin", func(store *creationStoreDouble) { store.adminErr = ErrAdminNotAllowed }, ErrAdminNotAllowed},
		{"missing", func(store *creationStoreDouble) { store.lockReplacementErr = ErrReplacementNotFound }, ErrReplacementNotFound},
		{"prepared", func(store *creationStoreDouble) { store.lockedReplacement.Status = ReplacementStatusPrepared }, ErrInvalidReplacementTransition},
		{"delivered", func(store *creationStoreDouble) { store.lockedReplacement.Status = ReplacementStatusDelivered }, ErrInvalidReplacementTransition},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validPreparationStore(t)
			test.configure(store)
			tx := &transactionDouble{store: store}
			_, err := NewService(tx, &readerDouble{}).PrepareReplacement(context.Background(), PrepareReplacementCommand{
				AdminUserID: 1, ReplacementID: store.lockedReplacement.ID,
			})
			if !errors.Is(err, test.want) || tx.committed || !tx.rolledBack || store.consumeRecord.ReplacementID != 0 {
				t.Fatalf("error/transaction/stock=%v/%t/%t/%+v", err, tx.committed, tx.rolledBack, store.consumeRecord)
			}
		})
	}
}

func TestPrepareReplacementRollsBackEveryFailure(t *testing.T) {
	technical := errors.New("preparation failure")
	for _, test := range []struct {
		name      string
		configure func(*creationStoreDouble)
		want      error
	}{
		{"missing Product", func(store *creationStoreDouble) { store.lockedReplacement.ProductID = nil }, nil},
		{"time", func(store *creationStoreDouble) { store.currentTimeErr = technical }, technical},
		{"Stock", func(store *creationStoreDouble) { store.consumeErr = ErrReplacementInsufficientStock }, ErrReplacementInsufficientStock},
		{"Update", func(store *creationStoreDouble) { store.prepareErr = technical }, technical},
		{"Event", func(store *creationStoreDouble) { store.replacementEventErr = technical }, technical},
		{"Detail", func(store *creationStoreDouble) { store.detailErr = technical }, technical},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validPreparationStore(t)
			test.configure(store)
			tx := &transactionDouble{store: store}
			_, err := NewService(tx, &readerDouble{}).PrepareReplacement(context.Background(), PrepareReplacementCommand{
				AdminUserID: 1, ReplacementID: store.lockedReplacement.ID,
			})
			if err == nil || (test.want != nil && !errors.Is(err, test.want)) || tx.committed || !tx.rolledBack {
				t.Fatalf("error/transaction=%v/%t/%t", err, tx.committed, tx.rolledBack)
			}
		})
	}
}

func TestDeliverReplacementRejectsInvalidIdentifiersBeforeTransaction(t *testing.T) {
	for _, test := range []struct {
		name    string
		command DeliverReplacementCommand
		want    error
	}{
		{"Admin", DeliverReplacementCommand{ReplacementID: 12}, ErrAdminNotAllowed},
		{"Replacement", DeliverReplacementCommand{AdminUserID: 1}, ErrReplacementNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			tx := &transactionDouble{}
			_, err := NewService(tx, &readerDouble{}).DeliverReplacement(context.Background(), test.command)
			if !errors.Is(err, test.want) || tx.calls != 0 {
				t.Fatalf("error/calls=%v/%d", err, tx.calls)
			}
		})
	}
}

func TestDeliverReplacementRunsTheWorkflowWithoutStockOrCalendar(t *testing.T) {
	store := validDeliveryStore(t)
	tx := &transactionDouble{store: store}
	detail, err := NewService(tx, &readerDouble{}).DeliverReplacement(context.Background(), DeliverReplacementCommand{
		AdminUserID: 2, ReplacementID: store.lockedReplacement.ID,
	})
	if err != nil || !tx.committed || tx.rolledBack || detail.Replacement == nil ||
		detail.Replacement.Status != ReplacementStatusDelivered {
		t.Fatalf("detail/error/transaction=%+v/%v/%t/%t", detail, err, tx.committed, tx.rolledBack)
	}
	if got := strings.Join(store.operations, ","); got != "admin,lock-replacement,time,deliver,replacement-event,detail" {
		t.Fatalf("operations=%s", got)
	}
	if store.deliverRecord.ReplacementID != store.lockedReplacement.ID || store.deliverRecord.AdminUserID != 2 ||
		!store.deliverRecord.DeliveredAt.Equal(store.currentTime) ||
		store.replacementEvent.EventType != ReplacementEventDelivered ||
		store.replacementEvent.AdminUserID != 2 || !store.replacementEvent.CreatedAt.Equal(store.currentTime) {
		t.Fatalf("deliver/event=%+v/%+v", store.deliverRecord, store.replacementEvent)
	}
	for _, forbidden := range []string{"stock", "delivery", "prepare"} {
		if slices.Contains(store.operations, forbidden) {
			t.Fatalf("Deliver called %s: %v", forbidden, store.operations)
		}
	}
}

func TestDeliverReplacementRejectsAdminMissingTransitionsAndInconsistentPreparedState(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure func(*creationStoreDouble)
		want      error
	}{
		{"Admin", func(store *creationStoreDouble) { store.adminErr = ErrAdminNotAllowed }, ErrAdminNotAllowed},
		{"missing", func(store *creationStoreDouble) { store.lockReplacementErr = ErrReplacementNotFound }, ErrReplacementNotFound},
		{"pending", func(store *creationStoreDouble) { store.lockedReplacement.Status = ReplacementStatusPending }, ErrInvalidReplacementTransition},
		{"delivered", func(store *creationStoreDouble) { store.lockedReplacement.Status = ReplacementStatusDelivered }, ErrInvalidReplacementTransition},
		{"missing Product", func(store *creationStoreDouble) { store.lockedReplacement.ProductID = nil }, nil},
		{"missing date", func(store *creationStoreDouble) { store.lockedReplacement.PlannedDeliveryDate = nil }, nil},
		{"missing prepared Admin", func(store *creationStoreDouble) { store.lockedReplacement.PreparedByAdminUserID = nil }, nil},
		{"missing prepared time", func(store *creationStoreDouble) { store.lockedReplacement.PreparedAt = nil }, nil},
		{"already delivered Admin", func(store *creationStoreDouble) { store.lockedReplacement.DeliveredByAdminUserID = new(int64) }, nil},
		{"already delivered time", func(store *creationStoreDouble) { store.lockedReplacement.DeliveredAt = new(time.Time) }, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validDeliveryStore(t)
			test.configure(store)
			tx := &transactionDouble{store: store}
			_, err := NewService(tx, &readerDouble{}).DeliverReplacement(context.Background(), DeliverReplacementCommand{
				AdminUserID: 2, ReplacementID: store.lockedReplacement.ID,
			})
			if err == nil || (test.want != nil && !errors.Is(err, test.want)) || tx.committed || !tx.rolledBack ||
				store.deliverRecord.ReplacementID != 0 {
				t.Fatalf("error/transaction/deliver=%v/%t/%t/%+v", err, tx.committed, tx.rolledBack, store.deliverRecord)
			}
		})
	}
}

func TestDeliverReplacementRollsBackEveryFailure(t *testing.T) {
	technical := errors.New("delivery failure")
	for _, test := range []struct {
		name      string
		configure func(*creationStoreDouble)
	}{
		{"time", func(store *creationStoreDouble) { store.currentTimeErr = technical }},
		{"Update", func(store *creationStoreDouble) { store.deliverErr = technical }},
		{"Event", func(store *creationStoreDouble) { store.replacementEventErr = technical }},
		{"Detail", func(store *creationStoreDouble) { store.detailErr = technical }},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validDeliveryStore(t)
			test.configure(store)
			tx := &transactionDouble{store: store}
			_, err := NewService(tx, &readerDouble{}).DeliverReplacement(context.Background(), DeliverReplacementCommand{
				AdminUserID: 2, ReplacementID: store.lockedReplacement.ID,
			})
			if !errors.Is(err, technical) || tx.committed || !tx.rolledBack {
				t.Fatalf("error/transaction=%v/%t/%t", err, tx.committed, tx.rolledBack)
			}
		})
	}
}

func TestRefuseClaimRunsAtomicWorkflowAndPreservesEmptyComments(t *testing.T) {
	for _, comment := range []string{"", "   "} {
		t.Run(fmt.Sprintf("comment %q", comment), func(t *testing.T) {
			store := validResolutionStore(t, ClaimStatusRefused, "", &comment)
			tx := &transactionDouble{store: store}
			detail, err := NewService(tx, &readerDouble{}).RefuseClaim(context.Background(), RefuseClaimCommand{
				AdminUserID: 1, ClaimID: 4, DecisionComment: &comment,
			})
			if err != nil || !tx.committed || detail.Summary.Claim.Status != ClaimStatusRefused || detail.Outcome != nil {
				t.Fatalf("detail/error=%+v/%v", detail, err)
			}
			if got := strings.Join(store.operations, ","); got != "admin,lock-claim,resolve,event,detail" {
				t.Fatalf("operations=%s", got)
			}
			if store.resolveRecord.DecisionComment == nil || *store.resolveRecord.DecisionComment != comment ||
				store.event.EventType != ClaimEventRefused ||
				!store.event.CreatedAt.Equal(*store.resolved.ResolvedAt) {
				t.Fatalf("resolve/event=%+v/%+v", store.resolveRecord, store.event)
			}
		})
	}
}

func TestResolveClaimMapsAdminMissingAndTerminalFailures(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*creationStoreDouble)
		want      error
	}{
		{"admin", func(store *creationStoreDouble) { store.adminErr = ErrAdminNotAllowed }, ErrAdminNotAllowed},
		{"missing", func(store *creationStoreDouble) { store.lockClaimErr = ErrClaimNotFound }, ErrClaimNotFound},
		{"accepted", func(store *creationStoreDouble) { store.lockedClaim.Status = ClaimStatusAccepted }, ErrClaimAlreadyResolved},
		{"refused", func(store *creationStoreDouble) { store.lockedClaim.Status = ClaimStatusRefused }, ErrClaimAlreadyResolved},
		{"conditional update", func(store *creationStoreDouble) { store.resolveErr = ErrClaimAlreadyResolved }, ErrClaimAlreadyResolved},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil)
			test.configure(store)
			tx := &transactionDouble{store: store}
			_, err := NewService(tx, &readerDouble{}).AcceptClaim(context.Background(), AcceptClaimCommand{
				AdminUserID: 1, ClaimID: 4, OutcomeType: ClaimOutcomeCreditNote,
			})
			if !errors.Is(err, test.want) || tx.committed || !tx.rolledBack {
				t.Fatalf("error/transaction=%v/%t/%t", err, tx.committed, tx.rolledBack)
			}
		})
	}
}

func TestResolveClaimRollsBackEveryAtomicWriteFailure(t *testing.T) {
	tests := []struct {
		name      string
		status    ClaimStatus
		outcome   ClaimOutcomeType
		configure func(*creationStoreDouble)
	}{
		{"accept outcome", ClaimStatusAccepted, ClaimOutcomeReplacement, func(store *creationStoreDouble) { store.outcomeErr = errors.New("outcome unavailable") }},
		{"accept Credit Note", ClaimStatusAccepted, ClaimOutcomeCreditNote, func(store *creationStoreDouble) { store.creditNoteErr = errors.New("Credit Note unavailable") }},
		{"accept Replacement", ClaimStatusAccepted, ClaimOutcomeReplacement, func(store *creationStoreDouble) { store.replacementErr = errors.New("Replacement unavailable") }},
		{"accept Replacement event", ClaimStatusAccepted, ClaimOutcomeReplacement, func(store *creationStoreDouble) {
			store.replacementEventErr = errors.New("Replacement event unavailable")
		}},
		{"accept event", ClaimStatusAccepted, ClaimOutcomeReplacement, func(store *creationStoreDouble) { store.eventErr = errors.New("event unavailable") }},
		{"accept detail", ClaimStatusAccepted, ClaimOutcomeReplacement, func(store *creationStoreDouble) { store.detailErr = errors.New("detail unavailable") }},
		{"refuse event", ClaimStatusRefused, "", func(store *creationStoreDouble) { store.eventErr = errors.New("event unavailable") }},
		{"refuse detail", ClaimStatusRefused, "", func(store *creationStoreDouble) { store.detailErr = errors.New("detail unavailable") }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outcomeType := test.outcome
			store := validResolutionStore(t, test.status, outcomeType, nil)
			test.configure(store)
			tx := &transactionDouble{store: store}
			var err error
			if test.status == ClaimStatusAccepted {
				_, err = NewService(tx, &readerDouble{}).AcceptClaim(context.Background(), AcceptClaimCommand{AdminUserID: 1, ClaimID: 4, OutcomeType: outcomeType})
			} else {
				_, err = NewService(tx, &readerDouble{}).RefuseClaim(context.Background(), RefuseClaimCommand{AdminUserID: 1, ClaimID: 4})
			}
			if err == nil || tx.committed || !tx.rolledBack {
				t.Fatalf("error/transaction=%v/%t/%t", err, tx.committed, tx.rolledBack)
			}
		})
	}
}

func TestGetClaimLoadsAndValidatesOutcome(t *testing.T) {
	outcome := &ClaimOutcome{ID: 2, ClaimID: 9, OutcomeType: ClaimOutcomeCreditNote}
	amount, err := orders.ParseCents("135")
	if err != nil {
		t.Fatal(err)
	}
	ownerID := int64(7)
	creditNote := &CreditNote{ID: 3, ClaimOutcomeID: outcome.ID, SourceInvoiceID: 4, OwnerUserID: &ownerID,
		InitialAmount: amount, RemainingAmount: amount, CreatedByAdminUserID: outcome.CreatedByAdminUserID,
		CreatedAt: outcome.CreatedAt}
	reader := &readerDouble{
		detail: ClaimDetail{Summary: ClaimSummary{Claim: Claim{ID: 9, Status: ClaimStatusAccepted}}},
		events: []ClaimEvent{}, outcome: outcome, creditNote: creditNote,
	}
	detail, err := NewService(&transactionDouble{}, reader).GetClaim(context.Background(), 9)
	if err != nil || detail.Outcome != outcome || detail.CreditNote != creditNote ||
		reader.outcomeCalls != 1 || reader.creditNoteCalls != 1 || reader.replacementCalls != 0 {
		t.Fatalf("detail/error/calls=%+v/%v/%d", detail, err, reader.outcomeCalls)
	}
	reader.outcome = nil
	if _, err := NewService(&transactionDouble{}, reader).GetClaim(context.Background(), 9); err == nil {
		t.Fatal("accepted Claim without outcome must fail")
	}
}

func TestGetClaimLoadsReplacementAndItsSingleHistory(t *testing.T) {
	valid := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeReplacement, nil).detail
	replacement := *valid.Replacement
	events := replacement.Events
	replacement.Events = nil
	reader := &readerDouble{
		detail: ClaimDetail{Summary: valid.Summary, Item: valid.Item}, events: valid.Events, outcome: valid.Outcome,
		replacement: &replacement, replacementEvents: events,
	}
	detail, err := NewService(&transactionDouble{}, reader).GetClaim(context.Background(), valid.Summary.Claim.ID)
	if err != nil || detail.Replacement == nil || len(detail.Replacement.Events) != 1 ||
		detail.Replacement.Events[0].EventType != ReplacementEventCreated || detail.CreditNote != nil ||
		reader.replacementCalls != 1 || reader.replacementEventCalls != 1 || reader.creditNoteCalls != 0 {
		t.Fatalf("detail/error/calls=%+v/%v/%d/%d/%d", detail, err, reader.replacementCalls,
			reader.replacementEventCalls, reader.creditNoteCalls)
	}
}

func TestClaimDetailRejectsInconsistentCreditNotes(t *testing.T) {
	open := ClaimDetail{Summary: ClaimSummary{Claim: Claim{ID: 1, Status: ClaimStatusOpen}}}
	refused := ClaimDetail{Summary: ClaimSummary{Claim: Claim{ID: 1, Status: ClaimStatusRefused}}}
	replacement := ClaimDetail{Summary: ClaimSummary{Claim: Claim{ID: 1, Status: ClaimStatusAccepted}},
		Outcome: &ClaimOutcome{ID: 2, ClaimID: 1, OutcomeType: ClaimOutcomeReplacement}}
	credit := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil).detail

	invalid := []ClaimDetail{open, refused, replacement, credit}
	invalid[0].CreditNote = credit.CreditNote
	invalid[1].CreditNote = credit.CreditNote
	invalid[2].CreditNote = credit.CreditNote
	invalid[3].CreditNote = nil
	for index, detail := range invalid {
		if err := validateClaimDetail(detail); err == nil {
			t.Fatalf("incohérence %d acceptée", index)
		}
	}
}

func TestClaimDetailRejectsInconsistentReplacements(t *testing.T) {
	valid := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeReplacement, nil).detail
	invalid := []ClaimDetail{valid, valid, valid, valid, valid}
	invalid[0].Replacement = nil
	invalid[1].CreditNote = validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil).detail.CreditNote
	invalid[2].Replacement = cloneReplacement(valid.Replacement)
	invalid[2].Replacement.ProductID = nil
	invalid[3].Replacement = cloneReplacement(valid.Replacement)
	invalid[3].Replacement.PlannedDeliveryDate = &invalid[3].Replacement.CreatedAt
	invalid[4].Replacement = cloneReplacement(valid.Replacement)
	invalid[4].Replacement.Events = nil
	for index, detail := range invalid {
		if err := validateClaimDetail(detail); err == nil {
			t.Fatalf("inconsistent Replacement %d accepted", index)
		}
	}
}

func cloneReplacement(replacement *Replacement) *Replacement {
	clone := *replacement
	clone.Events = append([]ReplacementEvent(nil), replacement.Events...)
	return &clone
}

func validResolutionStore(t *testing.T, status ClaimStatus, outcomeType ClaimOutcomeType, comment *string) *creationStoreDouble {
	t.Helper()
	now := time.Date(2026, 9, 15, 13, 0, 0, 0, time.UTC)
	claimed, err := orders.ParseQuantity("1.250")
	if err != nil {
		t.Fatal(err)
	}
	adminID := int64(1)
	resolved := Claim{ID: 4, OrderID: 2, OrderItemID: 3, Reason: ClaimReasonQualityProblem,
		Status: status, ClaimedQuantity: claimed, CreatedByAdminUserID: adminID, CreatedAt: now.Add(-time.Hour),
		UpdatedAt: now, ResolvedAt: &now, ResolvedByAdminUserID: &adminID, DecisionComment: comment}
	store := &creationStoreDouble{
		lockedClaim: Claim{ID: 4, OrderID: 2, OrderItemID: 3, Status: ClaimStatusOpen, ClaimedQuantity: claimed}, resolved: resolved,
		detail: ClaimDetail{Summary: ClaimSummary{Claim: resolved}, Events: []ClaimEvent{{
			ID: 7, ClaimID: 4, CreatedByAdminUserID: adminID, CreatedAt: now,
		}}},
	}
	if status == ClaimStatusAccepted {
		outcome := ClaimOutcome{ID: 6, ClaimID: 4, OutcomeType: outcomeType, CreatedAt: now, CreatedByAdminUserID: adminID}
		store.outcome = outcome
		store.detail.Outcome = &outcome
		store.detail.Events[0].EventType = ClaimEventAccepted
		if outcomeType == ClaimOutcomeCreditNote {
			ownerID := int64(8)
			store.order = LockedOrder{Status: orders.OrderStatusDelivered, OwnerUserID: &ownerID}
			store.item = LockedOrderItem{Quantity: mustClaimQuantity(t, "10.000"), ProductUnit: "KG",
				UnitPrice: mustClaimPrice(t, 199), VATRate: mustClaimVATRate(t, "8.10")}
			store.sourceInvoiceID = 9
			store.creditQuantityRange = CreditQuantityRange{After: claimed}
			amount, amountErr := orders.LineTTCCents(claimed, store.item.UnitPrice, store.item.VATRate)
			if amountErr != nil {
				t.Fatal(amountErr)
			}
			creditNote := CreditNote{ID: 10, ClaimOutcomeID: outcome.ID, SourceInvoiceID: store.sourceInvoiceID,
				OwnerUserID: &ownerID, InitialAmount: amount, RemainingAmount: amount,
				CreatedByAdminUserID: adminID, CreatedAt: now}
			store.creditNote = creditNote
			store.detail.CreditNote = &creditNote
		} else {
			productID := int64(11)
			store.order = LockedOrder{Status: orders.OrderStatusDelivered, DeliveryAddress: "Street 1",
				DeliveryPostalCode: "1000", DeliveryLocality: "City", DeliveryCountry: "CH"}
			store.item = LockedOrderItem{Quantity: mustClaimQuantity(t, "10.000"), ProductID: &productID,
				ProductReference: "P-001", ProductName: "Product", ProductUnit: "KG"}
			replacement := Replacement{ID: 12, ClaimOutcomeID: outcome.ID, ProductID: &productID,
				ProductReference: "P-001", ProductName: "Product", ProductUnit: "KG", Quantity: claimed,
				DeliveryAddress: "Street 1", DeliveryPostalCode: "1000", DeliveryLocality: "City", DeliveryCountry: "CH",
				Status: ReplacementStatusPending, CreatedByAdminUserID: adminID, CreatedAt: now, UpdatedAt: now,
				Events: []ReplacementEvent{{ID: 13, ReplacementID: 12, EventType: ReplacementEventCreated,
					AdminUserID: adminID, CreatedAt: now}}}
			store.replacement = replacement
			store.detail.Replacement = &replacement
			store.detail.Summary.ProductReference = store.item.ProductReference
			store.detail.Summary.ProductName = store.item.ProductName
			store.detail.Summary.ProductUnit = store.item.ProductUnit
			store.detail.Item.ProductReference = store.item.ProductReference
			store.detail.Item.ProductName = store.item.ProductName
			store.detail.Item.ProductUnit = store.item.ProductUnit
		}
	} else {
		store.detail.Events[0].EventType = ClaimEventRefused
	}
	return store
}

func validPreparationStore(t *testing.T) *creationStoreDouble {
	t.Helper()
	store := validResolutionStore(t, ClaimStatusAccepted, ClaimOutcomeReplacement, nil)
	replacement := store.detail.Replacement
	store.currentTime = time.Date(2026, 9, 15, 14, 0, 0, 0, time.UTC)
	store.lockedReplacement = LockedReplacement{
		ID: replacement.ID, ClaimID: store.detail.Summary.Claim.ID, ProductID: replacement.ProductID,
		ProductReference: replacement.ProductReference, ProductName: replacement.ProductName,
		ProductUnit: replacement.ProductUnit, Quantity: replacement.Quantity, Status: ReplacementStatusPending,
	}
	setPreparedDetail(t, store, time.Date(2026, 9, 16, 0, 0, 0, 0, time.FixedZone("Europe/Zurich", 2*60*60)))
	return store
}

func setPreparedDetail(t *testing.T, store *creationStoreDouble, planned time.Time) {
	t.Helper()
	replacement := cloneReplacement(store.detail.Replacement)
	replacement.Status = ReplacementStatusPrepared
	replacement.PlannedDeliveryDate = &planned
	replacement.PreparedByAdminUserID = new(int64)
	*replacement.PreparedByAdminUserID = 1
	preparedAt := store.currentTime
	replacement.PreparedAt = &preparedAt
	replacement.UpdatedAt = preparedAt
	replacement.Events = replacement.Events[:1]
	replacement.Events = append(replacement.Events, ReplacementEvent{
		ID: 14, ReplacementID: replacement.ID, EventType: ReplacementEventPrepared,
		AdminUserID: 1, CreatedAt: preparedAt,
	})
	store.detail.Replacement = replacement
}

func validDeliveryStore(t *testing.T) *creationStoreDouble {
	t.Helper()
	store := validPreparationStore(t)
	prepared := store.detail.Replacement
	store.lockedReplacement.Status = ReplacementStatusPrepared
	store.lockedReplacement.PlannedDeliveryDate = prepared.PlannedDeliveryDate
	store.lockedReplacement.PreparedByAdminUserID = prepared.PreparedByAdminUserID
	store.lockedReplacement.PreparedAt = prepared.PreparedAt
	store.currentTime = prepared.PreparedAt.Add(time.Hour)
	setDeliveredDetail(store, 2, store.currentTime)
	return store
}

func setDeliveredDetail(store *creationStoreDouble, adminUserID int64, deliveredAt time.Time) {
	replacement := cloneReplacement(store.detail.Replacement)
	replacement.Status = ReplacementStatusDelivered
	replacement.DeliveredByAdminUserID = &adminUserID
	replacement.DeliveredAt = &deliveredAt
	replacement.UpdatedAt = deliveredAt
	replacement.Events = append(replacement.Events, ReplacementEvent{
		ID: 15, ReplacementID: replacement.ID, EventType: ReplacementEventDelivered,
		AdminUserID: adminUserID, CreatedAt: deliveredAt,
	})
	store.detail.Replacement = replacement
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
		order:     LockedOrder{Status: orders.OrderStatusDelivered},
		item:      LockedOrderItem{Quantity: ordered, ProductUnit: "KG"},
		available: true,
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

func (tx *transactionDouble) WithinTransaction(ctx context.Context, fn func(TransactionStore) error) error {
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
	operations            []string
	adminErr              error
	lockedReplacement     LockedReplacement
	lockReplacementErr    error
	currentTime           time.Time
	currentTimeErr        error
	deliveryConfiguration orders.DeliveryConfiguration
	deliveryErr           error
	consumeRecord         ConsumeReplacementStockRecord
	consumeErr            error
	prepareRecord         PrepareReplacementRecord
	prepareErr            error
	deliverRecord         DeliverReplacementRecord
	deliverErr            error
	order                 LockedOrder
	orderErr              error
	creditOwnerUserID     *int64
	creditOwnerCompanyID  *int64
	creditOwnerErr        error
	item                  LockedOrderItem
	itemErr               error
	available             bool
	capacityErr           error
	record                CreateClaimRecord
	inserted              Claim
	insertErr             error
	event                 CreateClaimEventRecord
	eventCalls            int
	eventErr              error
	lockedClaim           Claim
	lockClaimErr          error
	resolved              Claim
	resolveRecord         ResolveClaimRecord
	resolveErr            error
	outcome               ClaimOutcome
	outcomeRecord         CreateClaimOutcomeRecord
	outcomeErr            error
	sourceInvoiceID       int64
	sourceInvoiceErr      error
	creditQuantityRange   CreditQuantityRange
	creditQuantityErr     error
	creditNote            CreditNote
	creditNoteRecord      CreateCreditNoteRecord
	creditNoteErr         error
	replacementProductID  int64
	replacementProductErr error
	replacement           Replacement
	replacementRecord     CreateReplacementRecord
	replacementErr        error
	replacementEvent      CreateReplacementEventRecord
	replacementEventErr   error
	detail                ClaimDetail
	detailErr             error
}

func (store *creationStoreDouble) LockAdmin(context.Context, int64) error {
	store.operations = append(store.operations, "admin")
	return store.adminErr
}
func (store *creationStoreDouble) LockReplacement(context.Context, int64) (LockedReplacement, error) {
	store.operations = append(store.operations, "lock-replacement")
	return store.lockedReplacement, store.lockReplacementErr
}
func (store *creationStoreDouble) CurrentTime(context.Context) (time.Time, error) {
	store.operations = append(store.operations, "time")
	return store.currentTime, store.currentTimeErr
}
func (store *creationStoreDouble) LoadDeliveryConfiguration(context.Context, time.Time) (orders.DeliveryConfiguration, error) {
	store.operations = append(store.operations, "delivery")
	return store.deliveryConfiguration, store.deliveryErr
}
func (store *creationStoreDouble) ConsumeReplacementStock(_ context.Context, record ConsumeReplacementStockRecord) error {
	store.operations = append(store.operations, "stock")
	store.consumeRecord = record
	return store.consumeErr
}
func (store *creationStoreDouble) UpdateReplacementPrepared(_ context.Context, record PrepareReplacementRecord) error {
	store.operations = append(store.operations, "prepare")
	store.prepareRecord = record
	return store.prepareErr
}
func (store *creationStoreDouble) UpdateReplacementDelivered(_ context.Context, record DeliverReplacementRecord) error {
	store.operations = append(store.operations, "deliver")
	store.deliverRecord = record
	return store.deliverErr
}
func (store *creationStoreDouble) LockOrder(context.Context, int64) (LockedOrder, error) {
	store.operations = append(store.operations, "order")
	return store.order, store.orderErr
}
func (store *creationStoreDouble) LockCreditOwner(_ context.Context, ownerUserID, ownerCompanyID *int64) error {
	store.operations = append(store.operations, "credit-owner")
	store.creditOwnerUserID = ownerUserID
	store.creditOwnerCompanyID = ownerCompanyID
	return store.creditOwnerErr
}
func (store *creationStoreDouble) LockReplacementProduct(_ context.Context, productID int64) error {
	store.operations = append(store.operations, "replacement-product")
	store.replacementProductID = productID
	return store.replacementProductErr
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
func (store *creationStoreDouble) LockClaim(context.Context, int64) (Claim, error) {
	store.operations = append(store.operations, "lock-claim")
	return store.lockedClaim, store.lockClaimErr
}
func (store *creationStoreDouble) LockSourceInvoice(context.Context, int64) (int64, error) {
	store.operations = append(store.operations, "invoice")
	return store.sourceInvoiceID, store.sourceInvoiceErr
}
func (store *creationStoreDouble) LoadAcceptedCreditQuantityRange(context.Context, int64, orders.Quantity) (CreditQuantityRange, error) {
	store.operations = append(store.operations, "credit-quantity")
	return store.creditQuantityRange, store.creditQuantityErr
}
func (store *creationStoreDouble) ResolveClaim(_ context.Context, record ResolveClaimRecord) (Claim, error) {
	store.operations = append(store.operations, "resolve")
	store.resolveRecord = record
	return store.resolved, store.resolveErr
}
func (store *creationStoreDouble) InsertClaimOutcome(_ context.Context, record CreateClaimOutcomeRecord) (ClaimOutcome, error) {
	store.operations = append(store.operations, "outcome")
	store.outcomeRecord = record
	return store.outcome, store.outcomeErr
}
func (store *creationStoreDouble) InsertCreditNote(_ context.Context, record CreateCreditNoteRecord) (CreditNote, error) {
	store.operations = append(store.operations, "credit-note")
	store.creditNoteRecord = record
	return store.creditNote, store.creditNoteErr
}
func (store *creationStoreDouble) InsertReplacement(_ context.Context, record CreateReplacementRecord) (Replacement, error) {
	store.operations = append(store.operations, "replacement")
	store.replacementRecord = record
	return store.replacement, store.replacementErr
}
func (store *creationStoreDouble) InsertReplacementEvent(_ context.Context, record CreateReplacementEventRecord) (ReplacementEvent, error) {
	store.operations = append(store.operations, "replacement-event")
	store.replacementEvent = record
	return ReplacementEvent{}, store.replacementEventErr
}
func (store *creationStoreDouble) LoadClaimDetail(context.Context, int64) (ClaimDetail, error) {
	store.operations = append(store.operations, "detail")
	return store.detail, store.detailErr
}

type readerDouble struct {
	page                  ClaimPage
	listErr               error
	listCalls             int
	detail                ClaimDetail
	getErr                error
	getCalls              int
	events                []ClaimEvent
	eventsErr             error
	eventCalls            int
	outcome               *ClaimOutcome
	outcomeErr            error
	outcomeCalls          int
	creditNote            *CreditNote
	creditNoteErr         error
	creditNoteCalls       int
	replacement           *Replacement
	replacementErr        error
	replacementCalls      int
	replacementEvents     []ReplacementEvent
	replacementEventsErr  error
	replacementEventCalls int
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
func (reader *readerDouble) GetClaimOutcome(context.Context, int64) (*ClaimOutcome, error) {
	reader.outcomeCalls++
	return reader.outcome, reader.outcomeErr
}
func (reader *readerDouble) GetCreditNote(context.Context, int64) (*CreditNote, error) {
	reader.creditNoteCalls++
	return reader.creditNote, reader.creditNoteErr
}
func (reader *readerDouble) GetReplacement(context.Context, int64) (*Replacement, error) {
	reader.replacementCalls++
	return reader.replacement, reader.replacementErr
}
func (reader *readerDouble) ListReplacementEvents(context.Context, int64) ([]ReplacementEvent, error) {
	reader.replacementEventCalls++
	return reader.replacementEvents, reader.replacementEventsErr
}

func mustClaimQuantity(t *testing.T, value string) orders.Quantity {
	t.Helper()
	quantity, err := orders.ParseQuantity(value)
	if err != nil {
		t.Fatal(err)
	}
	return quantity
}

func mustClaimPrice(t *testing.T, value int32) orders.UnitPriceCents {
	t.Helper()
	price, err := orders.NewUnitPriceCents(value)
	if err != nil {
		t.Fatal(err)
	}
	return price
}

func mustClaimVATRate(t *testing.T, value string) orders.VATRate {
	t.Helper()
	rate, err := orders.ParseVATRate(value)
	if err != nil {
		t.Fatal(err)
	}
	return rate
}

func mustClaimCents(t *testing.T, value string) orders.Cents {
	t.Helper()
	amount, err := orders.ParseCents(value)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}
