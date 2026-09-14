package dashboard

import (
	"context"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func TestRepositoryMatchesPostgreSQLOperationalSnapshot(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("PostgreSQL test disabled")
	}
	_ = godotenv.Load("../../.env")
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("base interdite: %q", cfg.DBName)
	}
	pool, err := database.ConnectPool(context.Background(), cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	defer pool.Close()
	tx, err := pool.BeginTx(context.Background(), pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		t.Fatal("transaction PostgreSQL impossible")
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	result, err := NewRepository(tx).Load(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	var pending, activeProducts, critical, promotions, users int64
	err = tx.QueryRow(context.Background(), summarySQL, now).Scan(&pending, &activeProducts, &critical, &promotions, &users)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != (Summary{pending, activeProducts, critical, promotions, users}) {
		t.Fatalf("summary=%+v", result.Summary)
	}
	if len(result.RecentOrders) > 5 || len(result.OrdersByStatus) != 6 || len(result.CriticalStock) > 5 {
		t.Fatalf("sizes recent=%d statuses=%d critical=%d", len(result.RecentOrders), len(result.OrdersByStatus), len(result.CriticalStock))
	}
	want := []string{"PENDING", "VALIDATED", "PREPARATION", "DELIVERY", "DELIVERED", "CANCELLED"}
	for i, status := range want {
		if result.OrdersByStatus[i].Status != status {
			t.Fatalf("status[%d]=%s", i, result.OrdersByStatus[i].Status)
		}
	}
	for i := 1; i < len(result.RecentOrders); i++ {
		a, b := result.RecentOrders[i-1], result.RecentOrders[i]
		if a.CreatedAt.Before(b.CreatedAt) || (a.CreatedAt.Equal(b.CreatedAt) && a.ID < b.ID) {
			t.Fatal("recent order unstable")
		}
	}
	for _, item := range result.CriticalStock {
		if item.Quantity != nil {
			var critical bool
			if err := tx.QueryRow(context.Background(), `SELECT quantity <= minimum_stock FROM stocks JOIN products ON products.id=stocks.product_id WHERE products.id=$1 AND products.active`, item.ID).Scan(&critical); err != nil || !critical {
				t.Fatalf("critical product=%d err=%v", item.ID, err)
			}
		}
	}
}
