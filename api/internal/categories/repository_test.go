package categories_test

import (
	"foodshop/api/internal/categories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"testing"
)

func TestCategoryRepositoryInterfaces(t *testing.T) {
	var _ categories.DBTX = (*pgx.Conn)(nil)
	var _ categories.DBTX = (*pgxpool.Pool)(nil)
}

func TestCategoryReorderUsesBoundBigintArrayAndFixedOrdinality(t *testing.T) {
	source, err := os.ReadFile("repository.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, fragment := range []string{"unnest($1::bigint[])", "WITH ORDINALITY", "category.customer_type=$2"} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("missing fixed array SQL fragment %q", fragment)
		}
	}
}
