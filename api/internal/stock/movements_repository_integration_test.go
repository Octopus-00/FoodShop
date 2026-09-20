package stock

import (
	"context"
	"os"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"github.com/joho/godotenv"
)

func TestMovementRepositoryPostgreSQLFilters(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("PostgreSQL disabled")
	}
	_ = godotenv.Load("../../.env")
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatal("base interdite")
	}
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	defer pool.Close()
	repository := NewRepository(pool)
	page, err := repository.ListMovements(ctx, MovementQuery{Page: 1, Limit: 40})
	if err != nil {
		t.Fatal(err)
	}
	var expected int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements`).Scan(&expected); err != nil || page.Total != expected {
		t.Fatalf("total=%d expected=%d err=%v", page.Total, expected, err)
	}
	for index := 1; index < len(page.Items); index++ {
		previous, current := page.Items[index-1], page.Items[index]
		if previous.CreatedAt.Before(current.CreatedAt) || (previous.CreatedAt.Equal(current.CreatedAt) && previous.ID <= current.ID) {
			t.Fatal("ordre non déterministe")
		}
	}
	for _, movementType := range []string{MovementReceipt, MovementSale, MovementAdjustment, MovementLoss, MovementReturn, MovementReplacement} {
		filtered, err := repository.ListMovements(ctx, MovementQuery{Page: 1, Limit: 1, Type: movementType})
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE movement_type::text=$1`, movementType).Scan(&expected); err != nil || filtered.Total != expected {
			t.Fatalf("type=%s total=%d expected=%d err=%v", movementType, filtered.Total, expected, err)
		}
	}
	for _, search := range []string{"%", "_", `\`} {
		filtered, err := repository.ListMovements(ctx, MovementQuery{Page: 1, Limit: 1, Search: search})
		if err != nil {
			t.Fatal(err)
		}
		pattern := "%" + escapeLike(search) + "%"
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE product_reference ILIKE $1 ESCAPE '\' OR product_name ILIKE $1 ESCAPE '\'`, pattern).Scan(&expected); err != nil || filtered.Total != expected {
			t.Fatalf("search=%q total=%d expected=%d err=%v", search, filtered.Total, expected, err)
		}
	}
	if len(page.Items) > 0 && page.Items[0].ProductID != nil {
		filtered, err := repository.ListMovements(ctx, MovementQuery{Page: 1, Limit: 100, ProductID: page.Items[0].ProductID})
		if err != nil {
			t.Fatal(err)
		}
		for _, movement := range filtered.Items {
			if movement.ProductID == nil || *movement.ProductID != *page.Items[0].ProductID {
				t.Fatal("filtre produit incorrect")
			}
		}
	}
}
