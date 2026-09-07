package orders

import (
	"context"
	"time"
)

func (store *TransactionStore) SetOrderDelivered(ctx context.Context, orderID int64, updatedAt time.Time) error {
	tag, err := store.db.Exec(ctx, `UPDATE orders
SET status='DELIVERED', updated_at=$2
WHERE id=$1 AND status='DELIVERY'`, orderID, updatedAt)
	if err != nil {
		return mapOrderWriteError("mark order delivered", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidOrderTransition
	}
	return nil
}
