package promotions_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/promotions"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type rowDouble func(...any) error

func (r rowDouble) Scan(dest ...any) error { return r(dest...) }

type dbDouble struct {
	tx       pgx.Tx
	beginErr error
	row      pgx.Row
	ctx      context.Context
	sql      string
	args     []any
	begin    int
	queries  int
}

func (d *dbDouble) Begin(ctx context.Context) (pgx.Tx, error) {
	d.ctx, d.begin = ctx, d.begin+1
	return d.tx, d.beginErr
}
func (d *dbDouble) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.ctx, d.queries = ctx, d.queries+1
	d.sql, d.args = sql, args
	return d.row
}

var _ promotions.DB = (*pgxpool.Pool)(nil)

type txDouble struct {
	rows      []pgx.Row
	rowSQL    []string
	rowArgs   [][]any
	execSQL   []string
	execArgs  [][]any
	execTag   pgconn.CommandTag
	execErr   error
	commitErr error
	commit    int
	rollback  int
	contexts  []context.Context
}

func (t *txDouble) Begin(context.Context) (pgx.Tx, error) { panic("unexpected nested transaction") }
func (t *txDouble) Commit(ctx context.Context) error {
	t.contexts, t.commit = append(t.contexts, ctx), t.commit+1
	return t.commitErr
}
func (t *txDouble) Rollback(ctx context.Context) error {
	t.contexts, t.rollback = append(t.contexts, ctx), t.rollback+1
	return nil
}
func (t *txDouble) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	panic("unexpected CopyFrom")
}
func (t *txDouble) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults {
	panic("unexpected SendBatch")
}
func (t *txDouble) LargeObjects() pgx.LargeObjects { panic("unexpected LargeObjects") }
func (t *txDouble) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	panic("unexpected Prepare")
}
func (t *txDouble) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.contexts, t.execSQL, t.execArgs = append(t.contexts, ctx), append(t.execSQL, sql), append(t.execArgs, args)
	return t.execTag, t.execErr
}
func (t *txDouble) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("unexpected Query")
}
func (t *txDouble) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	t.contexts, t.rowSQL, t.rowArgs = append(t.contexts, ctx), append(t.rowSQL, sql), append(t.rowArgs, args)
	row := t.rows[0]
	t.rows = t.rows[1:]
	return row
}
func (t *txDouble) Conn() *pgx.Conn { return nil }

func assign(dest []any, values ...any) {
	for i, value := range values {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(value))
	}
}

func promotionRow(value promotions.Promotion) pgx.Row {
	return rowDouble(func(dest ...any) error {
		assign(dest, value.ID, value.ProductID, value.PromotionalPriceCents,
			value.MinimumQuantity, value.StartsAt, value.EndsAt, value.Active, value.CreatedAt, value.UpdatedAt)
		return nil
	})
}

func lockRow() pgx.Row {
	return rowDouble(func(dest ...any) error { assign(dest, 1); return nil })
}

func errorRow(err error) pgx.Row   { return rowDouble(func(...any) error { return err }) }
func normalized(sql string) string { return strings.Join(strings.Fields(sql), " ") }

// Les doubles SQL vérifient l'ordre volontaire verrou Product puis UPSERT/DELETE et le mapping des
// contraintes ; le pré-check seul ne doit jamais devenir l'autorité de concurrence.
func TestGetByProductID(t *testing.T) {
	start := time.Date(2026, 9, 10, 6, 0, 0, 0, time.UTC)
	want := promotions.Promotion{ID: 9, ProductID: 42, PromotionalPriceCents: 800,
		StartsAt: &start, EndsAt: nil, Active: false, CreatedAt: start.Add(-time.Hour), UpdatedAt: start}
	ctx := context.WithValue(context.Background(), struct{}{}, "exact")
	db := &dbDouble{row: promotionRow(want)}
	got, err := promotions.NewRepository(db).GetByProductID(ctx, want.ProductID)
	if err != nil || !reflect.DeepEqual(got, want) || db.ctx != ctx || db.queries != 1 {
		t.Fatal("GetByProductID incorrect")
	}
	if normalized(db.sql) != "SELECT id, product_id, promotional_price_cents, minimum_quantity, starts_at, ends_at, active, created_at, updated_at FROM product_promotions WHERE product_id = $1;" || !reflect.DeepEqual(db.args, []any{want.ProductID}) {
		t.Fatal("SQL ou argument GetByProductID incorrect")
	}
}

