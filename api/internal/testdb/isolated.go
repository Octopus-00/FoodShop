// Package testdb owns disposable PostgreSQL databases used by mutable tests.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"regexp"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

var temporaryName = regexp.MustCompile(`^foodshop_test_[a-z][a-z0-9]{0,15}_[0-9a-f]{16}$`)

// CheckTarget rejects the live database and names not owned by this fixture.
// Le nom généré doit respecter le format privé ET correspondre exactement au
// nom mémorisé : ressembler à une base temporaire ne suffit pas à autoriser son
// nettoyage. It must be called before any mutable SQL is sent to a target connection.
func CheckTarget(target, created string) error {
	if target == "foodshop" {
		return errors.New("mutable test target foodshop is forbidden")
	}
	if !temporaryName.MatchString(created) || target != created {
		return errors.New("mutable test target is not owned by this fixture")
	}
	return nil
}

type Database struct {
	Name string
	Pool *pgxpool.Pool
}

var sharedDatabases sync.Map

// Shared returns one owned database to fixtures composed by the same test.
// Distinct tests, including subtests, always receive distinct databases.
func Shared(t testing.TB, purpose, migrationDirectory string) *Database {
	t.Helper()
	if existing, ok := sharedDatabases.Load(t); ok {
		return existing.(*Database)
	}
	created := Create(t, purpose, migrationDirectory)
	if existing, loaded := sharedDatabases.LoadOrStore(t, created); loaded {
		t.Fatal("concurrent shared PostgreSQL fixture setup")
		return existing.(*Database)
	}
	t.Cleanup(func() { sharedDatabases.Delete(t) })
	return created
}

// Create builds a fresh UTF-8 database from template0 and migrates only it.
// The local .env supplies connection credentials, never a mutable target name.
func Create(t testing.TB, purpose, migrationDirectory string) *Database {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("load PostgreSQL test configuration")
	}
	if !regexp.MustCompile(`^[a-z][a-z0-9]{0,15}$`).MatchString(purpose) {
		t.Fatal("invalid PostgreSQL test purpose")
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal("generate PostgreSQL test database name")
	}
	name := "foodshop_test_" + purpose + "_" + hex.EncodeToString(nonce[:])
	if err := CheckTarget(name, name); err != nil {
		t.Fatal(err)
	}
	t.Logf("owned temporary PostgreSQL database: %s", name)
	cfg := config.Load()
	adminConfig := cfg
	adminConfig.DBName = "postgres"
	admin, err := database.Connect(adminConfig)
	if err != nil {
		t.Fatal("connect PostgreSQL maintenance database")
	}
	// Le nom de base est un identifiant SQL structurel, pas une valeur acceptée par
	// un paramètre $n. Il est généré localement, validé, puis échappé par pgx.
	identifier := pgx.Identifier{name}.Sanitize()
	var exists bool
	if err := admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname=$1)`, name).Scan(&exists); err != nil {
		_ = admin.Close(context.Background())
		t.Fatal("check PostgreSQL test database collision")
	}
	if exists {
		_ = admin.Close(context.Background())
		t.Fatal("PostgreSQL test database name collision")
	}
	// template0 fournit une base vierge sans objets ajoutés au template habituel ;
	// les migrations FoodShop construisent ensuite seules le schéma du test.
	if _, err := admin.Exec(context.Background(), "CREATE DATABASE "+identifier+" TEMPLATE template0 ENCODING 'UTF8'"); err != nil {
		_ = admin.Close(context.Background())
		t.Fatal("create isolated PostgreSQL test database")
	}
	result := &Database{Name: name}
	t.Cleanup(func() {
		if result.Pool != nil {
			result.Pool.Close()
		}
		if err := CheckTarget(name, result.Name); err != nil {
			t.Errorf("unsafe PostgreSQL test database cleanup: %v", err)
		} else {
			// Le DROP réutilise exactement l'identifiant validé lors de CREATE : aucun
			// wildcard, découverte par préfixe ou nom fourni après coup n'intervient.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := admin.Exec(ctx, "DROP DATABASE "+identifier); err != nil {
				t.Errorf("drop owned PostgreSQL test database: %v", err)
			}
		}
		_ = admin.Close(context.Background())
	})
	targetConfig := cfg
	targetConfig.DBName = name
	if err := CheckTarget(targetConfig.DBName, result.Name); err != nil {
		t.Fatal(err)
	}
	connection, err := database.Connect(targetConfig)
	if err != nil {
		t.Fatal("connect isolated PostgreSQL test database")
	}
	var actual string
	if err := connection.QueryRow(context.Background(), `SELECT current_database()`).Scan(&actual); err != nil {
		_ = connection.Close(context.Background())
		t.Fatal("verify PostgreSQL test database identity")
	}
	if err := CheckTarget(actual, result.Name); err != nil {
		_ = connection.Close(context.Background())
		t.Fatal(err)
	}
	var migrationErr error
	if migrationDirectory != "" {
		migrationErr = migrations.NewRunner(connection, migrationDirectory).Run()
	}
	_ = connection.Close(context.Background())
	if migrationErr != nil {
		t.Fatalf("migrate isolated PostgreSQL test database: %v", migrationErr)
	}
	result.Pool, err = database.ConnectPool(context.Background(), targetConfig)
	if err != nil {
		t.Fatal("connect isolated PostgreSQL test pool")
	}
	if err := result.Pool.QueryRow(context.Background(), `SELECT current_database()`).Scan(&actual); err != nil {
		t.Fatal("verify PostgreSQL test pool identity")
	}
	if err := CheckTarget(actual, result.Name); err != nil {
		t.Fatal(err)
	}
	return result
}

// RejectUnowned makes legacy mutable fixtures fail closed until migrated. Avec
// aucun nom créé par ce helper, CheckTarget ne peut jamais autoriser la cible.
func RejectUnowned(t testing.TB, target string) {
	t.Helper()
	if err := CheckTarget(target, ""); err != nil {
		t.Fatal("mutable PostgreSQL fixture is not isolated: ", err)
	}
}
