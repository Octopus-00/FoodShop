package promotions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrPromotionNotFound      = errors.New("promotion not found")
	ErrProductNotFound        = errors.New("product not found")
	ErrPromotionPriceConflict = errors.New("promotion price conflict")
)

// DB décrit les deux capacités du pool utilisées par ce repository. La
// transaction concrète pgx expose ensuite QueryRow, Exec, Commit et Rollback.
type DB interface {
	Begin(context.Context) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Repository struct{ db DB }

func NewRepository(db DB) *Repository { return &Repository{db: db} }

const promotionColumns = `
    id,
    product_id,
    promotional_price_cents,
    minimum_quantity,
    starts_at,
    ends_at,
    active,
    created_at,
    updated_at`

const getByProductIDSQL = `SELECT` + promotionColumns + `
FROM product_promotions
WHERE product_id = $1;`

// GetByProductID ne fait pas une seconde lecture Product : produit absent et
// produit sans promotion ont le même résultat de persistance pour cette méthode.
func (r *Repository) GetByProductID(ctx context.Context, productID int64) (Promotion, error) {
	promotion, err := scanPromotion(r.db.QueryRow(ctx, getByProductIDSQL, productID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Promotion{}, ErrPromotionNotFound
	}
	if err != nil {
		return Promotion{}, repositoryError("get by product id", err)
	}
	return promotion, nil
}

const lockProductSQL = `SELECT 1
FROM products
WHERE id = $1
FOR UPDATE;`

const upsertSQL = `INSERT INTO product_promotions (
    product_id,
    promotional_price_cents,
    minimum_quantity,
    starts_at,
    ends_at,
    active
)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (product_id)
DO UPDATE SET
    promotional_price_cents = EXCLUDED.promotional_price_cents,
    minimum_quantity = EXCLUDED.minimum_quantity,
    starts_at = EXCLUDED.starts_at,
    ends_at = EXCLUDED.ends_at,
    active = EXCLUDED.active,
    updated_at = NOW()
RETURNING` + promotionColumns + `;`

// Upsert verrouille toujours Product avant d'écrire Promotion. Cette convention
// sérialise la promotion avec une modification concurrente du prix normal ; les
// triggers 042 restent la dernière barrière, y compris pour du SQL direct.
// Le Repository transmet les valeurs sans refaire les validations du futur Service.
func (r *Repository) Upsert(ctx context.Context, productID int64, promotionalPriceCents int32,
	minimumQuantity *int32, startsAt, endsAt *time.Time, active bool) (Promotion, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Promotion{}, repositoryError("upsert begin", err)
	}
	defer tx.Rollback(ctx)

	if err = lockProduct(ctx, tx, productID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Promotion{}, ErrProductNotFound
		}
		return Promotion{}, repositoryError("upsert lock product", err)
	}

	promotion, err := scanPromotion(tx.QueryRow(ctx, upsertSQL,
		productID, promotionalPriceCents, minimumQuantity, startsAt, endsAt, active))
	if err != nil {
		return Promotion{}, mapWriteError("upsert", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Promotion{}, repositoryError("upsert commit", err)
	}
	return promotion, nil
}

const deleteByProductIDSQL = `DELETE FROM product_promotions
WHERE product_id = $1;`

// DeleteByProductID exige un Product existant mais accepte l'absence de sa
// promotion. Le verrou Product précède le DELETE comme il précède l'UPSERT.
func (r *Repository) DeleteByProductID(ctx context.Context, productID int64) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return repositoryError("delete begin", err)
	}
	defer tx.Rollback(ctx)

	if err = lockProduct(ctx, tx, productID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrProductNotFound
		}
		return repositoryError("delete lock product", err)
	}
	tag, err := tx.Exec(ctx, deleteByProductIDSQL, productID)
	if err != nil {
		return repositoryError("delete", err)
	}
	if affected := tag.RowsAffected(); affected > 1 {
		return repositoryError("delete", errors.New("unexpected affected row count"))
	}
	if err = tx.Commit(ctx); err != nil {
		return repositoryError("delete commit", err)
	}
	return nil
}

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func lockProduct(ctx context.Context, tx queryRower, productID int64) error {
	var exists int
	return tx.QueryRow(ctx, lockProductSQL, productID).Scan(&exists)
}

type scanner interface{ Scan(...any) error }

func scanPromotion(row scanner) (Promotion, error) {
	var promotion Promotion
	err := row.Scan(&promotion.ID, &promotion.ProductID,
		&promotion.PromotionalPriceCents, &promotion.MinimumQuantity, &promotion.StartsAt, &promotion.EndsAt,
		&promotion.Active, &promotion.CreatedAt, &promotion.UpdatedAt)
	if err != nil {
		return Promotion{}, err
	}
	return promotion, nil
}

func mapWriteError(operation string, cause error) error {
	switch {
	case isConstraint(cause, "23514", "chk_product_promotion_below_product_price"):
		return semanticError(operation, ErrPromotionPriceConflict, cause)
	case isConstraint(cause, "23503", "fk_promotion_product"):
		return semanticError(operation, ErrProductNotFound, cause)
	default:
		return repositoryError(operation, cause)
	}
}

func isConstraint(err error, code, name string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == name
}

type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database operation failed" }
func (e databaseCause) Unwrap() error { return e.cause }

func repositoryError(operation string, cause error) error {
	return fmt.Errorf("promotions: %s: %w", operation, databaseCause{cause: cause})
}

// semanticCause conserve simultanément la sentinelle et la cause PostgreSQL,
// sans publier le message potentiellement sensible du pilote dans Error().
type semanticCause struct {
	kind  error
	cause error
}

func (e semanticCause) Error() string   { return e.kind.Error() }
func (e semanticCause) Unwrap() []error { return []error{e.kind, e.cause} }

func semanticError(operation string, kind, cause error) error {
	return fmt.Errorf("promotions: %s: %w", operation, semanticCause{kind: kind, cause: cause})
}
