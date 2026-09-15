package orders

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestSettleInvoiceCreditsAlgorithm(t *testing.T) {
	ownerID := int64(7)
	instant := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name          string
		total         string
		notes         []string
		wantApplied   string
		wantDue       string
		wantUsages    []string
		wantBalances  []string
		wantOperation string
	}{
		{name: "no Credit Note", total: "1000", wantApplied: "0", wantDue: "1000",
			wantOperation: "lock-owner,lock-notes,update-invoice:0"},
		{name: "partial", total: "1000", notes: []string{"600"}, wantApplied: "600", wantDue: "400",
			wantUsages: []string{"600"}, wantBalances: []string{"0"}},
		{name: "Credit Note exceeds Invoice", total: "400", notes: []string{"600"}, wantApplied: "400", wantDue: "0",
			wantUsages: []string{"400"}, wantBalances: []string{"200"}},
		{name: "multiple FIFO", total: "600", notes: []string{"300", "500", "900"}, wantApplied: "600", wantDue: "0",
			wantUsages: []string{"300", "300"}, wantBalances: []string{"0", "200", "900"}},
		{name: "zero TTC", total: "0", notes: []string{"300"}, wantApplied: "0", wantDue: "0",
			wantBalances: []string{"300"}, wantOperation: "lock-owner,lock-notes,update-invoice:0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &creditSettlementStoreDouble{total: settlementCents(t, test.total), instant: instant}
			for index, amount := range test.notes {
				store.notes = append(store.notes, availableCreditNote{
					ID: int64(index + 1), SourceInvoiceID: int64(100 + index),
					Remaining: settlementCents(t, amount), CreatedAt: instant.Add(time.Duration(index) * time.Second),
				})
			}
			result, err := settleInvoiceCredits(context.Background(), store,
				CreditSettlementInvoice{ID: 42, TotalTTC: store.total}, CreditSettlementOwner{UserID: &ownerID})
			if err != nil {
				t.Fatal(err)
			}
			if result.CreditApplied.PostgreSQLString() != test.wantApplied || result.AmountDue.PostgreSQLString() != test.wantDue {
				t.Fatalf("settlement=%s/%s want=%s/%s", result.CreditApplied.PostgreSQLString(),
					result.AmountDue.PostgreSQLString(), test.wantApplied, test.wantDue)
			}
			if got := usageAmounts(result.Usages); fmt.Sprint(got) != fmt.Sprint(test.wantUsages) {
				t.Fatalf("usages=%v want=%v", got, test.wantUsages)
			}
			if test.wantBalances != nil {
				for index, expected := range test.wantBalances {
					if store.notes[index].Remaining.PostgreSQLString() != expected {
						t.Fatalf("balance %d=%s want=%s", index, store.notes[index].Remaining.PostgreSQLString(), expected)
					}
				}
			}
			if test.wantOperation != "" && fmt.Sprint(store.operations) != fmt.Sprint(splitOperations(test.wantOperation)) {
				t.Fatalf("operations=%v want=%v", store.operations, splitOperations(test.wantOperation))
			}
		})
	}
}

func TestSettleInvoiceCreditsRejectsInvalidOwnerBeforeStore(t *testing.T) {
	value := int64(1)
	for _, owner := range []CreditSettlementOwner{{}, {UserID: &value, CompanyID: &value}} {
		store := &creditSettlementStoreDouble{total: settlementCents(t, "1")}
		_, err := settleInvoiceCredits(context.Background(), store,
			CreditSettlementInvoice{ID: 1, TotalTTC: store.total}, owner)
		if !errors.Is(err, ErrInvalidCreditSettlement) || len(store.operations) != 0 {
			t.Fatalf("owner=%+v err=%v operations=%v", owner, err, store.operations)
		}
	}
}

