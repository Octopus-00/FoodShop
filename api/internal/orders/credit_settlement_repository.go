package orders

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (store *TransactionStore) LockCreditSettlementOwner(ctx context.Context, owner CreditSettlementOwner) error {
	// Le verrou du propriétaire économique établit un ordre unique avant les
	// verrous sur ses Credit Notes : deux règlements concurrents du même compte
	// ne peuvent pas consommer le même solde disponible.
	query := `SELECT id FROM users WHERE id=$1 FOR UPDATE`
	identifier := owner.UserID
	if owner.CompanyID != nil {
		query = `SELECT id FROM companies WHERE id=$1 FOR UPDATE`
		identifier = owner.CompanyID
	}
	if identifier == nil {
		return ErrInvalidCreditSettlement
	}
	var lockedID int64
	if err := store.db.QueryRow(ctx, query, *identifier).Scan(&lockedID); err != nil {
		return newCreditSettlementRepositoryFailure("lock owner", err)
	}
	return nil
}

func (store *TransactionStore) LockAvailableCreditNotes(
	ctx context.Context,
	owner CreditSettlementOwner,
	targetInvoiceID int64,
) ([]availableCreditNote, error) {
	query := `SELECT id,source_invoice_id,remaining_amount_cents::text,created_at
FROM credit_notes
WHERE owner_user_id=$1 AND owner_company_id IS NULL
  AND remaining_amount_cents>0 AND source_invoice_id<>$2
ORDER BY created_at ASC,id ASC
FOR UPDATE`
	identifier := owner.UserID
	if owner.CompanyID != nil {
		query = `SELECT id,source_invoice_id,remaining_amount_cents::text,created_at
FROM credit_notes
WHERE owner_company_id=$1 AND owner_user_id IS NULL
  AND remaining_amount_cents>0 AND source_invoice_id<>$2
ORDER BY created_at ASC,id ASC
FOR UPDATE`
		identifier = owner.CompanyID
	}
	if identifier == nil {
		return nil, ErrInvalidCreditSettlement
	}
	rows, err := store.db.Query(ctx, query, *identifier, targetInvoiceID)
	if err != nil {
		return nil, newCreditSettlementRepositoryFailure("lock available Credit Notes", err)
	}
	defer rows.Close()
	notes := make([]availableCreditNote, 0)
	for rows.Next() {
		var note availableCreditNote
		var remaining string
		if err := rows.Scan(&note.ID, &note.SourceInvoiceID, &remaining, &note.CreatedAt); err != nil {
			return nil, newCreditSettlementRepositoryFailure("scan available Credit Note", err)
		}
		note.Remaining, err = ParseCents(remaining)
		if err != nil {
			return nil, newCreditSettlementRepositoryFailure("parse available Credit Note", err)
		}
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		return nil, newCreditSettlementRepositoryFailure("iterate available Credit Notes", err)
	}
	return notes, nil
}

func (store *TransactionStore) InsertAutomaticCreditNoteUsage(
	ctx context.Context,
	creditNoteID, invoiceID int64,
	amount Cents,
) (CreditNoteUsage, error) {
	var usage CreditNoteUsage
	var storedAmount string
	err := store.db.QueryRow(ctx, `INSERT INTO credit_note_usages
    (credit_note_id,invoice_id,amount_cents,created_by_user_id)
VALUES($1,$2,$3::NUMERIC,NULL)
RETURNING id,credit_note_id,invoice_id,amount_cents::text,used_at`,
		creditNoteID, invoiceID, amount.PostgreSQLString(),
	).Scan(&usage.ID, &usage.CreditNoteID, &usage.InvoiceID, &storedAmount, &usage.UsedAt)
	if err != nil {
		return CreditNoteUsage{}, newCreditSettlementRepositoryFailure("insert Credit Note usage", err)
	}
	usage.Amount, err = ParseCents(storedAmount)
	if err != nil {
		return CreditNoteUsage{}, newCreditSettlementRepositoryFailure("parse Credit Note usage", err)
	}
	return usage, nil
}

func (store *TransactionStore) DecreaseCreditNoteBalance(ctx context.Context, creditNoteID int64, amount Cents) (Cents, error) {
	var remaining string
	err := store.db.QueryRow(ctx, `UPDATE credit_notes
SET remaining_amount_cents=remaining_amount_cents-$2::NUMERIC
WHERE id=$1 AND remaining_amount_cents>=$2::NUMERIC
RETURNING remaining_amount_cents::text`, creditNoteID, amount.PostgreSQLString()).Scan(&remaining)
	if errors.Is(err, pgx.ErrNoRows) {
		return Cents{}, newCreditSettlementRepositoryFailure("decrease Credit Note balance", errors.New("no Credit Note balance updated"))
	}
	if err != nil {
		return Cents{}, newCreditSettlementRepositoryFailure("decrease Credit Note balance", err)
	}
	parsed, err := ParseCents(remaining)
	if err != nil {
		return Cents{}, newCreditSettlementRepositoryFailure("parse Credit Note balance", err)
	}
	return parsed, nil
}

func (store *TransactionStore) UpdateInvoiceCreditApplied(
	ctx context.Context,
	invoiceID int64,
	amount Cents,
) (Cents, Cents, error) {
	var applied, due string
	err := store.db.QueryRow(ctx, `UPDATE invoices
SET credit_applied_cents=$2::NUMERIC
WHERE id=$1
RETURNING credit_applied_cents::text,amount_due_cents::text`, invoiceID, amount.PostgreSQLString()).Scan(&applied, &due)
	if errors.Is(err, pgx.ErrNoRows) {
		return Cents{}, Cents{}, newCreditSettlementRepositoryFailure("update Invoice settlement", errors.New("Invoice not found"))
	}
	if err != nil {
		return Cents{}, Cents{}, newCreditSettlementRepositoryFailure("update Invoice settlement", err)
	}
	parsedApplied, err := ParseCents(applied)
	if err != nil {
		return Cents{}, Cents{}, newCreditSettlementRepositoryFailure("parse Invoice applied Credit Notes", err)
	}
	parsedDue, err := ParseCents(due)
	if err != nil {
		return Cents{}, Cents{}, newCreditSettlementRepositoryFailure("parse Invoice amount due", err)
	}
	return parsedApplied, parsedDue, nil
}

type creditSettlementRepositoryFailure struct {
	operation string
	cause     error
}

func (failure creditSettlementRepositoryFailure) Error() string {
	return fmt.Sprintf("Credit Note settlement repository: %s failed", failure.operation)
}

func (failure creditSettlementRepositoryFailure) Unwrap() error { return failure.cause }

func newCreditSettlementRepositoryFailure(operation string, cause error) error {
	return creditSettlementRepositoryFailure{operation: operation, cause: cause}
}
