package packaging

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type transactionBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

func (repository *Repository) companyExists(ctx context.Context, companyID int64) error {
	var exists bool
	if err := repository.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM companies WHERE id=$1)`, companyID).Scan(&exists); err != nil {
		return errors.New("check packaging company")
	}
	if !exists {
		return ErrCompanyNotFound
	}
	return nil
}

// ListBalance dérive toute la projection depuis le ledger. Les types actifs
// sans mouvement restent visibles avec zéro ; un type inactif apparaît dès
// qu'une ligne historique existe, même si sa somme revient ensuite à zéro.
func (repository *Repository) ListBalance(ctx context.Context, companyID int64) ([]BalanceItem, error) {
	rows, err := repository.db.Query(ctx, `SELECT pt.id,pt.name,pt.unit_value_cents,pt.active,pt.sort_order,
COALESCE(SUM(pm.quantity_delta),0)::text
FROM packaging_types pt
JOIN companies company ON company.id=$1
LEFT JOIN packaging_movements pm ON pm.packaging_type_id=pt.id AND pm.company_id=$1
GROUP BY pt.id,pt.name,pt.unit_value_cents,pt.active,pt.sort_order
HAVING pt.active OR COUNT(pm.id)>0
ORDER BY pt.sort_order,pt.id`, companyID)
	if err != nil {
		return nil, errors.New("list packaging balance")
	}
	defer rows.Close()
	items := make([]BalanceItem, 0)
	for rows.Next() {
		var item BalanceItem
		if err := rows.Scan(&item.PackagingTypeID, &item.Name, &item.UnitValueCents, &item.Active, &item.SortOrder, &item.Balance); err != nil {
			return nil, errors.New("scan packaging balance")
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, errors.New("iterate packaging balance")
	}
	if len(items) == 0 {
		if err := repository.companyExists(ctx, companyID); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (repository *Repository) ListMovements(ctx context.Context, companyID int64) ([]Movement, error) {
	rows, err := repository.db.Query(ctx, `SELECT pm.id,pm.packaging_type_id,pt.name,pm.movement_type::text,
pm.quantity_delta::text,pm.occurred_at,pm.order_id,pm.reason,pm.created_by_user_id,pm.created_at
FROM packaging_movements pm
JOIN packaging_types pt ON pt.id=pm.packaging_type_id
WHERE pm.company_id=$1
ORDER BY pm.occurred_at DESC,pm.id DESC`, companyID)
	if err != nil {
		return nil, errors.New("list packaging movements")
	}
	defer rows.Close()
	items := make([]Movement, 0)
	for rows.Next() {
		var item Movement
		if err := rows.Scan(&item.ID, &item.PackagingTypeID, &item.PackagingTypeName, &item.MovementType, &item.QuantityDelta, &item.OccurredAt, &item.OrderID, &item.Reason, &item.CreatedByUserID, &item.CreatedAt); err != nil {
			return nil, errors.New("scan packaging movement")
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, errors.New("iterate packaging movements")
	}
	if len(items) == 0 {
		if err := repository.companyExists(ctx, companyID); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// CreateManualMovement verrouille la Company, ce qui sérialise notamment deux
// tentatives concurrentes de premier OPENING_BALANCE sans migration dédiée.
func (repository *Repository) CreateManualMovement(ctx context.Context, actorID, companyID int64, input CreateMovementInput) (CreateMovementResult, error) {
	beginner, ok := repository.db.(transactionBeginner)
	if !ok {
		return CreateMovementResult{}, errors.New("packaging transactions unavailable")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return CreateMovementResult{}, errors.New("begin packaging movement")
	}
	defer tx.Rollback(ctx)
	var companyActive bool
	if err := tx.QueryRow(ctx, `SELECT active FROM companies WHERE id=$1 FOR UPDATE`, companyID).Scan(&companyActive); errors.Is(err, pgx.ErrNoRows) {
		return CreateMovementResult{}, ErrCompanyNotFound
	} else if err != nil {
		return CreateMovementResult{}, errors.New("lock packaging company")
	}
	if !companyActive {
		return CreateMovementResult{}, ErrCompanyInactive
	}
	var typeName string
	if err := tx.QueryRow(ctx, `SELECT name FROM packaging_types WHERE id=$1`, input.PackagingTypeID).Scan(&typeName); errors.Is(err, pgx.ErrNoRows) {
		return CreateMovementResult{}, ErrPackagingTypeAbsent
	} else if err != nil {
		return CreateMovementResult{}, errors.New("find packaging type")
	}
	if input.MovementType == MovementOpeningBalance {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM packaging_movements WHERE company_id=$1 AND packaging_type_id=$2 AND movement_type='OPENING_BALANCE')`, companyID, input.PackagingTypeID).Scan(&exists); err != nil {
			return CreateMovementResult{}, errors.New("check opening balance")
		}
		if exists {
			return CreateMovementResult{}, ErrOpeningBalanceSet
		}
	}
	var delta int64
	if input.MovementType == MovementReturn {
		delta = -*input.Quantity
	} else {
		delta = *input.QuantityDelta
	}
	var result CreateMovementResult
	reason := input.Reason
	err = tx.QueryRow(ctx, `INSERT INTO packaging_movements
(company_id,order_id,packaging_type_id,movement_type,quantity_delta,reason,created_by_user_id,occurred_at)
VALUES ($1,NULL,$2,$3,$4,$5,$6,$7)
RETURNING id,packaging_type_id,$8,movement_type::text,quantity_delta::text,occurred_at,order_id,reason,created_by_user_id,created_at`,
		companyID, input.PackagingTypeID, input.MovementType, delta, reason, actorID, input.OccurredAt, typeName,
	).Scan(&result.Movement.ID, &result.Movement.PackagingTypeID, &result.Movement.PackagingTypeName,
		&result.Movement.MovementType, &result.Movement.QuantityDelta, &result.Movement.OccurredAt,
		&result.Movement.OrderID, &result.Movement.Reason, &result.Movement.CreatedByUserID, &result.Movement.CreatedAt)
	if err != nil {
		return CreateMovementResult{}, errors.New("insert packaging movement")
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_delta),0)::text FROM packaging_movements WHERE company_id=$1 AND packaging_type_id=$2`, companyID, input.PackagingTypeID).Scan(&result.Balance); err != nil {
		return CreateMovementResult{}, errors.New("read packaging balance")
	}
	if err := tx.Commit(ctx); err != nil {
		return CreateMovementResult{}, errors.New("commit packaging movement")
	}
	return result, nil
}
