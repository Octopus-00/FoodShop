package categories_test

import (
	"foodshop/api/internal/categories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"testing"
)

func TestCategoryRepositoryInterfaces(t *testing.T) {
	var _ categories.DBTX = (*pgx.Conn)(nil)
	var _ categories.DBTX = (*pgxpool.Pool)(nil)
}
