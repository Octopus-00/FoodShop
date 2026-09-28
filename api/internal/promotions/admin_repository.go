package promotions

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

var ErrPromotionExists = errors.New("promotion already exists")

type rowsDB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

const adminPromotionWhere = `
WHERE ($1 = '' OR p.reference ILIKE '%' || $1 || '%' ESCAPE '\' OR p.name ILIKE '%' || $1 || '%' ESCAPE '\')
AND ($2 = '' OR CASE
  WHEN NOT pp.active THEN 'INACTIVE'
  WHEN pp.ends_at IS NOT NULL AND $3 >= pp.ends_at THEN 'EXPIRED'
  WHEN pp.starts_at IS NOT NULL AND $3 < pp.starts_at THEN 'SCHEDULED'
  ELSE 'EFFECTIVE'
END = $2)`

const countAdminPromotionsSQL = `SELECT COUNT(*)
FROM product_promotions pp JOIN products p ON p.id = pp.product_id
` + adminPromotionWhere

const listAdminPromotionsSQL = `SELECT pp.id, pp.product_id, pp.promotional_price_cents, pp.minimum_quantity,
 pp.starts_at, pp.ends_at, pp.active, pp.created_at, pp.updated_at,
 p.reference, p.name, p.price_cents,
 CASE WHEN NOT pp.active THEN 'INACTIVE'
      WHEN pp.ends_at IS NOT NULL AND $3 >= pp.ends_at THEN 'EXPIRED'
      WHEN pp.starts_at IS NOT NULL AND $3 < pp.starts_at THEN 'SCHEDULED'
      ELSE 'EFFECTIVE' END
FROM product_promotions pp JOIN products p ON p.id = pp.product_id
` + adminPromotionWhere + `
ORDER BY pp.updated_at DESC, pp.id DESC LIMIT $4 OFFSET $5`

func (r *Repository) ListAdmin(ctx context.Context, input AdminListInput) (AdminListResult, error) {
	db, ok := r.db.(rowsDB)
	if !ok {
		return AdminListResult{}, repositoryError("list", errors.New("query unsupported"))
	}
	search := escapePromotionLike(strings.TrimSpace(input.Search))
	var result AdminListResult
	if err := r.db.QueryRow(ctx, countAdminPromotionsSQL, search, input.Status, input.Now).Scan(&result.Total); err != nil {
		return result, repositoryError("list count", err)
	}
	rows, err := db.Query(ctx, listAdminPromotionsSQL, search, input.Status, input.Now, input.Limit, (input.Page-1)*input.Limit)
	if err != nil {
		return result, repositoryError("list rows", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item AdminPromotion
		if err := rows.Scan(&item.ID, &item.ProductID, &item.PromotionalPriceCents, &item.MinimumQuantity, &item.StartsAt, &item.EndsAt,
			&item.Active, &item.CreatedAt, &item.UpdatedAt, &item.ProductReference, &item.ProductName,
			&item.NormalPriceCents, &item.Status); err != nil {
			return result, repositoryError("list scan", err)
		}
		promotion := item.Promotion
		result.Items = append(result.Items, AdminPromotionListItem{ProductID: item.ProductID,
			ProductReference: item.ProductReference, ProductName: item.ProductName,
			NormalPriceCents: item.NormalPriceCents, Promotion: &promotion, Status: item.Status})
	}
	if err := rows.Err(); err != nil {
		return result, repositoryError("list iterate", err)
	}
	return result, nil
}

const getAdminPromotionSQL = `SELECT pp.id, pp.product_id, pp.promotional_price_cents, pp.minimum_quantity,
 pp.starts_at, pp.ends_at, pp.active, pp.created_at, pp.updated_at,
 p.reference, p.name, p.price_cents, ''
FROM product_promotions pp JOIN products p ON p.id=pp.product_id WHERE pp.id=$1`

func (r *Repository) GetAdmin(ctx context.Context, id int64) (AdminPromotion, error) {
	var item AdminPromotion
	err := r.db.QueryRow(ctx, getAdminPromotionSQL, id).Scan(&item.ID, &item.ProductID, &item.PromotionalPriceCents,
		&item.MinimumQuantity, &item.StartsAt, &item.EndsAt, &item.Active, &item.CreatedAt, &item.UpdatedAt,
		&item.ProductReference, &item.ProductName, &item.NormalPriceCents, &item.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return item, ErrPromotionNotFound
	}
	if err != nil {
		return item, repositoryError("get admin", err)
	}
	return item, nil
}

func escapePromotionLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

const createAdminPromotionSQL = `INSERT INTO product_promotions
(product_id, promotional_price_cents, minimum_quantity, starts_at, ends_at, active)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING id, product_id, promotional_price_cents, minimum_quantity, starts_at, ends_at, active, created_at, updated_at`

func (r *Repository) CreateAdmin(ctx context.Context, input AdminCreateInput) (Promotion, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Promotion{}, repositoryError("create admin begin", err)
	}
	defer tx.Rollback(ctx)
	// Toutes les écritures Promotion prennent d'abord le verrou du Product :
	// les API legacy et Admin partagent ainsi le même ordre de sérialisation.
	if err = lockProduct(ctx, tx, input.ProductID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Promotion{}, ErrProductNotFound
		}
		return Promotion{}, repositoryError("create admin lock product", err)
	}
	p, err := scanPromotion(tx.QueryRow(ctx, createAdminPromotionSQL, input.ProductID, input.PromotionalPriceCents, input.MinimumQuantity, input.StartsAt, input.EndsAt, input.Active))
	if err != nil {
		if isConstraint(err, "23505", "uq_product_promotions_product_id") {
			return Promotion{}, ErrPromotionExists
		}
		return Promotion{}, mapWriteError("create admin", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Promotion{}, repositoryError("create admin commit", err)
	}
	return p, nil
}