func TestSettleInvoiceCreditsPropagatesIntermediateFailure(t *testing.T) {
	ownerID := int64(7)
	store := &creditSettlementStoreDouble{
		total: settlementCents(t, "1000"), failAt: "decrease",
		notes: []availableCreditNote{{ID: 1, SourceInvoiceID: 2, Remaining: settlementCents(t, "600")}},
	}
	_, err := settleInvoiceCredits(context.Background(), store,
		CreditSettlementInvoice{ID: 42, TotalTTC: store.total}, CreditSettlementOwner{UserID: &ownerID})
	if !errors.Is(err, errSettlementStoreDouble) {
		t.Fatalf("error=%v", err)
	}
	if fmt.Sprint(store.operations) != fmt.Sprint([]string{"lock-owner", "lock-notes", "insert:1:600", "decrease:1:600"}) {
		t.Fatalf("operations=%v", store.operations)
	}
}

var errSettlementStoreDouble = errors.New("settlement store failure")

type creditSettlementStoreDouble struct {
	total      Cents
	notes      []availableCreditNote
	operations []string
	instant    time.Time
	failAt     string
}

func (store *creditSettlementStoreDouble) LockCreditSettlementOwner(context.Context, CreditSettlementOwner) error {
	store.operations = append(store.operations, "lock-owner")
	if store.failAt == "owner" {
		return errSettlementStoreDouble
	}
	return nil
}

func (store *creditSettlementStoreDouble) LockAvailableCreditNotes(context.Context, CreditSettlementOwner, int64) ([]availableCreditNote, error) {
	store.operations = append(store.operations, "lock-notes")
	if store.failAt == "notes" {
		return nil, errSettlementStoreDouble
	}
	return append([]availableCreditNote(nil), store.notes...), nil
}

func (store *creditSettlementStoreDouble) InsertAutomaticCreditNoteUsage(_ context.Context, noteID, invoiceID int64, amount Cents) (CreditNoteUsage, error) {
	store.operations = append(store.operations, fmt.Sprintf("insert:%d:%s", noteID, amount.PostgreSQLString()))
	if store.failAt == "insert" {
		return CreditNoteUsage{}, errSettlementStoreDouble
	}
	return CreditNoteUsage{ID: int64(len(store.operations)), CreditNoteID: noteID, InvoiceID: invoiceID, Amount: amount, UsedAt: store.instant}, nil
}

func (store *creditSettlementStoreDouble) DecreaseCreditNoteBalance(_ context.Context, noteID int64, amount Cents) (Cents, error) {
	store.operations = append(store.operations, fmt.Sprintf("decrease:%d:%s", noteID, amount.PostgreSQLString()))
	if store.failAt == "decrease" {
		return Cents{}, errSettlementStoreDouble
	}
	for index := range store.notes {
		if store.notes[index].ID == noteID {
			remaining, err := store.notes[index].Remaining.Subtract(amount)
			if err != nil {
				return Cents{}, err
			}
			store.notes[index].Remaining = remaining
			return remaining, nil
		}
	}
	return Cents{}, errSettlementStoreDouble
}

func (store *creditSettlementStoreDouble) UpdateInvoiceCreditApplied(_ context.Context, _ int64, amount Cents) (Cents, Cents, error) {
	store.operations = append(store.operations, "update-invoice:"+amount.PostgreSQLString())
	if store.failAt == "invoice" {
		return Cents{}, Cents{}, errSettlementStoreDouble
	}
	due, err := store.total.Subtract(amount)
	return amount, due, err
}

func settlementCents(t *testing.T, value string) Cents {
	t.Helper()
	amount, err := ParseCents(value)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}

func usageAmounts(usages []CreditNoteUsage) []string {
	result := make([]string, 0, len(usages))
	for _, usage := range usages {
		result = append(result, usage.Amount.PostgreSQLString())
	}
	return result
}

func splitOperations(value string) []string {
	if value == "" {
		return nil
	}
	result := []string{}
	start := 0
	for index := range value {
		if value[index] == ',' {
			result = append(result, value[start:index])
			start = index + 1
		}
	}
	return append(result, value[start:])
}
