package orders

import (
	"context"
	"errors"
	"time"

	"foodshop/api/internal/packaging"
	"github.com/jackc/pgx/v5"
)

func (store *TransactionStore) FindAuthoritativeInvoiceID(ctx context.Context, orderID int64) (int64, error) {
	var invoiceID int64
	err := store.db.QueryRow(ctx, `SELECT id FROM invoices WHERE order_id=$1`, orderID).Scan(&invoiceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrPackagingInvoiceRequired
	}
	if err != nil {
		return 0, newOrderRepositoryFailure("find packaging invoice", err)
	}
	return invoiceID, nil
}

func (store *TransactionStore) LockActivePackagingTypes(ctx context.Context) ([]packaging.Type, error) {
	// La livraison fige les types actifs sous verrous partagés avant d'écrire les
	// snapshots Invoice et les mouvements ; leur définition ne peut pas changer
	// au milieu de cette même transaction.
	rows, err := store.db.Query(ctx, `SELECT id,name,unit_value_cents,active,sort_order
FROM packaging_types WHERE active=TRUE ORDER BY sort_order,id FOR SHARE`)
	if err != nil {
		return nil, newOrderRepositoryFailure("lock packaging types", err)
	}
	defer rows.Close()
	types := make([]packaging.Type, 0)
	for rows.Next() {
		var item packaging.Type
		if err := rows.Scan(&item.ID, &item.Name, &item.UnitValueCents, &item.Active, &item.SortOrder); err != nil {
			return nil, newOrderRepositoryFailure("scan packaging type", err)
		}
		types = append(types, item)
	}
	if err := rows.Err(); err != nil {
		return nil, newOrderRepositoryFailure("iterate packaging types", err)
	}
	return types, nil
}

func (store *TransactionStore) InsertInvoicePackagingLine(ctx context.Context, invoiceID int64, itemType packaging.Type, quantities DeliveredPackaging) error {
	_, err := store.db.Exec(ctx, `INSERT INTO invoice_packaging_lines
(invoice_id,packaging_type_id,name_snapshot,unit_value_cents_snapshot,sort_order_snapshot,delivered_quantity,returned_quantity)
VALUES ($1,$2,$3,$4,$5,$6,$7)`, invoiceID, itemType.ID, itemType.Name, itemType.UnitValueCents, itemType.SortOrder, quantities.DeliveredQuantity, quantities.ReturnedQuantity)
	if err != nil {
		return mapOrderWriteError("insert invoice packaging line", err)
	}
	return nil
}

func (store *TransactionStore) InsertPackagingMovement(ctx context.Context, companyID, orderID, packagingTypeID int64, movementType string, quantityDelta, actorID int64, occurredAt time.Time) error {
	_, err := store.db.Exec(ctx, `INSERT INTO packaging_movements
(company_id,order_id,packaging_type_id,movement_type,quantity_delta,reason,created_by_user_id,occurred_at)
VALUES ($1,$2,$3,$4,$5,NULL,$6,$7)`, companyID, orderID, packagingTypeID, movementType, quantityDelta, actorID, occurredAt)
	if err != nil {
		return mapOrderWriteError("insert packaging movement", err)
	}
	return nil
}
