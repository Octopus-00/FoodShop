package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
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
	if len(params.InvitationTokenHash) == 32 {
		return r.createAdminUserWithInvitation(ctx, params)
	}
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

func (r *Repository) createAdminUserWithInvitation(ctx context.Context, params AdminCreateParams) (result AdminCreatedUser, returned error) {
	beginner, ok := r.db.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return result, fmt.Errorf("users: transactions unsupported")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return result, fmt.Errorf("users: begin create")
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	// Un compte invité n'a pas encore de password_hash. User, invitation et
	// événements de sécurité sont atomiques afin qu'aucun de ces états ne puisse
	// exister durablement sans les deux autres.
	err = tx.QueryRow(ctx, createAdminUserSQL, params.CustomerNumber, params.Email, nil, params.FirstName, params.LastName, params.Phone, params.CustomerType, params.Role, params.Address, params.PostalCode, params.Locality, params.Country).Scan(&result.ID, &result.CustomerNumber, &result.Email, &result.FirstName, &result.LastName, &result.Phone, &result.CustomerType, &result.Role, &result.Address, &result.PostalCode, &result.Locality, &result.Country, &result.Active, &result.CreatedAt, &result.UpdatedAt)
	if err != nil {
		return result, mapAdminCreateConstraint(err)
	}
	var now time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return result, fmt.Errorf("users: invitation time")
	}
	result.InvitationExpiresAt = now.Add(48 * time.Hour)
	err = tx.QueryRow(ctx, `INSERT INTO user_password_tokens(user_id,purpose,token_hash,email_at_issue,created_at,expires_at,initiated_by_user_id) VALUES($1,'INVITATION',$2,$3,$4,$5,$6) RETURNING id`, result.ID, params.InvitationTokenHash, result.Email, now, result.InvitationExpiresAt, params.InvitationActorID).Scan(&result.InvitationTokenID)
	if err != nil {
		return result, fmt.Errorf("users: insert invitation")
	}
	if _, err = tx.Exec(ctx, `INSERT INTO security_events(event_type,target_user_id,actor_user_id,created_at) VALUES ('USER_CREATED',$1,$2,$3),('PASSWORD_INVITATION_CREATED',$1,$2,$3)`, result.ID, params.InvitationActorID, now); err != nil {
		return result, fmt.Errorf("users: insert security events")
	}
	if err = tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("users: commit create")
	}
	return result, nil
}

func mapAdminCreateConstraint(err error) error {
	if isUserConstraint(err, "23505", "uq_users_email_lower") {
		return ErrEmailAlreadyExists
	}
	if isUserConstraint(err, "23505", "users_customer_number_key") {
		return ErrCustomerNumberAlreadyExists
	}
	return fmt.Errorf("users: create admin user: %w", technicalError{cause: err})
}

func isUserConstraint(err error, code, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == constraint
}
