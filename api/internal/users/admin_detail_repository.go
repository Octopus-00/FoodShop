package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const adminUserDetailColumns = `u.id,u.customer_number,u.email,u.first_name,u.last_name,u.phone,
u.customer_type::text,u.role::text,u.address,u.postal_code,u.locality,u.country,u.active,u.created_at,u.updated_at,
u.password_hash IS NOT NULL,
CASE
  WHEN EXISTS (
    SELECT 1 FROM user_password_tokens t
    WHERE t.user_id=u.id AND t.purpose='INVITATION'
      AND t.email_at_issue=u.email
      AND t.consumed_at IS NULL AND t.revoked_at IS NULL AND t.expires_at>clock_timestamp()
  ) THEN 'PENDING'
  WHEN u.password_hash IS NULL AND EXISTS (
    SELECT 1 FROM user_password_tokens t WHERE t.user_id=u.id AND t.purpose='INVITATION'
  ) THEN 'EXPIRED'
  ELSE 'NONE'
END`

const getAdminUserByIDSQL = `SELECT ` + adminUserDetailColumns + ` FROM users u WHERE u.id=$1;`

const updateAdminUserSQL = `UPDATE users SET
customer_number=$2,email=$3,first_name=$4,last_name=$5,phone=$6,
address=$7,postal_code=$8,locality=$9,country=$10,
updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE id=$1 AND updated_at=$11
RETURNING updated_at;`

const revokeOpenPasswordTokensSQL = `UPDATE user_password_tokens SET revoked_at=$2
WHERE user_id=$1 AND consumed_at IS NULL AND revoked_at IS NULL;`

func (r *Repository) GetAdminUserByID(ctx context.Context, id int64) (AdminCreatedUser, error) {
	return scanAdminUserDetail(r.db.QueryRow(ctx, getAdminUserByIDSQL, id))
}

func (r *Repository) UpdateAdminUser(ctx context.Context, id int64, params AdminUpdateParams) (result AdminCreatedUser, returned error) {
	beginner, ok := r.db.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return AdminCreatedUser{}, fmt.Errorf("users: admin update: %w", technicalError{cause: errors.New("transactions unsupported")})
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return AdminCreatedUser{}, fmt.Errorf("users: begin admin update: %w", technicalError{cause: err})
	}
	defer func() {
		if rollbackErr := tx.Rollback(context.Background()); returned == nil && rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			returned = fmt.Errorf("users: rollback admin update: %w", technicalError{cause: rollbackErr})
		}
	}()

	// L'ordre User puis Password Tokens correspond à celui de l'émission des
	// tokens. Le verrou stabilise à la fois l'e-mail et la version observée.
	var currentEmail string
	var currentUpdatedAt time.Time
	err = tx.QueryRow(ctx, `SELECT email,updated_at FROM users WHERE id=$1 FOR UPDATE;`, id).
		Scan(&currentEmail, &currentUpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminCreatedUser{}, ErrAdminUserNotFound
	}
	if err != nil {
		return AdminCreatedUser{}, fmt.Errorf("users: lock admin update: %w", technicalError{cause: err})
	}
	if !currentUpdatedAt.Equal(params.ExpectedUpdatedAt) {
		return AdminCreatedUser{}, ErrAdminUserStale
	}

	var changedAt time.Time
	err = tx.QueryRow(ctx, updateAdminUserSQL,
		id, params.CustomerNumber, params.Email, params.FirstName, params.LastName, params.Phone,
		params.Address, params.PostalCode, params.Locality, params.Country, params.ExpectedUpdatedAt,
	).Scan(&changedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminCreatedUser{}, ErrAdminUserStale
	}
	if isUserConstraint(err, "23505", "uq_users_email_lower") {
		return AdminCreatedUser{}, ErrEmailAlreadyExists
	}
	if isUserConstraint(err, "23505", "users_customer_number_key") {
		return AdminCreatedUser{}, ErrCustomerNumberAlreadyExists
	}
	if err != nil {
		return AdminCreatedUser{}, fmt.Errorf("users: admin update: %w", technicalError{cause: err})
	}

	// Les e-mails persistés et params.Email sont déjà canoniques. Un changement
	// réel invalide tous les liens ouverts, y compris un token expiré ou RESET.
	if currentEmail != params.Email {
		if _, err = tx.Exec(ctx, revokeOpenPasswordTokensSQL, id, changedAt); err != nil {
			return AdminCreatedUser{}, fmt.Errorf("users: revoke password tokens after email update: %w", technicalError{cause: err})
		}
	}
	result, err = scanAdminUserDetail(tx.QueryRow(ctx, getAdminUserByIDSQL, id))
	if err != nil {
		return AdminCreatedUser{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminCreatedUser{}, fmt.Errorf("users: commit admin update: %w", technicalError{cause: err})
	}
	return result, nil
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
