package orders

import (
	"context"
	"time"
)

func (store *TransactionStore) SetOrderDelivery(ctx context.Context, orderID int64, updatedAt time.Time) error {
	tag, err := store.db.Exec(ctx, `UPDATE orders
SET status='DELIVERY', updated_at=$2
WHERE id=$1 AND status='PREPARATION'`, orderID, updatedAt)
	if err != nil {
		return mapOrderWriteError("start order delivery", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidOrderTransition
	}
	return nil
}
