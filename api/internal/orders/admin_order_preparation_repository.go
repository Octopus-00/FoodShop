package orders

import (
	"context"
	"time"
)

func (store *TransactionStore) SetOrderPreparation(ctx context.Context, orderID int64, updatedAt time.Time) error {
	tag, err := store.db.Exec(ctx, `UPDATE orders
SET status='PREPARATION', updated_at=$2
WHERE id=$1 AND status='VALIDATED'`, orderID, updatedAt)
	if err != nil {
		return mapOrderWriteError("start order preparation", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidOrderTransition
	}
	return nil
}
