package categories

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
	ErrCategoryNotFound     = errors.New("category not found")
	ErrCategoryNameConflict = errors.New("category name conflict")
	ErrCategoryInUse        = errors.New("category in use")
	ErrStaleCategory        = errors.New("stale category")
)

// DBTX permet d'utiliser le même Repository avec un pool, une connexion ou un
// double de test, sans exposer PostgreSQL aux couches supérieures.
type DBTX interface {
	Begin(context.Context) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type Repository struct{ db DBTX }

func NewRepository(db DBTX) *Repository { return &Repository{db: db} }

const categoryColumns = `id,name,active,display_order,created_at,updated_at`

func (r *Repository) Create(ctx context.Context, audience catalogaudience.Audience, name string, active bool) (Category, error) {
	category, err := scanCategory(r.db.QueryRow(ctx, `INSERT INTO categories(customer_type,name,active) VALUES($1,$2,$3) RETURNING `+categoryColumns, audience, name, active))
	if err != nil {
		return Category{}, mapCategoryWriteError("create", err)
	}
	return category, nil
}

func (r *Repository) List(ctx context.Context, audience catalogaudience.Audience) ([]Category, error) {
	rows, err := r.db.Query(ctx, `SELECT `+categoryColumns+` FROM categories WHERE customer_type=$1 ORDER BY display_order ASC,id ASC`, audience)
	if err != nil {
		return nil, repositoryError("list", err)
	}
	defer rows.Close()
	result := make([]Category, 0)
	for rows.Next() {
		item, scanErr := scanCategory(rows)
		if scanErr != nil {
			return nil, repositoryError("list scan", scanErr)
		}
		result = append(result, item)
	}
	if err = rows.Err(); err != nil {
		return nil, repositoryError("list rows", err)
	}
	return result, nil
}

// Reorder remplace atomiquement la séquence complète d'une audience. Le verrou
// de table est le même que celui pris par le trigger d'insertion de 070 : il
// sérialise Create, Update, Delete et les autres réordonnancements.
func (r *Repository) Reorder(ctx context.Context, audience catalogaudience.Audience, ids []int64) ([]Category, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, repositoryError("reorder begin", err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `LOCK TABLE categories IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return nil, repositoryError("reorder lock", err)
	}
	current, err := listCategories(ctx, tx, audience, ` FOR UPDATE`)
	if err != nil {
		return nil, repositoryError("reorder list", err)
	}
	if !sameCategoryIDs(current, ids) {
		return nil, ErrCategoryOrderConflict
	}
	if _, err = tx.Exec(ctx, `SET CONSTRAINTS uq_categories_customer_type_display_order DEFERRED`); err != nil {
		return nil, repositoryError("reorder defer", err)
	}
	command, err := tx.Exec(ctx, `WITH requested(id,position) AS (
		SELECT id,position FROM unnest($1::bigint[]) WITH ORDINALITY AS ordering(id,position)
	)
	UPDATE categories AS category SET display_order=requested.position::integer
	FROM requested WHERE category.id=requested.id AND category.customer_type=$2`, ids, audience)
	if err != nil {
		return nil, repositoryError("reorder update", err)
	}
	if command.RowsAffected() != int64(len(ids)) {
		return nil, ErrCategoryOrderConflict
	}
	values, err := listCategories(ctx, tx, audience, "")
	if err != nil {
		return nil, repositoryError("reorder result", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, repositoryError("reorder commit", err)
	}
	return values, nil
}

func listCategories(ctx context.Context, queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, audience catalogaudience.Audience, suffix string) ([]Category, error) {
	rows, err := queryer.Query(ctx, `SELECT `+categoryColumns+` FROM categories WHERE customer_type=$1 ORDER BY display_order ASC,id ASC`+suffix, audience)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make([]Category, 0)
	for rows.Next() {
		value, scanErr := scanCategory(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func sameCategoryIDs(values []Category, ids []int64) bool {
	if len(values) != len(ids) {
		return false
	}
	seen := make(map[int64]struct{}, len(values))
	for _, value := range values {
		seen[value.ID] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := seen[id]; !ok {
			return false
		}
	}
	return true
}

// Update verrouille d'abord la ligne. La comparaison de version et l'écriture
// forment ainsi une seule décision atomique, même avec deux requêtes concurrentes.
func (r *Repository) Update(ctx context.Context, audience catalogaudience.Audience, id int64, name string, active bool, expected time.Time) (Category, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Category{}, repositoryError("update begin", err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `LOCK TABLE categories IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return Category{}, repositoryError("update table lock", err)
	}
	current, err := scanCategory(tx.QueryRow(ctx, `SELECT `+categoryColumns+` FROM categories WHERE id=$1 AND customer_type=$2 FOR UPDATE`, id, audience))
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrCategoryNotFound
	}
	if err != nil {
		return Category{}, repositoryError("update lock", err)
	}
	if !current.UpdatedAt.Equal(expected) {
		return Category{}, ErrStaleCategory
	}
	updated, err := scanCategory(tx.QueryRow(ctx, `UPDATE categories SET name=$2,active=$3,updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=$1 RETURNING `+categoryColumns, id, name, active))
	if err != nil {
		return Category{}, mapCategoryWriteError("update", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Category{}, repositoryError("update commit", err)
	}
	return updated, nil
}

// Delete réutilise le même verrou/versioning. Les clés étrangères restent
// l'autorité finale pour empêcher la suppression d'une catégorie utilisée.
func (r *Repository) Delete(ctx context.Context, audience catalogaudience.Audience, id int64, expected time.Time) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return repositoryError("delete begin", err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `LOCK TABLE categories IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return repositoryError("delete table lock", err)
	}
	current, err := scanCategory(tx.QueryRow(ctx, `SELECT `+categoryColumns+` FROM categories WHERE id=$1 AND customer_type=$2 FOR UPDATE`, id, audience))
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCategoryNotFound
	}
	if err != nil {
		return repositoryError("delete lock", err)
	}
	if !current.UpdatedAt.Equal(expected) {
		return ErrStaleCategory
	}
	if _, err = tx.Exec(ctx, `DELETE FROM categories WHERE id=$1`, id); err != nil {
		if isConstraint(err, "23503", "fk_subcategory_category") || isConstraint(err, "23503", "fk_product_category_subcategory") {
			return categoryError("delete", ErrCategoryInUse, err)
		}
		return repositoryError("delete", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return repositoryError("delete commit", err)
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scanCategory(row scanner) (Category, error) {
	var value Category
	err := row.Scan(&value.ID, &value.Name, &value.Active, &value.DisplayOrder, &value.CreatedAt, &value.UpdatedAt)
	return value, err
}

func mapCategoryWriteError(operation string, err error) error {
	if isConstraint(err, "23505", "categories_name_ci_uidx") {
		return categoryError(operation, ErrCategoryNameConflict, err)
	}
	return repositoryError(operation, err)
}

func isConstraint(err error, code, name string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == name
}

type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database operation failed" }
func (e databaseCause) Unwrap() error { return e.cause }

func repositoryError(operation string, cause error) error {
	return fmt.Errorf("categories: %s: %w", operation, databaseCause{cause: cause})
}

type categoryCause struct{ kind, cause error }

func (e categoryCause) Error() string   { return e.kind.Error() }
func (e categoryCause) Unwrap() []error { return []error{e.kind, e.cause} }

func categoryError(operation string, kind, cause error) error {
	return fmt.Errorf("categories: %s: %w", operation, categoryCause{kind: kind, cause: cause})
}
