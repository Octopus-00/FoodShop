package subcategories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrSubcategoryNotFound     = errors.New("subcategory not found")
	ErrSubcategoryNameConflict = errors.New("subcategory name conflict")
	ErrSubcategoryInUse        = errors.New("subcategory in use")
	ErrParentCategoryNotFound  = errors.New("parent category not found")
	ErrParentCategoryInactive  = errors.New("parent category inactive")
	ErrStaleSubcategory        = errors.New("stale subcategory")
)

type DBTX interface {
	Begin(context.Context) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}
type Repository struct{ db DBTX }

func NewRepository(db DBTX) *Repository { return &Repository{db: db} }

const subcategoryColumns = `id,category_id,name,active,display_order,created_at,updated_at`

// Create verrouille le parent exclusivement : ce verrou protège sa présence et
// sérialise aussi l'attribution de display_order pour ses nouveaux enfants.
func (r *Repository) Create(ctx context.Context, audience catalogaudience.Audience, categoryID int64, name string, active bool) (Subcategory, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Subcategory{}, repositoryError("create begin", err)
	}
	defer tx.Rollback(ctx)
	var parentActive bool
	err = tx.QueryRow(ctx, `SELECT active FROM categories WHERE id=$1 AND customer_type=$2 FOR UPDATE`, categoryID, audience).Scan(&parentActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subcategory{}, ErrParentCategoryNotFound
	}
	if err != nil {
		return Subcategory{}, repositoryError("create parent", err)
	}
	if !parentActive {
		return Subcategory{}, ErrParentCategoryInactive
	}
	value, err := scanSubcategory(tx.QueryRow(ctx, `INSERT INTO subcategories(customer_type,category_id,name,active) VALUES($1,$2,$3,$4) RETURNING `+subcategoryColumns, audience, categoryID, name, active))
	if err != nil {
		return Subcategory{}, mapSubcategoryWriteError("create", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Subcategory{}, repositoryError("create commit", err)
	}
	return value, nil
}

func (r *Repository) List(ctx context.Context, audience catalogaudience.Audience) ([]Subcategory, error) {
	rows, err := r.db.Query(ctx, `SELECT `+subcategoryColumns+` FROM subcategories WHERE customer_type=$1 ORDER BY category_id ASC,display_order ASC,id ASC`, audience)
	if err != nil {
		return nil, repositoryError("list", err)
	}
	defer rows.Close()
	values := make([]Subcategory, 0)
	for rows.Next() {
		value, scanErr := scanSubcategory(rows)
		if scanErr != nil {
			return nil, repositoryError("list scan", scanErr)
		}
		values = append(values, value)
	}
	if err = rows.Err(); err != nil {
		return nil, repositoryError("list rows", err)
	}
	return values, nil
}

// Update vérifie la version avant toute règle dépendant de l'état courant. Un
// changement de parent reste possible pour une sous-catégorie vide ; la FK
// composite le refuse si des Products l'utilisent encore.
func (r *Repository) Update(ctx context.Context, audience catalogaudience.Audience, id, categoryID int64, name string, active bool, expected time.Time) (Subcategory, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Subcategory{}, repositoryError("update begin", err)
	}
	defer tx.Rollback(ctx)
	current, err := scanSubcategory(tx.QueryRow(ctx, `SELECT `+subcategoryColumns+` FROM subcategories WHERE id=$1 AND customer_type=$2 FOR UPDATE`, id, audience))
	if errors.Is(err, pgx.ErrNoRows) {
		return Subcategory{}, ErrSubcategoryNotFound
	}
	if err != nil {
		return Subcategory{}, repositoryError("update lock", err)
	}
	if !current.UpdatedAt.Equal(expected) {
		return Subcategory{}, ErrStaleSubcategory
	}
	if current.CategoryID != categoryID {
		var parentActive bool
		err = tx.QueryRow(ctx, `SELECT active FROM categories WHERE id=$1 AND customer_type=$2 FOR UPDATE`, categoryID, audience).Scan(&parentActive)
		if errors.Is(err, pgx.ErrNoRows) {
			return Subcategory{}, ErrParentCategoryNotFound
		}
		if err != nil {
			return Subcategory{}, repositoryError("update parent", err)
		}
		if !parentActive {
			return Subcategory{}, ErrParentCategoryInactive
		}
	}
	value, err := scanSubcategory(tx.QueryRow(ctx, `UPDATE subcategories SET category_id=$2,name=$3,active=$4,updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=$1 RETURNING `+subcategoryColumns, id, categoryID, name, active))
	if err != nil {
		if isConstraint(err, "23503", "fk_product_category_subcategory") {
			return Subcategory{}, subcategoryError("update", ErrSubcategoryInUse, err)
		}
		return Subcategory{}, mapSubcategoryWriteError("update", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Subcategory{}, repositoryError("update commit", err)
	}
	return value, nil
}

// Delete sérialise DELETE et PUT sur la même ligne. Le nom exact de la FK réelle
// transforme une sous-catégorie utilisée en conflit métier contrôlé.
func (r *Repository) Delete(ctx context.Context, audience catalogaudience.Audience, id int64, expected time.Time) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return repositoryError("delete begin", err)
	}
	defer tx.Rollback(ctx)
	current, err := scanSubcategory(tx.QueryRow(ctx, `SELECT `+subcategoryColumns+` FROM subcategories WHERE id=$1 AND customer_type=$2 FOR UPDATE`, id, audience))
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSubcategoryNotFound
	}
	if err != nil {
		return repositoryError("delete lock", err)
	}
	if !current.UpdatedAt.Equal(expected) {
		return ErrStaleSubcategory
	}
	if _, err = tx.Exec(ctx, `DELETE FROM subcategories WHERE id=$1`, id); err != nil {
		if isConstraint(err, "23503", "fk_product_category_subcategory") {
			return subcategoryError("delete", ErrSubcategoryInUse, err)
		}
		return repositoryError("delete", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return repositoryError("delete commit", err)
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scanSubcategory(row scanner) (Subcategory, error) {
	var value Subcategory
	err := row.Scan(&value.ID, &value.CategoryID, &value.Name, &value.Active, &value.DisplayOrder, &value.CreatedAt, &value.UpdatedAt)
	return value, err
}
func mapSubcategoryWriteError(operation string, err error) error {
	switch {
	case isConstraint(err, "23503", "fk_subcategory_category"):
		return subcategoryError(operation, ErrParentCategoryNotFound, err)
	case isConstraint(err, "23505", "subcategories_category_name_ci_uidx"):
		return subcategoryError(operation, ErrSubcategoryNameConflict, err)
	default:
		return repositoryError(operation, err)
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
	return fmt.Errorf("subcategories: %s: %w", operation, databaseCause{cause})
}

type subcategoryCause struct{ kind, cause error }

func (e subcategoryCause) Error() string   { return e.kind.Error() }
func (e subcategoryCause) Unwrap() []error { return []error{e.kind, e.cause} }
func subcategoryError(operation string, kind, cause error) error {
	return fmt.Errorf("subcategories: %s: %w", operation, subcategoryCause{kind, cause})
}
