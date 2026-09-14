package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const adminUserDetailColumns = `u.id,u.customer_number,u.email,u.first_name,u.last_name,u.phone,
u.customer_type::text,u.role::text,u.address,u.postal_code,u.locality,u.country,u.active,u.created_at,u.updated_at,
u.password_hash IS NOT NULL,
CASE
  WHEN EXISTS (
    SELECT 1 FROM user_password_tokens t
    WHERE t.user_id=u.id AND t.purpose='INVITATION'
      AND t.consumed_at IS NULL AND t.revoked_at IS NULL AND t.expires_at>clock_timestamp()
  ) THEN 'PENDING'
  WHEN u.password_hash IS NULL AND EXISTS (
    SELECT 1 FROM user_password_tokens t WHERE t.user_id=u.id AND t.purpose='INVITATION'
  ) THEN 'EXPIRED'
  ELSE 'NONE'
END`

const getAdminUserByIDSQL = `SELECT ` + adminUserDetailColumns + ` FROM users u WHERE u.id=$1;`

const updateAdminUserSQL = `WITH updated AS (
UPDATE users SET
customer_number=$2,email=$3,first_name=$4,last_name=$5,phone=$6,
address=$7,postal_code=$8,locality=$9,country=$10,
updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE id=$1 AND updated_at=$11
RETURNING *
)
SELECT ` + adminUserDetailColumns + ` FROM updated u;`

func (r *Repository) GetAdminUserByID(ctx context.Context, id int64) (AdminCreatedUser, error) {
	return scanAdminUserDetail(r.db.QueryRow(ctx, getAdminUserByIDSQL, id))
}

func (r *Repository) UpdateAdminUser(ctx context.Context, id int64, params AdminUpdateParams) (AdminCreatedUser, error) {
	user, err := scanAdminUserDetail(r.db.QueryRow(ctx, updateAdminUserSQL,
		id, params.CustomerNumber, params.Email, params.FirstName, params.LastName, params.Phone,
		params.Address, params.PostalCode, params.Locality, params.Country, params.ExpectedUpdatedAt,
	))
	if err == nil {
		return user, nil
	}
	if errors.Is(err, ErrAdminUserNotFound) {
		var exists bool
		if lookupErr := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1);`, id).Scan(&exists); lookupErr != nil {
			return AdminCreatedUser{}, fmt.Errorf("users: admin update existence: %w", technicalError{cause: lookupErr})
		}
		if exists {
			return AdminCreatedUser{}, ErrAdminUserStale
		}
		return AdminCreatedUser{}, ErrAdminUserNotFound
	}
	if isUserConstraint(err, "23505", "uq_users_email_lower") {
		return AdminCreatedUser{}, ErrEmailAlreadyExists
	}
	if isUserConstraint(err, "23505", "users_customer_number_key") {
		return AdminCreatedUser{}, ErrCustomerNumberAlreadyExists
	}
	return AdminCreatedUser{}, fmt.Errorf("users: admin update: %w", technicalError{cause: err})
}

func scanAdminUserDetail(row pgx.Row) (AdminCreatedUser, error) {
	var user AdminCreatedUser
	err := row.Scan(
		&user.ID, &user.CustomerNumber, &user.Email, &user.FirstName, &user.LastName, &user.Phone,
		&user.CustomerType, &user.Role, &user.Address, &user.PostalCode, &user.Locality, &user.Country,
		&user.Active, &user.CreatedAt, &user.UpdatedAt, &user.PasswordSet, &user.InvitationStatus,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminCreatedUser{}, ErrAdminUserNotFound
	}
	if err != nil {
		return AdminCreatedUser{}, fmt.Errorf("users: admin detail: %w", technicalError{cause: err})
	}
	return user, nil
}
