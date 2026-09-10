package subcategories_test

import (
	"foodshop/api/internal/subcategories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"testing"
)

func TestSubcategoryRepositoryInterfaces(t *testing.T) {
	var _ subcategories.DBTX = (*pgx.Conn)(nil)
	var _ subcategories.DBTX = (*pgxpool.Pool)(nil)
}
