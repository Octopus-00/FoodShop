package orders

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (store *TransactionStore) RequireOrderInvoice(ctx context.Context, orderID int64) error {
	var invoiceID int64
	// FOR KEY SHARE maintient l'existence de la facture jusqu'au COMMIT tout en
	// laissant possibles les mises à jour qui ne changent pas sa clé.
	err := store.db.QueryRow(ctx, `SELECT id FROM invoices WHERE order_id=$1 FOR KEY SHARE`, orderID).Scan(&invoiceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvoiceRequired
	}
	if err != nil {
		return newOrderRepositoryFailure("require order invoice", err)
	}
	return nil
}

func (store *TransactionStore) SetOrderPaid(ctx context.Context, orderID int64, updatedAt time.Time) error {
	tag, err := store.db.Exec(ctx, `UPDATE orders
SET payment_status='PAID', updated_at=$2
WHERE id=$1 AND payment_status='PENDING'`, orderID, updatedAt)
	if err != nil {
		return mapOrderWriteError("mark order paid", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrPaymentAlreadyRecorded
	}
	return nil
}
