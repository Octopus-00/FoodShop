package companies

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type transactionBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

const insertCompanyMainAccountSQL = `INSERT INTO users (
    customer_number,email,password_hash,first_name,last_name,phone,
    customer_type,role,address,postal_code,locality,country,active
) VALUES ($1,$2,$3,$4,$5,$6,'COMPANY','USER',NULL,NULL,NULL,NULL,TRUE)
RETURNING id,customer_number,email,first_name,last_name,phone,active;`

const insertCompanySQL = `INSERT INTO companies (
    company_name,email,phone,address,postal_code,locality,country,active,main_account_user_id
) VALUES ($1,$2,$3,$4,$5,$6,$7,TRUE,$8)
RETURNING id,company_name,email,phone,address,postal_code,locality,country,active,created_at,updated_at;`

func (r *Repository) CreateCompanyWithMainAccount(ctx context.Context, params AtomicCreateParams) (result CreatedCompany, returnedError error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return CreatedCompany{}, errors.New("companies: transactions unsupported")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return CreatedCompany{}, errors.New("companies: begin transaction failed")
	}
	defer func() {
		if rollbackErr := tx.Rollback(context.Background()); returnedError == nil && rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			returnedError = errors.New("companies: rollback transaction failed")
		}
	}()

	// Le Main Account USER+COMPANY, la Company qui le référence et, le cas
	// échéant, son invitation forment un seul invariant relationnel. La transaction
	// empêche de conserver une Company orpheline ou un compte principal sans Company.
	account := params.MainAccount
	var passwordHash any = account.PasswordHash
	if len(params.InvitationTokenHash) == 32 {
		passwordHash = nil
	}
	err = tx.QueryRow(ctx, insertCompanyMainAccountSQL,
		account.CustomerNumber, account.Email, passwordHash, account.FirstName, account.LastName, account.Phone,
	).Scan(&result.MainAccount.ID, &result.MainAccount.CustomerNumber, &result.MainAccount.Email,
		&result.MainAccount.FirstName, &result.MainAccount.LastName, &result.MainAccount.Phone, &result.MainAccount.Active)
	if err != nil {
		return CreatedCompany{}, mapCreateConstraint(err, "insert main account")
	}
	company := params.Company
	err = tx.QueryRow(ctx, insertCompanySQL,
		company.Name, company.Email, company.Phone, company.Address, company.PostalCode,
		company.Locality, company.Country, result.MainAccount.ID,
	).Scan(&result.ID, &result.Name, &result.Email, &result.Phone, &result.Address,
		&result.PostalCode, &result.Locality, &result.Country, &result.Active, &result.CreatedAt, &result.UpdatedAt)
	if err != nil {
		return CreatedCompany{}, mapCreateConstraint(err, "insert company")
	}
	if len(params.InvitationTokenHash) == 32 {
		var now time.Time
		if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return CreatedCompany{}, fmt.Errorf("companies: invitation time failed")
		}
		result.InvitationExpiresAt = now.Add(48 * time.Hour)
		if err = tx.QueryRow(ctx, `INSERT INTO user_password_tokens(user_id,purpose,token_hash,email_at_issue,created_at,expires_at,initiated_by_user_id) VALUES($1,'INVITATION',$2,$3,$4,$5,$6) RETURNING id`, result.MainAccount.ID, params.InvitationTokenHash, result.MainAccount.Email, now, result.InvitationExpiresAt, params.InvitationActorID).Scan(&result.InvitationTokenID); err != nil {
			return CreatedCompany{}, fmt.Errorf("companies: invitation insert failed")
		}
		if _, err = tx.Exec(ctx, `INSERT INTO security_events(event_type,target_user_id,actor_user_id,created_at) VALUES ('USER_CREATED',$1,$2,$3),('PASSWORD_INVITATION_CREATED',$1,$2,$3)`, result.MainAccount.ID, params.InvitationActorID, now); err != nil {
			return CreatedCompany{}, fmt.Errorf("companies: security events failed")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return CreatedCompany{}, errors.New("companies: commit transaction failed")
	}
	return result, nil
}

func mapCreateConstraint(err error, operation string) error {
	var postgres *pgconn.PgError
	if errors.As(err, &postgres) && postgres.Code == "23505" {
		switch postgres.ConstraintName {
		case "uq_users_email_lower":
			return ErrEmailAlreadyExists
		case "users_customer_number_key":
			return ErrCustomerNumberAlreadyUsed
		}
	}
	return fmt.Errorf("companies: %s failed", operation)
}
