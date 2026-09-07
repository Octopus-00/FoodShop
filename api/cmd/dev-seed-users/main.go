// Command dev-seed-users creates the local accounts used to exercise FoodShop.
// It is never imported or called by the production server or migration runner.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

const (
	allowSeedEnvironment = "FOODSHOP_ALLOW_DEV_SEED"
	passwordEnvironment  = "FOODSHOP_DEV_PASSWORD"

	adminEmail      = "admin@foodshop.local"
	individualEmail = "individual@foodshop.local"
	companyEmail    = "company@foodshop.local"
)

type accountSpec struct {
	email        string
	firstName    string
	lastName     string
	role         string
	customerType string
	address      *fixtureAddress
}

type fixtureAddress struct {
	address    string
	postalCode string
	locality   string
	country    string
}

type seedStatus struct {
	label   string
	created bool
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("dev seed: impossible de charger .env")
	}

	password, err := executionSecret(os.Getenv(allowSeedEnvironment), os.Getenv(passwordEnvironment))
	if err != nil {
		return err
	}

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, err := database.Connect(cfg)
	if err != nil {
		return errors.New("dev seed: connexion PostgreSQL impossible")
	}
	defer conn.Close(context.Background())

	statuses, err := seed(ctx, conn, password)
	if err != nil {
		return err
	}
	for _, status := range statuses {
		state := "already exists"
		if status.created {
			state = "created"
		}
		log.Printf("dev seed: %s %s", status.label, state)
	}
	return nil
}

func executionSecret(allowSeed, password string) (string, error) {
	if allowSeed != "1" {
		return "", fmt.Errorf("dev seed refused: set %s=1 explicitly", allowSeedEnvironment)
	}
	if password == "" {
		return "", fmt.Errorf("dev seed refused: %s is required", passwordEnvironment)
	}
	return password, nil
}

func seed(ctx context.Context, conn *pgx.Conn, password string) ([]seedStatus, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return nil, errors.New("dev seed: begin transaction failed")
	}
	defer tx.Rollback(context.Background())

	// Serialise concurrent executions of this development command. The lock is
	// automatically released with the transaction.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('foodshop-dev-seed-users'))"); err != nil {
		return nil, errors.New("dev seed: advisory lock failed")
	}

	// ADMIN still needs a customer_type because the current schema makes the
	// column mandatory. INDIVIDUAL is a neutral storage value for this dev account;
	// it does not associate the administrator with an individual customer flow.
	_, adminCreated, err := ensureAccount(ctx, tx, accountSpec{
		email: adminEmail, firstName: "Admin", lastName: "FoodShop Dev",
		role: "ADMIN", customerType: "INDIVIDUAL",
	}, password)
	if err != nil {
		return nil, err
	}
	_, individualCreated, err := ensureAccount(ctx, tx, individualAccountSpec(), password)
	if err != nil {
		return nil, err
	}

	companyUserID, companyUserCreated, err := ensureAccount(ctx, tx, accountSpec{
		email: companyEmail, firstName: "Client", lastName: "Company Dev",
		role: "USER", customerType: "COMPANY",
	}, password)
	if err != nil {
		return nil, err
	}
	companyCreated, err := ensureCompany(ctx, tx, companyUserID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, errors.New("dev seed: commit failed")
	}
	return []seedStatus{
		{label: "admin account", created: adminCreated},
		{label: "individual account", created: individualCreated},
		{label: "company account", created: companyUserCreated},
		{label: "company", created: companyCreated},
	}, nil
}

func individualAccountSpec() accountSpec {
	return accountSpec{
		email: individualEmail, firstName: "Client", lastName: "Individual Dev",
		role: "USER", customerType: "INDIVIDUAL",
		address: &fixtureAddress{
			address:    "Adresse fictive Individual 1",
			postalCode: "0000",
			locality:   "Localité de test",
			country:    "Suisse",
		},
	}
}