func TestGetByProductIDErrors(t *testing.T) {
	private := errors.New("PRIVATE_GET")
	for _, tc := range []struct{ cause, want error }{{pgx.ErrNoRows, promotions.ErrPromotionNotFound}, {private, nil}} {
		db := &dbDouble{row: errorRow(tc.cause)}
		got, err := promotions.NewRepository(db).GetByProductID(context.Background(), 42)
		if got != (promotions.Promotion{}) || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Fatal("erreur Get incorrecte")
		}
		if tc.want == nil && (!errors.Is(err, tc.cause) || strings.Contains(err.Error(), "PRIVATE_GET")) {
			t.Fatal("cause Get perdue ou exposée")
		}
	}
}

func TestUpsertCreateAndUpdate(t *testing.T) {
	base := time.Date(2026, 9, 10, 6, 0, 0, 0, time.UTC)
	for _, active := range []bool{true, false} {
		start, end := base, base.Add(time.Hour)
		minimumQuantity := int32(3)
		want := promotions.Promotion{ID: 7, ProductID: 42, PromotionalPriceCents: 800,
			MinimumQuantity: &minimumQuantity, StartsAt: &start, EndsAt: &end, Active: active, CreatedAt: base.Add(-time.Hour), UpdatedAt: base}
		tx := &txDouble{rows: []pgx.Row{lockRow(), promotionRow(want)}}
		db := &dbDouble{tx: tx}
		ctx := context.WithValue(context.Background(), struct{}{}, active)
		got, err := promotions.NewRepository(db).Upsert(ctx, 42, 800, &minimumQuantity, &start, &end, active)
		if err != nil || !reflect.DeepEqual(got, want) || db.ctx != ctx || db.begin != 1 || tx.commit != 1 || tx.rollback != 1 {
			t.Fatal("transaction Upsert incorrecte")
		}
		if normalized(tx.rowSQL[0]) != "SELECT 1 FROM products WHERE id = $1 FOR UPDATE;" || !reflect.DeepEqual(tx.rowArgs[0], []any{int64(42)}) {
			t.Fatal("verrou Product incorrect")
		}
		if !strings.Contains(normalized(tx.rowSQL[1]), "ON CONFLICT (product_id) DO UPDATE SET") ||
			!strings.Contains(normalized(tx.rowSQL[1]), "updated_at = NOW()") ||
			!reflect.DeepEqual(tx.rowArgs[1], []any{int64(42), int32(800), &minimumQuantity, &start, &end, active}) {
			t.Fatal("SQL ou arguments Upsert incorrects")
		}
		for _, seen := range tx.contexts {
			if seen != ctx {
				t.Fatal("contexte Upsert remplacé")
			}
		}
	}
}

