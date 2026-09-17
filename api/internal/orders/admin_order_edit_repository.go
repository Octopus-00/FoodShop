package orders

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const updateOrderItemSnapshotSQL = `UPDATE order_items
SET product_reference = $3,
    product_name = $4,
    product_detail = $5,
    quantity = $6::numeric,
    unit_price_cents = $7,
    line_total_cents = $8::numeric,
    product_origin = $9,
    product_unit = $10,
    vat_rate = $11::numeric,
    line_ht_exact_cents = $12::numeric,
    pricing_model = $13,
    package_weight_kg = $14::numeric
WHERE id = $1 AND order_id = $2;`

func (store *TransactionStore) UpdateOrderItemSnapshot(ctx context.Context, orderID, itemID int64, item PricedCheckoutItem) error {
	tag, err := store.db.Exec(ctx, updateOrderItemSnapshotSQL,
		itemID, orderID, item.ProductReference, item.ProductName, item.ProductDetail,
		item.Quantity.PostgreSQLString(), int32(item.UnitPrice), item.LineTotal.PostgreSQLString(),
		item.ProductOrigin, item.ProductUnit, item.VATRate.PostgreSQLString(), item.LineHTExact.PostgreSQLString(),
		item.PricingModel, item.PackageWeightKG,
	)
	if err != nil {
		return mapOrderWriteError("update order item", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrOrderItemNotFound
	}
	return nil
}

const deleteOrderItemSQL = `DELETE FROM order_items WHERE id = $1 AND order_id = $2;`

func (store *TransactionStore) DeleteOrderItem(ctx context.Context, orderID, itemID int64) error {
	tag, err := store.db.Exec(ctx, deleteOrderItemSQL, itemID, orderID)
	if err != nil {
		return mapOrderWriteError("delete order item", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrOrderItemNotFound
	}
	return nil
}

const updatePendingOrderTotalsSQL = `UPDATE orders
SET total_ht_exact_cents = $2::numeric,
    total_ht_cents = $3::numeric,
    total_vat_cents = $4::numeric,
    cash_rounding_cents = $5,
    total_ttc_cents = $6::numeric,
    total_ht_rounding_policy = 'CASH_0_05',
    total_ttc_rounding_policy = 'CASH_0_05',
    updated_at = $7
WHERE id = $1 AND status = 'PENDING';`

func (store *TransactionStore) UpdatePendingOrderTotals(ctx context.Context, orderID int64, totals Totals, updatedAt time.Time) error {
	tag, err := store.db.Exec(ctx, updatePendingOrderTotalsSQL, orderID,
		totals.TotalHTExact.PostgreSQLString(), totals.TotalHTCents.PostgreSQLString(),
		totals.TotalVATCents.PostgreSQLString(), int16(totals.CashRoundingCents),
		totals.TotalTTCCents.PostgreSQLString(), updatedAt,
	)
	if err != nil {
		return mapOrderWriteError("update order totals", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidOrderTransition
	}
	return nil
}

func mapAdminOrderEditWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_order_items_order_product" {
		return ErrDuplicateOrderProduct
	}
	return err
}