func ensureAccount(
	ctx context.Context,
	tx pgx.Tx,
	spec accountSpec,
	password string,
) (int64, bool, error) {
	var (
		id           int64
		passwordHash string
		role         string
		customerType string
		active       bool
		address      *string
		postalCode   *string
		locality     *string
		country      *string
	)
	err := tx.QueryRow(ctx, `SELECT id, password_hash, role, customer_type, active,
       address, postal_code, locality, country
FROM users
WHERE email = $1
FOR UPDATE`, spec.email).Scan(
		&id, &passwordHash, &role, &customerType, &active,
		&address, &postalCode, &locality, &country,
	)
	if err == nil {
		if role != spec.role || customerType != spec.customerType || !active {
			return 0, false, fmt.Errorf("dev seed: existing account %s is inconsistent", spec.email)
		}
		matches, err := auth.VerifyPassword(password, passwordHash)
		if err != nil || !matches {
			return 0, false, fmt.Errorf("dev seed: existing account %s does not match the supplied development secret", spec.email)
		}
		completeAddress, err := fixtureAddressNeedsCompletion(
			spec.address,
			[4]*string{address, postalCode, locality, country},
		)
		if err != nil {
			return 0, false, fmt.Errorf("dev seed: existing account %s has an inconsistent address", spec.email)
		}
		if completeAddress {
			if _, err := tx.Exec(ctx, `UPDATE users
SET address = $1, postal_code = $2, locality = $3, country = $4
WHERE id = $5`, spec.address.address, spec.address.postalCode, spec.address.locality,
				spec.address.country, id); err != nil {
				return 0, false, fmt.Errorf("dev seed: complete address for %s failed", spec.email)
			}
		}
		return id, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, fmt.Errorf("dev seed: inspect account %s failed", spec.email)
	}

	passwordHash, err = auth.HashPassword(password)
	if err != nil {
		return 0, false, fmt.Errorf("dev seed: hash password for %s failed", spec.email)
	}
	address, postalCode, locality, country = fixtureAddressValues(spec.address)
	err = tx.QueryRow(ctx, `INSERT INTO users (
    email, password_hash, first_name, last_name, customer_type, role, active,
    address, postal_code, locality, country
) VALUES ($1, $2, $3, $4, $5, $6, TRUE, $7, $8, $9, $10)
RETURNING id`, spec.email, passwordHash, spec.firstName, spec.lastName,
		spec.customerType, spec.role, address, postalCode, locality, country).Scan(&id)
	if err != nil {
		return 0, false, fmt.Errorf("dev seed: create account %s failed", spec.email)
	}
	return id, true, nil
}

// fixtureAddressNeedsCompletion limite l'évolution automatique au passage de
// quatre NULL vers l'adresse exacte de la fixture. Un état partiel ou différent
// est une incohérence : le seed ne remplace jamais une adresse existante.
func fixtureAddressNeedsCompletion(
	expected *fixtureAddress,
	actual [4]*string,
) (bool, error) {
	if expected == nil {
		return false, nil
	}
	allNil := true
	for _, value := range actual {
		allNil = allNil && value == nil
	}
	if allNil {
		return true, nil
	}

	wanted := [4]string{expected.address, expected.postalCode, expected.locality, expected.country}
	for index, value := range actual {
		if value == nil || *value != wanted[index] {
			return false, errors.New("inconsistent fixture address")
		}
	}
	return false, nil
}

func fixtureAddressValues(address *fixtureAddress) (*string, *string, *string, *string) {
	if address == nil {
		return nil, nil, nil, nil
	}
	return &address.address, &address.postalCode, &address.locality, &address.country
}

func ensureCompany(ctx context.Context, tx pgx.Tx, mainAccountUserID int64) (bool, error) {
	var (
		companyID int64
		active    bool
	)
	err := tx.QueryRow(ctx, `SELECT id, active
FROM companies
WHERE main_account_user_id = $1
FOR UPDATE`, mainAccountUserID).Scan(&companyID, &active)
	if err == nil {
		if !active {
			return false, errors.New("dev seed: existing company is inactive")
		}
		return false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, errors.New("dev seed: inspect company failed")
	}

	_, err = tx.Exec(ctx, `INSERT INTO companies (
    company_name, address, postal_code, locality, country, email, active,
    main_account_user_id
) VALUES ($1, $2, $3, $4, $5, $6, TRUE, $7)`,
		"FoodShop Test Company", "Adresse fictive 1", "0000", "Localité de test",
		"Suisse", companyEmail, mainAccountUserID)
	if err != nil {
		return false, errors.New("dev seed: create company failed")
	}
	return true, nil
}
