package orders

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrInvalidCreditSettlement = errors.New("invalid Credit Note settlement")

// CreditSettlementOwner identifies the economic owner of an Invoice and its
// Credit Notes. Exactly one identifier must be present.
type CreditSettlementOwner struct {
	UserID    *int64
	CompanyID *int64
}

// CreditSettlementInvoice is an Invoice already created in the caller's
// transaction. Its TTC is an immutable financial snapshot.
type CreditSettlementInvoice struct {
	ID       int64
	TotalTTC Cents
}

type CreditNoteUsage struct {
	ID           int64
	CreditNoteID int64
	InvoiceID    int64
	Amount       Cents
	UsedAt       time.Time
}

type CreditSettlement struct {
	CreditApplied Cents
	AmountDue     Cents
	Usages        []CreditNoteUsage
}

type availableCreditNote struct {
	ID              int64
	SourceInvoiceID int64
	Remaining       Cents
	CreatedAt       time.Time
}

type creditSettlementStore interface {
	LockCreditSettlementOwner(context.Context, CreditSettlementOwner) error
	LockAvailableCreditNotes(context.Context, CreditSettlementOwner, int64) ([]availableCreditNote, error)
	InsertAutomaticCreditNoteUsage(context.Context, int64, int64, Cents) (CreditNoteUsage, error)
	DecreaseCreditNoteBalance(context.Context, int64, Cents) (Cents, error)
	UpdateInvoiceCreditApplied(context.Context, int64, Cents) (Cents, Cents, error)
}

// SettleInvoiceCredits applique les Credit Notes disponibles dans la transaction
// existante. Les totaux originaux de l'Invoice restent intacts : usages,
// remaining_amount, credit_applied et amount_due matérialisent séparément le
// règlement. La fonction ne commence, ne commit ni ne rollback la transaction.
func (store *TransactionStore) SettleInvoiceCredits(
	ctx context.Context,
	invoice CreditSettlementInvoice,
	owner CreditSettlementOwner,
) (CreditSettlement, error) {
	return settleInvoiceCredits(ctx, store, invoice, owner)
}

func settleInvoiceCredits(
	ctx context.Context,
	store creditSettlementStore,
	invoice CreditSettlementInvoice,
	owner CreditSettlementOwner,
) (CreditSettlement, error) {
	zero, _ := ParseCents("0")
	if store == nil || invoice.ID <= 0 || !validCreditSettlementOwner(owner) {
		return CreditSettlement{}, ErrInvalidCreditSettlement
	}
	// Le verrou sur le propriétaire économique sérialise création d'avoirs et
	// règlements concurrents pour ce client, sans bloquer les autres clients.
	if err := store.LockCreditSettlementOwner(ctx, owner); err != nil {
		return CreditSettlement{}, err
	}
	notes, err := store.LockAvailableCreditNotes(ctx, owner, invoice.ID)
	if err != nil {
		return CreditSettlement{}, err
	}

	remainingDue := invoice.TotalTTC
	result := CreditSettlement{CreditApplied: zero, AmountDue: remainingDue, Usages: []CreditNoteUsage{}}
	for _, note := range notes {
		if remainingDue.Equal(zero) {
			break
		}
		if note.ID <= 0 || note.SourceInvoiceID <= 0 || !note.Remaining.AtLeastInt64(1) {
			return CreditSettlement{}, fmt.Errorf("%w: invalid available Credit Note", ErrInvalidCreditSettlement)
		}

		usageAmount := note.Remaining
		nextDue, subtractErr := remainingDue.Subtract(note.Remaining)
		if subtractErr != nil {
			if !errors.Is(subtractErr, ErrCentsOutOfRange) {
				return CreditSettlement{}, fmt.Errorf("%w: compare Credit Note balance", ErrInvalidCreditSettlement)
			}
			usageAmount = remainingDue
			nextDue = zero
		}
		usage, err := store.InsertAutomaticCreditNoteUsage(ctx, note.ID, invoice.ID, usageAmount)
		if err != nil {
			return CreditSettlement{}, err
		}
		if usage.CreditNoteID != note.ID || usage.InvoiceID != invoice.ID || !usage.Amount.Equal(usageAmount) {
			return CreditSettlement{}, fmt.Errorf("%w: inconsistent Credit Note usage", ErrInvalidCreditSettlement)
		}
		remainingBalance, err := store.DecreaseCreditNoteBalance(ctx, note.ID, usageAmount)
		if err != nil {
			return CreditSettlement{}, err
		}
		expectedBalance, err := note.Remaining.Subtract(usageAmount)
		if err != nil || !remainingBalance.Equal(expectedBalance) {
			return CreditSettlement{}, fmt.Errorf("%w: inconsistent Credit Note balance", ErrInvalidCreditSettlement)
		}
		result.Usages = append(result.Usages, usage)
		remainingDue = nextDue
	}

	creditApplied, err := invoice.TotalTTC.Subtract(remainingDue)
	if err != nil {
		return CreditSettlement{}, fmt.Errorf("%w: calculate applied Credit Notes", ErrInvalidCreditSettlement)
	}
	storedApplied, storedDue, err := store.UpdateInvoiceCreditApplied(ctx, invoice.ID, creditApplied)
	if err != nil {
		return CreditSettlement{}, err
	}
	if !storedApplied.Equal(creditApplied) || !storedDue.Equal(remainingDue) {
		return CreditSettlement{}, fmt.Errorf("%w: inconsistent Invoice settlement", ErrInvalidCreditSettlement)
	}
	result.CreditApplied = storedApplied
	result.AmountDue = storedDue
	return result, nil
}

func validCreditSettlementOwner(owner CreditSettlementOwner) bool {
	if (owner.UserID == nil) == (owner.CompanyID == nil) {
		return false
	}
	if owner.UserID != nil {
		return *owner.UserID > 0
	}
	return *owner.CompanyID > 0
}
