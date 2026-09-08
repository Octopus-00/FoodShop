package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

const createAdminUserSQL = `INSERT INTO users (
    customer_number,email,password_hash,first_name,last_name,phone,
    customer_type,role,address,postal_code,locality,country,active
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,TRUE)
RETURNING id,customer_number,email,first_name,last_name,phone,
          customer_type::text,role::text,address,postal_code,locality,country,
          active,created_at,updated_at;`

func (r *Repository) CreateAdminUser(ctx context.Context, params AdminCreateParams) (AdminCreatedUser, error) {
	var result AdminCreatedUser
	err := r.db.QueryRow(ctx, createAdminUserSQL,
		params.CustomerNumber, params.Email, params.PasswordHash, params.FirstName,
		params.LastName, params.Phone, params.CustomerType, params.Role, params.Address,
		params.PostalCode, params.Locality, params.Country,
	).Scan(
		&result.ID, &result.CustomerNumber, &result.Email, &result.FirstName,
		&result.LastName, &result.Phone, &result.CustomerType, &result.Role,
		&result.Address, &result.PostalCode, &result.Locality, &result.Country,
		&result.Active, &result.CreatedAt, &result.UpdatedAt,
	)
	if err == nil {
		return result, nil
	}
	if isUserConstraint(err, "23505", "uq_users_email_lower") {
		return AdminCreatedUser{}, ErrEmailAlreadyExists
	}
	if isUserConstraint(err, "23505", "users_customer_number_key") {
		return AdminCreatedUser{}, ErrCustomerNumberAlreadyExists
	}
	return AdminCreatedUser{}, fmt.Errorf("users: create admin user: %w", technicalError{cause: err})
}

func isUserConstraint(err error, code, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == constraint
}
