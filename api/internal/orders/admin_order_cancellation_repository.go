package orders

import (
	"context"
	"time"
)

func (store *TransactionStore) SetOrderCancelled(ctx context.Context, orderID int64, updatedAt time.Time) error {
	tag, err := store.db.Exec(ctx, `UPDATE orders
SET status='CANCELLED', updated_at=$2
WHERE id=$1 AND status='PENDING' AND payment_status='PENDING'`, orderID, updatedAt)
	if err != nil {
		return mapOrderWriteError("cancel order", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidOrderTransition
	}
	return nil
}
