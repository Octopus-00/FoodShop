package users_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/joho/godotenv"
)

func TestUserIdentityInvariantsPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load test environment")
	}
	temporaryDB := testdb.Create(t, "users", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), testConfig)
	if err != nil {
		t.Fatal("connect test database")
	}
	defer pool.Close()

	for _, test := range []struct {
		role, customerType string
		accepted           bool
	}{
		{"USER", "INDIVIDUAL", true},
		{"USER", "COMPANY", true},
		{"EMPLOYEE", "INDIVIDUAL", true},
		{"ADMIN", "INDIVIDUAL", true},
		{"EMPLOYEE", "COMPANY", false},
		{"ADMIN", "COMPANY", false},
	} {
		t.Run(test.role+"_"+test.customerType, func(t *testing.T) {
			tx, beginErr := pool.Begin(context.Background())
			if beginErr != nil {
				t.Fatal("begin fixture transaction")
			}
			defer tx.Rollback(context.Background())
			_, insertErr := tx.Exec(context.Background(), `INSERT INTO users
                (email,password_hash,first_name,last_name,customer_type,role)
                VALUES($1,'fixture-not-a-password','Identity','Fixture',$2,$3)`,
				strings.ToLower(fmt.Sprintf("identity-%s-%s@example.invalid", test.role, test.customerType)),
				test.customerType, test.role)
			if test.accepted && insertErr != nil {
				t.Fatal("valid role/customer type rejected")
			}
			if !test.accepted && !postgresCode(insertErr, "23514") {
				t.Fatal("invalid role/customer type not rejected by CHECK")
			}
		})
	}

	t.Run("case_insensitive_uniqueness", func(t *testing.T) {
		tx, beginErr := pool.Begin(context.Background())
		if beginErr != nil {
			t.Fatal("begin fixture transaction")
		}
		defer tx.Rollback(context.Background())
		if _, err := tx.Exec(context.Background(), `INSERT INTO users
            (email,password_hash,first_name,last_name,customer_type,role)
            VALUES('case-fixture@example.invalid','fixture-not-a-password','Email','Fixture','INDIVIDUAL','USER')`); err != nil {
			t.Fatal("insert lowercase fixture")
		}
		_, err := tx.Exec(context.Background(), `INSERT INTO users
            (email,password_hash,first_name,last_name,customer_type,role)
            VALUES('CASE-FIXTURE@EXAMPLE.INVALID','fixture-not-a-password','Email','Duplicate','INDIVIDUAL','USER')`)
		if !postgresCode(err, "23514") && !postgresCode(err, "23505") {
			t.Fatal("mixed-case duplicate accepted")
		}
	})

	var invalidCombinations, nonCanonicalEmails int
	if err := pool.QueryRow(context.Background(), `SELECT
        COUNT(*) FILTER (WHERE role <> 'USER' AND customer_type <> 'INDIVIDUAL'),
        COUNT(*) FILTER (WHERE email = '' OR email <> BTRIM(email) OR email <> LOWER(email))
        FROM users`).Scan(&invalidCombinations, &nonCanonicalEmails); err != nil {
		t.Fatal("audit persisted users")
	}
	if invalidCombinations != 0 || nonCanonicalEmails != 0 {
		t.Fatal("persisted users violate identity invariants")
	}
}

func postgresCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
