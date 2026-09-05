package subcategories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Ces erreurs décrivent les résultats de persistance attendus sans publier les
// requêtes, les valeurs reçues ou les messages internes de PostgreSQL.
var (
	ErrSubcategoryNotFound     = errors.New("subcategory not found")
	ErrSubcategoryNameConflict = errors.New("subcategory name conflict")
	ErrSubcategoryInUse        = errors.New("subcategory in use")
	ErrParentCategoryNotFound  = errors.New("parent category not found")
)

// DBTX limite la dépendance du repository aux trois opérations SQL employées.
// *pgx.Conn, *pgxpool.Pool et les doubles de tests satisfont cette interface.
type DBTX interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type Repository struct{ db DBTX }

func NewRepository(db DBTX) *Repository { return &Repository{db: db} }

const createSQL = `INSERT INTO subcategories (
    category_id,
    name
)
VALUES ($1, $2)
RETURNING
    id,
    category_id,
    name,
    active,
    created_at,
    updated_at;`

// Create transmet le parent et le nom sans validation métier. Les contraintes
// sont reconnues par SQLSTATE et nom exact afin de ne pas reclasser une future FK.
func (r *Repository) Create(ctx context.Context, categoryID int64, name string) (Subcategory, error) {
	subcategory, err := scanSubcategory(r.db.QueryRow(ctx, createSQL, categoryID, name))
	if err != nil {
		switch {
		case isConstraint(err, "23503", "fk_subcategory_category"):
			return Subcategory{}, subcategoryError("create", ErrParentCategoryNotFound, err)
		case isConstraint(err, "23505", "subcategories_category_name_ci_uidx"):
			return Subcategory{}, subcategoryError("create", ErrSubcategoryNameConflict, err)
		default:
			return Subcategory{}, repositoryError("create", err)
		}
	}
	return subcategory, nil
}

const listSQL = `SELECT
    id,
    category_id,
    name,
    active,
    created_at,
    updated_at
FROM subcategories
ORDER BY category_id ASC, id ASC;`

// List regroupe naturellement les lignes par parent, puis stabilise leur ordre
// par id. La slice vide reste non nil ; Close et rows.Err couvrent tout le flux.
func (r *Repository) List(ctx context.Context) ([]Subcategory, error) {
	rows, err := r.db.Query(ctx, listSQL)
	if err != nil {
		return nil, repositoryError("list", err)
	}
	defer rows.Close()

	subcategories := make([]Subcategory, 0)
	for rows.Next() {
		subcategory, err := scanSubcategory(rows)
		if err != nil {
			return nil, repositoryError("list scan", err)
		}
		subcategories = append(subcategories, subcategory)
	}
	if err := rows.Err(); err != nil {
		return nil, repositoryError("list rows", err)
	}
	return subcategories, nil
}

const updateSQL = `UPDATE subcategories
SET
    name = $2,
    active = $3,
    updated_at = NOW()
WHERE id = $1
RETURNING
    id,
    category_id,
    name,
    active,
    created_at,
    updated_at;`

// Update ne reçoit ni ne modifie category_id : le parent est immuable dans la
// V1. RETURNING fournit néanmoins sa valeur stockée avec le résultat complet.
func (r *Repository) Update(ctx context.Context, id int64, name string, active bool) (Subcategory, error) {
	subcategory, err := scanSubcategory(r.db.QueryRow(ctx, updateSQL, id, name, active))
	if errors.Is(err, pgx.ErrNoRows) {
		return Subcategory{}, ErrSubcategoryNotFound
	}
	if err != nil {
		if isConstraint(err, "23505", "subcategories_category_name_ci_uidx") {
			return Subcategory{}, subcategoryError("update", ErrSubcategoryNameConflict, err)
		}
		return Subcategory{}, repositoryError("update", err)
	}
	return subcategory, nil
}

const deleteSQL = `DELETE FROM subcategories
WHERE id = $1;`

// Delete s'appuie directement sur la FK produit, sans SELECT préalable sujet à
// une race. RowsAffected distingue atomiquement une suppression d'une absence.
func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, deleteSQL, id)
	if err != nil {
		if isConstraint(err, "23503", "fk_product_subcategory") {
			return subcategoryError("delete", ErrSubcategoryInUse, err)
		}
		return repositoryError("delete", err)
	}
	switch tag.RowsAffected() {
	case 0:
		return ErrSubcategoryNotFound
	case 1:
		return nil
	default:
		return repositoryError("delete", errors.New("unexpected affected row count"))
	}
}

type scanner interface{ Scan(...any) error }

func scanSubcategory(row scanner) (Subcategory, error) {
	var subcategory Subcategory
	err := row.Scan(&subcategory.ID, &subcategory.CategoryID, &subcategory.Name,
		&subcategory.Active, &subcategory.CreatedAt, &subcategory.UpdatedAt)
	if err != nil {
		return Subcategory{}, err
	}
	return subcategory, nil
}

func isConstraint(err error, code, name string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == name
}

// databaseCause masque le texte technique tout en conservant la cause pour
// errors.Is et errors.As.
type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database operation failed" }
func (e databaseCause) Unwrap() error { return e.cause }

func repositoryError(operation string, cause error) error {
	return fmt.Errorf("subcategories: %s: %w", operation, databaseCause{cause: cause})
}

type subcategoryCause struct {
	kind  error
	cause error
}

func (e subcategoryCause) Error() string   { return e.kind.Error() }
func (e subcategoryCause) Unwrap() []error { return []error{e.kind, e.cause} }

func subcategoryError(operation string, kind, cause error) error {
	return fmt.Errorf("subcategories: %s: %w", operation, subcategoryCause{kind: kind, cause: cause})
}