func TestUpsertErrors(t *testing.T) {
	private := "PRIVATE_WRITE"
	priceConflict := &pgconn.PgError{Code: "23514", ConstraintName: "chk_product_promotion_below_product_price", Message: private}
	positive := &pgconn.PgError{Code: "23514", ConstraintName: "chk_product_promotions_price_positive", Message: private}
	dates := &pgconn.PgError{Code: "23514", ConstraintName: "chk_product_promotions_dates_order", Message: private}
	fk := &pgconn.PgError{Code: "23503", ConstraintName: "fk_promotion_product", Message: private}
	for _, tc := range []struct {
		name      string
		beginErr  error
		rows      []pgx.Row
		commitErr error
		want      error
		rowCalls  int
	}{
		{"begin", errors.New(private), nil, nil, nil, 0},
		{"product_absent", nil, []pgx.Row{errorRow(pgx.ErrNoRows)}, nil, promotions.ErrProductNotFound, 1},
		{"lock_technical", nil, []pgx.Row{errorRow(errors.New(private))}, nil, nil, 1},
		{"price_conflict", nil, []pgx.Row{lockRow(), errorRow(priceConflict)}, nil, promotions.ErrPromotionPriceConflict, 2},
		{"positive_check", nil, []pgx.Row{lockRow(), errorRow(positive)}, nil, nil, 2},
		{"dates_check", nil, []pgx.Row{lockRow(), errorRow(dates)}, nil, nil, 2},
		{"fk", nil, []pgx.Row{lockRow(), errorRow(fk)}, nil, promotions.ErrProductNotFound, 2},
		{"commit", nil, []pgx.Row{lockRow(), promotionRow(promotions.Promotion{})}, errors.New(private), nil, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &txDouble{rows: tc.rows, commitErr: tc.commitErr}
			db := &dbDouble{tx: tx, beginErr: tc.beginErr}
			got, err := promotions.NewRepository(db).Upsert(context.Background(), 42, 800, nil, nil, nil, true)
			if got != (promotions.Promotion{}) || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatal("mapping erreur Upsert incorrect")
			}
			if tc.want == nil && (errors.Is(err, promotions.ErrPromotionPriceConflict) || errors.Is(err, promotions.ErrProductNotFound)) {
				t.Fatal("erreur technique reclassée")
			}
			if strings.Contains(err.Error(), private) || len(tx.rowSQL) != tc.rowCalls {
				t.Fatal("message sensible exposé ou appels inattendus")
			}
			if tc.beginErr == nil && tx.rollback != 1 {
				t.Fatal("rollback de protection absent")
			}
		})
	}
}

func TestDeleteByProductID(t *testing.T) {
	for _, affected := range []int64{0, 1} {
		tx := &txDouble{rows: []pgx.Row{lockRow()}, execTag: pgconn.NewCommandTag("DELETE " + string(rune('0'+affected)))}
		err := promotions.NewRepository(&dbDouble{tx: tx}).DeleteByProductID(context.Background(), 42)
		if err != nil || tx.commit != 1 || tx.rollback != 1 || len(tx.execSQL) != 1 || !reflect.DeepEqual(tx.execArgs[0], []any{int64(42)}) {
			t.Fatal("Delete idempotent incorrect")
		}
		if normalized(tx.execSQL[0]) != "DELETE FROM product_promotions WHERE product_id = $1;" {
			t.Fatal("SQL Delete incorrect")
		}
	}
}

func TestDeleteByProductIDErrors(t *testing.T) {
	private := errors.New("PRIVATE_DELETE")
	for _, tc := range []struct {
		name      string
		rows      []pgx.Row
		tag       pgconn.CommandTag
		execErr   error
		commitErr error
		want      error
	}{
		{"product_absent", []pgx.Row{errorRow(pgx.ErrNoRows)}, pgconn.CommandTag{}, nil, nil, promotions.ErrProductNotFound},
		{"lock", []pgx.Row{errorRow(private)}, pgconn.CommandTag{}, nil, nil, nil},
		{"exec", []pgx.Row{lockRow()}, pgconn.CommandTag{}, private, nil, nil},
		{"too_many", []pgx.Row{lockRow()}, pgconn.NewCommandTag("DELETE 2"), nil, nil, nil},
		{"commit", []pgx.Row{lockRow()}, pgconn.NewCommandTag("DELETE 1"), nil, private, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &txDouble{rows: tc.rows, execTag: tc.tag, execErr: tc.execErr, commitErr: tc.commitErr}
			err := promotions.NewRepository(&dbDouble{tx: tx}).DeleteByProductID(context.Background(), 42)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) || strings.Contains(err.Error(), "PRIVATE_DELETE") {
				t.Fatal("erreur Delete incorrecte")
			}
			if tx.rollback != 1 {
				t.Fatal("rollback Delete absent")
			}
		})
	}
}
