package profile

import (
	"context"
	"os"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"

	"github.com/joho/godotenv"
)

func TestProfileRepositoryPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load test environment")
	}
	temporaryDB := testdb.Create(t, "profile", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), testConfig)
	if err != nil {
		t.Fatal("connect test database")
	}
	defer pool.Close()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal("begin test transaction")
	}
	defer tx.Rollback(context.Background())

	tests := []struct {
		name           string
		customerNumber *string
		phone          *string
		address        *string
		postalCode     *string
		locality       *string
		country        *string
	}{
		{"complete", stringPointer("C-49B1"), stringPointer("000 000 00 00"), stringPointer("Rue de test 1"), stringPointer("1000"), stringPointer("Lausanne"), stringPointer("CH")},
		{"nullable_and_partial", nil, nil, stringPointer("Rue partielle"), nil, stringPointer("Genève"), nil},
	}
	repository := NewRepository(tx)
	for index, test := range tests {
		var userID int64
		err := tx.QueryRow(context.Background(), `INSERT INTO users
            (email,password_hash,first_name,last_name,phone,customer_number,customer_type,role,address,postal_code,locality,country,active)
            VALUES($1,'fixture-not-a-password','Profil','Test',$2,$3,'INDIVIDUAL','USER',$4,$5,$6,$7,TRUE)
            RETURNING id`,
			"profile-49b1-"+string(rune('a'+index))+"@example.invalid", test.phone,
			test.customerNumber, test.address, test.postalCode, test.locality, test.country,
		).Scan(&userID)
		if err != nil {
			t.Fatalf("%s: insert fixture", test.name)
		}
		got, err := repository.FindByUserID(context.Background(), userID)
		if err != nil {
			t.Fatalf("%s: get profile: %v", test.name, err)
		}
		if got.FirstName != "Profil" || got.LastName != "Test" ||
			!equalOptionalString(got.CustomerNumber, test.customerNumber) ||
			!equalOptionalString(got.Phone, test.phone) ||
			!equalOptionalString(got.Address, test.address) ||
			!equalOptionalString(got.PostalCode, test.postalCode) ||
			!equalOptionalString(got.Locality, test.locality) ||
			!equalOptionalString(got.Country, test.country) {
			t.Fatalf("%s: profile mismatch: %#v", test.name, got)
		}
	}
}

func stringPointer(value string) *string { return &value }

func equalOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