const updateAdminPromotionSQL = `UPDATE product_promotions SET promotional_price_cents=$2, minimum_quantity=$3, starts_at=$4, ends_at=$5, active=$6, updated_at=NOW()
WHERE id=$1 RETURNING id, product_id, promotional_price_cents, minimum_quantity, starts_at, ends_at, active, created_at, updated_at`

func (r *Repository) UpdateAdmin(ctx context.Context, id int64, input AdminUpdateInput) (Promotion, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Promotion{}, repositoryError("update admin begin", err)
	}
	defer tx.Rollback(ctx)
	var productID int64
	if err = tx.QueryRow(ctx, `SELECT product_id FROM product_promotions WHERE id=$1`, id).Scan(&productID); errors.Is(err, pgx.ErrNoRows) {
		return Promotion{}, ErrPromotionNotFound
	} else if err != nil {
		return Promotion{}, repositoryError("update admin resolve", err)
	}
	if err = lockProduct(ctx, tx, productID); err != nil {
		return Promotion{}, repositoryError("update admin lock product", err)
	}
	p, err := scanPromotion(tx.QueryRow(ctx, updateAdminPromotionSQL, id, input.PromotionalPriceCents, input.MinimumQuantity, input.StartsAt, input.EndsAt, input.Active))
	if errors.Is(err, pgx.ErrNoRows) {
		return Promotion{}, ErrPromotionNotFound
	}
	if err != nil {
		return Promotion{}, mapWriteError("update admin", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Promotion{}, repositoryError("update admin commit", err)
	}
	return p, nil
}

func (r *Repository) DisableAdmin(ctx context.Context, id int64) error {
	var found int64
	err := r.db.QueryRow(ctx, `UPDATE product_promotions SET active=FALSE, updated_at=NOW() WHERE id=$1 RETURNING id`, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPromotionNotFound
	}
	if err != nil {
		return repositoryError("disable admin", err)
	}
	return nil
}
