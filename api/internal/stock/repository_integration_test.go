package stock

import (
	"context"
	"os"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"github.com/joho/godotenv"
)

func TestRepositoryPostgreSQLFiltersAndDashboardCount(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("PostgreSQL disabled")
	}
	_ = godotenv.Load("../../.env")
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("base interdite")
	}
	pool, err := database.ConnectPool(context.Background(), cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	defer pool.Close()
	repo := NewRepository(pool)
	all, err := repo.List(context.Background(), Query{Page: 1, Limit: 40})
	if err != nil {
		t.Fatal(err)
	}
	critical, err := repo.List(context.Background(), Query{Page: 1, Limit: 100, CriticalOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	var dashboardCount int64
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM products p LEFT JOIN stocks s ON s.product_id=p.id WHERE `+ActiveCriticalPredicateSQL).Scan(&dashboardCount); err != nil {
		t.Fatal(err)
	}
	if critical.Total != dashboardCount || all.Total < critical.Total {
		t.Fatalf("all=%d critical=%d dashboard=%d", all.Total, critical.Total, dashboardCount)
	}
	for _, item := range critical.Items {
		if !item.Critical {
			t.Fatalf("non critical=%+v", item)
		}
	}
	for _, search := range []string{"%", "_", `\`} {
		page, err := repo.List(context.Background(), Query{Page: 1, Limit: 40, Search: search})
		if err != nil {
			t.Fatal(err)
		}
		var expected int64
		pattern := "%" + escapeLike(search) + "%"
		if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM products p LEFT JOIN stocks s ON s.product_id=p.id WHERE `+filteredStockWhere, pattern, false).Scan(&expected); err != nil {
			t.Fatal(err)
		}
		if page.Total != expected {
			t.Fatalf("search=%q total=%d expected=%d", search, page.Total, expected)
		}
	}
}
