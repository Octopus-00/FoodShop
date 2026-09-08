package profile

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrNotFound représente l'absence du User sans exposer l'erreur PostgreSQL.
var ErrNotFound = errors.New("profile not found")

// DB limite la dépendance du Repository à la seule opération SQL nécessaire.
type DB interface {
	QueryRow(context.Context, string, ...interface{}) pgx.Row
}

type Repository struct{ db DB }

func NewRepository(db DB) *Repository { return &Repository{db: db} }

const findByUserIDSQL = `SELECT
    customer_number,
    first_name,
    last_name,
    email,
    phone,
    address,
    postal_code,
    locality,
    country
FROM users
WHERE id = $1;`

// FindByUserID exécute une requête unique et sélectionne explicitement les neuf
// champs de la projection. password_hash et les données de session sont absents.
func (r *Repository) FindByUserID(ctx context.Context, userID int64) (Profile, error) {
	var result Profile
	err := r.db.QueryRow(ctx, findByUserIDSQL, userID).Scan(
		&result.CustomerNumber,
		&result.FirstName,
		&result.LastName,
		&result.Email,
		&result.Phone,
		&result.Address,
		&result.PostalCode,
		&result.Locality,
		&result.Country,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrNotFound
	}
	if err != nil {
		return Profile{}, fmt.Errorf("profile repository: find failed: %w", databaseError{cause: err})
	}
	return result, nil
}

// databaseError masque le texte technique tout en conservant la cause pour les
// diagnostics internes avec errors.Is/errors.As.
type databaseError struct{ cause error }

func (e databaseError) Error() string { return "database operation failed" }
func (e databaseError) Unwrap() error { return e.cause }
