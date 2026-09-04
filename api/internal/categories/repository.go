package categories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Ces erreurs décrivent des résultats de persistance attendus sans exposer SQL,
// les noms reçus ni les messages internes de PostgreSQL.
var (
	ErrCategoryNotFound     = errors.New("category not found")
	ErrCategoryNameConflict = errors.New("category name conflict")
	ErrCategoryInUse        = errors.New("category in use")
)

// DBTX décrit uniquement les opérations SQL utilisées par ce repository.
// *pgx.Conn, *pgxpool.Pool et les doubles unitaires satisfont cette interface.
type DBTX interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type Repository struct{ db DBTX }

// NewRepository injecte le pool de production ou un double de test. L'appelant
// conserve la responsabilité de sa durée de vie, comme dans les autres packages.
func NewRepository(db DBTX) *Repository { return &Repository{db: db} }

const createSQL = `INSERT INTO categories (name)
VALUES ($1)
RETURNING
    id,
    name,
    active,
    created_at,
    updated_at;`

// Create transmet le nom exactement reçu : sa normalisation appartiendra au
// service. RETURNING récupère les defaults SQL sans effectuer un second SELECT.
func (r *Repository) Create(ctx context.Context, name string) (Category, error) {
	category, err := scanCategory(r.db.QueryRow(ctx, createSQL, name))
	if err != nil {
		if isConstraint(err, "23505", "categories_name_ci_uidx") {
			return Category{}, categoryError("create", ErrCategoryNameConflict, err)
		}
		return Category{}, repositoryError("create", err)
	}
	return category, nil
}

const listSQL = `SELECT
    id,
    name,
    active,
    created_at,
    updated_at
FROM categories
ORDER BY id ASC;`

// List renvoie une slice vide non nil lorsqu'aucune ligne n'existe. Close rend
// toujours la ressource au pool ; rows.Err détecte les échecs survenus en cours
// d'itération afin qu'une liste partielle ne soit jamais présentée comme un succès.
func (r *Repository) List(ctx context.Context) ([]Category, error) {
	rows, err := r.db.Query(ctx, listSQL)
	if err != nil {
		return nil, repositoryError("list", err)
	}
	defer rows.Close()

	categories := make([]Category, 0)
	for rows.Next() {
		category, err := scanCategory(rows)
		if err != nil {
			return nil, repositoryError("list scan", err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, repositoryError("list rows", err)
	}
	return categories, nil
}

const updateSQL = `UPDATE categories
SET
    name = $2,
    active = $3,
    updated_at = NOW()
WHERE id = $1
RETURNING
    id,
    name,
    active,
    created_at,
    updated_at;`

// Update exécute directement l'écriture, même si les valeurs sont identiques.
// PostgreSQL actualise updated_at et RETURNING distingue l'absence sans SELECT.
func (r *Repository) Update(ctx context.Context, id int64, name string, active bool) (Category, error) {
	category, err := scanCategory(r.db.QueryRow(ctx, updateSQL, id, name, active))
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrCategoryNotFound
	}
	if err != nil {
		if isConstraint(err, "23505", "categories_name_ci_uidx") {
			return Category{}, categoryError("update", ErrCategoryNameConflict, err)
		}
		return Category{}, repositoryError("update", err)
	}
	return category, nil
}

const deleteSQL = `DELETE FROM categories
WHERE id = $1;`

// Delete laisse les FOREIGN KEY PostgreSQL arbitrer les références concurrentes.
// Aucun SELECT préalable ne créerait une garantie plus forte que ce DELETE atomique.
func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, deleteSQL, id)
	if err != nil {
		if isConstraint(err, "23503", "fk_subcategory_category") ||
			isConstraint(err, "23503", "fk_product_category") {
			return categoryError("delete", ErrCategoryInUse, err)
		}
		return repositoryError("delete", err)
	}
	switch tag.RowsAffected() {
	case 0:
		return ErrCategoryNotFound
	case 1:
		return nil
	default:
		return repositoryError("delete", errors.New("unexpected affected row count"))
	}
}

type scanner interface{ Scan(...any) error }

func scanCategory(row scanner) (Category, error) {
	var category Category
	err := row.Scan(&category.ID, &category.Name, &category.Active,
		&category.CreatedAt, &category.UpdatedAt)
	if err != nil {
		return Category{}, err
	}
	return category, nil
}

// SQLSTATE seul ne suffit pas : le nom précis évite de reclasser une future
// contrainte sans rapport avec le nom ou les dépendances d'une catégorie.
func isConstraint(err error, code, name string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == name
}

// databaseCause masque Error() tout en conservant la cause pour errors.Is/As.
type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database operation failed" }
func (e databaseCause) Unwrap() error { return e.cause }

func repositoryError(operation string, cause error) error {
	return fmt.Errorf("categories: %s: %w", operation, databaseCause{cause: cause})
}

// categoryCause rend l'erreur sémantique et la cause PostgreSQL inspectables,
// sans incorporer le message potentiellement sensible du pilote dans Error().
type categoryCause struct {
	kind  error
	cause error
}

func (e categoryCause) Error() string   { return e.kind.Error() }
func (e categoryCause) Unwrap() []error { return []error{e.kind, e.cause} }

func categoryError(operation string, kind, cause error) error {
	return fmt.Errorf("categories: %s: %w", operation, categoryCause{kind: kind, cause: cause})
}
