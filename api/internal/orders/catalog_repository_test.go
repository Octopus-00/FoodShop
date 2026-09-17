package orders

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

func TestLockProductsSortsDeduplicatesAndLoadsFacts(t *testing.T) {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	db := &customerDBDouble{rows: []pgx.Row{
		catalogProductLockRow(2, 6),
		catalogProductLockRow(7, 5),
		customerRow{values: []any{int64(5)}},
		customerRow{values: []any{int64(6)}},
		lockedProductRow(2, 6, false, false),
		customerRow{err: pgx.ErrNoRows},
		lockedProductRow(7, 5, true, true),
		promotionRow(70, 7, now),
	}}

	products, err := (&TransactionStore{db: db}).LockProducts(context.Background(), catalogaudience.Individual, []int64{7, 2, 7})
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 2 || products[0].ID != 2 || products[1].ID != 7 {
		t.Fatalf("résultat non trié/dédupliqué: %+v", products)
	}
	if products[0].Active || products[0].TaxCategoryActive || products[0].VATRate.PostgreSQLString() != "8.10" {
		t.Fatalf("Product ou Tax Category inactive masqué: %+v", products[0])
	}
	if products[0].Promotion != nil {
		t.Fatal("absence Promotion non préservée")
	}
	if products[1].Promotion == nil || products[1].Promotion.ProductID != 7 || products[1].Promotion.StartsAt == nil ||
		products[1].Promotion.MinimumQuantity == nil || *products[1].Promotion.MinimumQuantity != 3 {
		t.Fatalf("Promotion non chargée: %+v", products[1].Promotion)
	}
	wantArgs := [][]any{{int64(2), catalogaudience.Individual}, {int64(7), catalogaudience.Individual}, {int64(5)}, {int64(6)}, {int64(2), catalogaudience.Individual}, {int64(2), catalogaudience.Individual}, {int64(7), catalogaudience.Individual}, {int64(7), catalogaudience.Individual}}
	if !reflect.DeepEqual(db.args, wantArgs) {
		t.Fatalf("ordre SQL=%#v, attendu=%#v", db.args, wantArgs)
	}
	if !strings.Contains(db.queries[0], "FOR UPDATE") || !strings.Contains(db.queries[2], "FOR SHARE") || !strings.Contains(db.queries[5], "FOR SHARE") {
		t.Fatal("verrous Product/Tax/Promotion manquants")
	}
}

func TestLockProductsReportsExactMissingID(t *testing.T) {
	db := &customerDBDouble{rows: []pgx.Row{
		catalogProductLockRow(2, 5),
		customerRow{err: pgx.ErrNoRows},
	}}
	_, err := (&TransactionStore{db: db}).LockProducts(context.Background(), catalogaudience.Individual, []int64{9, 2})
	var missing ProductNotFoundError
	if !errors.Is(err, ErrProductNotFound) || !errors.As(err, &missing) || missing.ProductID != 9 {
		t.Fatalf("Product absent mal identifié: %v", err)
	}
}

func TestLockProductsWrapsUnexpectedDatabaseError(t *testing.T) {
	private := errors.New("private product database detail")
	db := &customerDBDouble{rows: []pgx.Row{customerRow{err: private}}}
	_, err := (&TransactionStore{db: db}).LockProducts(context.Background(), catalogaudience.Individual, []int64{4})
	if !errors.Is(err, private) || strings.Contains(err.Error(), private.Error()) {
		t.Fatalf("erreur SQL incorrecte: %v", err)
	}
}

func TestLockStocksSortsAndPreservesZero(t *testing.T) {
	db := &customerDBDouble{rows: []pgx.Row{
		customerRow{values: []any{int64(2), "0.000"}},
		customerRow{values: []any{int64(8), "12.345"}},
	}}
	stocks, err := (&TransactionStore{db: db}).LockStocks(context.Background(), []int64{8, 2, 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(stocks) != 2 || stocks[0] != (LockedStock{ProductID: 2, Available: 0}) || stocks[1] != (LockedStock{ProductID: 8, Available: 12345}) {
		t.Fatalf("Stocks incorrects: %+v", stocks)
	}
	if !reflect.DeepEqual(db.args, [][]any{{int64(2)}, {int64(8)}}) {
		t.Fatalf("ordre Stock incorrect: %#v", db.args)
	}
	assertQueriesUseForUpdate(t, db)
}

func TestLockStocksReportsAbsenceAndDatabaseFailure(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		db := &customerDBDouble{rows: []pgx.Row{customerRow{err: pgx.ErrNoRows}}}
		_, err := (&TransactionStore{db: db}).LockStocks(context.Background(), []int64{14})
		var missing StockNotFoundError
		if !errors.Is(err, ErrStockNotFound) || !errors.As(err, &missing) || missing.ProductID != 14 {
			t.Fatalf("Stock absent mal identifié: %v", err)
		}
	})

	t.Run("database", func(t *testing.T) {
		private := errors.New("private stock database detail")
		db := &customerDBDouble{rows: []pgx.Row{customerRow{err: private}}}
		_, err := (&TransactionStore{db: db}).LockStocks(context.Background(), []int64{14})
		if !errors.Is(err, private) || strings.Contains(err.Error(), private.Error()) {
			t.Fatalf("erreur SQL incorrecte: %v", err)
		}
	})
}

func TestParseStockMilliUnits(t *testing.T) {
	for _, test := range []struct {
		value string
		want  StockMilliUnits
		err   error
	}{
		{"0", 0, nil},
		{"000.000", 0, nil},
		{"1", 1000, nil},
		{"999999999.999", 999999999999, nil},
		{"-0.001", 0, ErrNonPositiveQuantity},
		{"1.0000", 0, ErrQuantityPrecision},
		{"1000000000.000", 0, ErrQuantityOutOfRange},
		{"1e2", 0, ErrInvalidQuantitySyntax},
	} {
		got, err := parseStockMilliUnits(test.value)
		if got != test.want || !errors.Is(err, test.err) {
			t.Errorf("parseStockMilliUnits(%q)=(%d,%v), attendu=(%d,%v)", test.value, got, err, test.want, test.err)
		}
	}
}

func catalogProductLockRow(productID, taxID int64) pgx.Row {
	return customerRow{values: []any{productID, taxID}}
}

func lockedProductRow(productID, taxID int64, productActive, taxActive bool) pgx.Row {
	detail, origin, weight := "Détail", "CH", "1.500"
	return customerRow{values: []any{
		productID, "REF", "Produit", &detail, &origin, "KG", &weight, productActive,
		int32(1200), taxID, "8.10", taxActive,
	}}
}

func promotionRow(id, productID int64, startsAt time.Time) pgx.Row {
	minimum := int32(3)
	return customerRow{values: []any{
		id, productID, int32(900), &minimum, &startsAt, nil, true, startsAt, startsAt,
	}}
}
