package orders

import (
	"context"
	"testing"

	"foodshop/api/internal/testdb"
)

func TestTemporaryOrderDatabaseCanStopAt072(t *testing.T) {
	fixture := testdb.Create(t, "history", orderMigrationsThrough(t, 72))
	var terminal string
	if err := fixture.Pool.QueryRow(context.Background(), `SELECT max(version) FROM schema_migrations`).Scan(&terminal); err != nil {
		t.Fatal(err)
	}
	if terminal != "072_add_promotion_minimum_quantity" {
		t.Fatalf("temporary database terminal migration=%s", terminal)
	}
}
