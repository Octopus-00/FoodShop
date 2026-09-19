package packaging

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"github.com/joho/godotenv"
)

func TestRepositoryListsCurrentActivePackagingTypesPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("PostgreSQL integration tests disabled")
	}
	_ = godotenv.Load("../../.env")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	temporaryDB := testdb.Create(t, "packaging", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(ctx, testConfig)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	defer pool.Close()
	items, err := NewRepository(pool).ListActive(ctx)
	if err != nil {
		t.Fatal(err)
	}
	expectedNames := []string{"IFCO LL", "G1", "Palette", "Palox"}
	expectedValues := []int32{320, 1000, 1700, 8000}
	if len(items) != len(expectedNames) {
		t.Fatalf("active packaging types=%d", len(items))
	}
	for index, item := range items {
		if item.Name != expectedNames[index] || item.UnitValueCents != expectedValues[index] || !item.Active || item.SortOrder != int32(index+1) {
			t.Fatalf("item[%d]=%+v", index, item)
		}
	}
}

func TestRepositoryOrdersMoreThanFourTypesAndExcludesInactivePostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("PostgreSQL integration tests disabled")
	}
	_ = godotenv.Load("../../.env")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	temporaryDB := testdb.Create(t, "packaging", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(ctx, testConfig)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	stamp := time.Now().UnixNano()
	for index, active := range []bool{true, true, false} {
		if _, err := tx.Exec(ctx, `INSERT INTO packaging_types(name,unit_value_cents,active,sort_order) VALUES ($1,$2,$3,$4)`, fmt.Sprintf("Fixture type %d-%d", stamp, index), 100+index, active, 1000+index); err != nil {
			t.Fatal(err)
		}
	}
	items, err := NewRepository(tx).ListActive(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 6 {
		t.Fatalf("active packaging types=%d", len(items))
	}
	for index := 1; index < len(items); index++ {
		previous, current := items[index-1], items[index]
		if previous.SortOrder > current.SortOrder || (previous.SortOrder == current.SortOrder && previous.ID >= current.ID) || !current.Active {
			t.Fatalf("unordered or inactive items=%+v", items)
		}
	}
}
