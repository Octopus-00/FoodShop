package stock

import "context"

const movementWhereSQL = `($1='' OR sm.movement_type::text=$1)
AND ($2::bigint IS NULL OR sm.product_id=$2)
AND ($3='' OR sm.product_reference ILIKE $3 ESCAPE '\' OR sm.product_name ILIKE $3 ESCAPE '\')`

const countMovementsSQL = `SELECT COUNT(*) FROM stock_movements sm WHERE ` + movementWhereSQL + `;`

const listMovementsSQL = `SELECT sm.id,sm.product_id,sm.product_reference,sm.product_name,
 sm.movement_type::text,sm.quantity::text,sm.quantity_before::text,sm.quantity_after::text,
 sm.reason,sm.created_by,sm.created_at,sm.order_item_id,
 CASE WHEN u.id IS NULL THEN NULL ELSE CONCAT_WS(' ',u.first_name,u.last_name) END,
 u.email,o.id,o.order_number
FROM stock_movements sm
LEFT JOIN users u ON u.id=sm.created_by
LEFT JOIN order_items oi ON oi.id=sm.order_item_id
LEFT JOIN orders o ON o.id=oi.order_id
WHERE ` + movementWhereSQL + `
ORDER BY sm.created_at DESC,sm.id DESC OFFSET $4 LIMIT $5;`

// La référence et le nom viennent du snapshot du mouvement, pas du Product
// courant. Les jointures servent uniquement à enrichir l'acteur et l'Order
// encore accessibles sans réécrire l'historique si ces relations évoluent.
func (repository *Repository) ListMovements(ctx context.Context, query MovementQuery) (MovementPage, error) {
	offset, err := offset(query.Page, query.Limit)
	if err != nil || !validMovementType(query.Type) || len([]rune(query.Search)) > 100 {
		return MovementPage{}, ErrInvalidQuery
	}
	pattern := ""
	if query.Search != "" {
		pattern = "%" + escapeLike(query.Search) + "%"
	}
	var total int64
	if err := repository.db.QueryRow(ctx, countMovementsSQL, query.Type, query.ProductID, pattern).Scan(&total); err != nil {
		return MovementPage{}, failure("count movements", err)
	}
	rows, err := repository.db.Query(ctx, listMovementsSQL, query.Type, query.ProductID, pattern, offset, query.Limit)
	if err != nil {
		return MovementPage{}, failure("list movements", err)
	}
	defer rows.Close()
	items := make([]Movement, 0)
	for rows.Next() {
		var movement Movement
		var orderID *int64
		var orderNumber *string
		if err := rows.Scan(&movement.ID, &movement.ProductID, &movement.ProductReference, &movement.ProductName,
			&movement.MovementType, &movement.Quantity, &movement.QuantityBefore, &movement.QuantityAfter,
			&movement.Reason, &movement.CreatedBy, &movement.CreatedAt, &movement.OrderItemID,
			&movement.ActorName, &movement.ActorEmail, &orderID, &orderNumber); err != nil {
			return MovementPage{}, failure("scan movement", err)
		}
		if orderID != nil && orderNumber != nil {
			movement.Order = &MovementOrder{ID: *orderID, OrderNumber: *orderNumber}
		}
		items = append(items, movement)
	}
	if err := rows.Err(); err != nil {
		return MovementPage{}, failure("iterate movements", err)
	}
	return MovementPage{Items: items, Page: query.Page, Limit: query.Limit, Total: total}, nil
}
