package categories_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/categories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type dbDouble struct {
	ctx        context.Context
	sql        string
	args       []any
	row        pgx.Row
	rows       pgx.Rows
	queryErr   error
	tag        pgconn.CommandTag
	execErr    error
	rowCalls   int
	queryCalls int
	execCalls  int
}

func (d *dbDouble) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.ctx, d.sql, d.args = ctx, sql, args
	d.rowCalls++
	return d.row
}

func (d *dbDouble) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.ctx, d.sql, d.args = ctx, sql, args
	d.queryCalls++
	return d.rows, d.queryErr
}

func (d *dbDouble) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.ctx, d.sql, d.args = ctx, sql, args
	d.execCalls++
	return d.tag, d.execErr
}

var _ categories.DBTX = (*pgx.Conn)(nil)
var _ categories.DBTX = (*pgxpool.Pool)(nil)

type rowDouble func(...any) error

func (r rowDouble) Scan(dest ...any) error { return r(dest...) }

// rowsDouble implémente pgx.Rows sans connexion. Next avance dans les valeurs,
// Scan remplit les pointeurs et Err simule une erreur finale du flux PostgreSQL.
type rowsDouble struct {
	values    [][]any
	index     int
	scanErrAt int
	scanErr   error
	finalErr  error
	closed    bool
}

func newRows(values ...[]any) *rowsDouble {
	return &rowsDouble{values: values, index: -1, scanErrAt: -1}
}

func (r *rowsDouble) Close()                                       { r.closed = true }
func (r *rowsDouble) Err() error                                   { return r.finalErr }
func (r *rowsDouble) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *rowsDouble) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *rowsDouble) Values() ([]any, error)                       { return r.values[r.index], nil }
func (r *rowsDouble) RawValues() [][]byte                          { return nil }
func (r *rowsDouble) Conn() *pgx.Conn                              { return nil }
func (r *rowsDouble) Next() bool {
	r.index++
	if r.index >= len(r.values) {
		r.closed = true
		return false
	}
	return true
}
func (r *rowsDouble) Scan(dest ...any) error {
	if r.index == r.scanErrAt {
		return r.scanErr
	}
	assign(dest, r.values[r.index])
	return nil
}

func assign(dest, values []any) {
	if len(dest) != len(values) {
		panic("nombre de colonnes incorrect dans le double")
	}
	for i, value := range values {
		target := reflect.ValueOf(dest[i]).Elem()
		if target.Type() != reflect.TypeOf(value) {
			panic("type de colonne incorrect dans le double")
		}
		target.Set(reflect.ValueOf(value))
	}
}

func categoryValues(category categories.Category) []any {
	return []any{category.ID, category.Name, category.Active, category.CreatedAt, category.UpdatedAt}
}

func categoryRow(category categories.Category) pgx.Row {
	return rowDouble(func(dest ...any) error {
		assign(dest, categoryValues(category))
		return nil
	})
}

func normalizedSQL(sql string) string { return strings.Join(strings.Fields(sql), " ") }

func TestCreate(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	want := categories.Category{ID: 42, Name: "  Nom transmis exactement  ", Active: true, CreatedAt: now, UpdatedAt: now}
	db := &dbDouble{row: categoryRow(want)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	got, err := categories.NewRepository(db).Create(ctx, want.Name)
	if err != nil || got != want {
		t.Fatal("catégorie créée incorrectement")
	}
	wantSQL := "INSERT INTO categories (name) VALUES ($1) RETURNING id, name, active, created_at, updated_at;"
	if normalizedSQL(db.sql) != wantSQL || !reflect.DeepEqual(db.args, []any{want.Name}) {
		t.Fatal("SQL ou arguments Create incorrects")
	}
	if db.ctx != ctx || db.rowCalls != 1 {
		t.Fatal("contexte ou nombre d'appels Create incorrect")
	}
}

func TestCreateErrors(t *testing.T) {
	const sensitive = "SENTINEL_PRIVATE_CATEGORY_VALUE"
	for _, tc := range []struct {
		name     string
		cause    error
		want     error
		semantic bool
	}{
		{"name_conflict", &pgconn.PgError{Code: "23505", ConstraintName: "categories_name_ci_uidx", Message: sensitive}, categories.ErrCategoryNameConflict, true},
		{"other_unique", &pgconn.PgError{Code: "23505", ConstraintName: "future_unique", Message: sensitive}, nil, false},
		{"check", &pgconn.PgError{Code: "23514", ConstraintName: "chk_category_name_normalized", Message: sensitive}, nil, false},
		{"length", &pgconn.PgError{Code: "22001", Message: sensitive}, nil, false},
		{"generic", errors.New(sensitive), nil, false},
		{"context", context.Canceled, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &dbDouble{row: rowDouble(func(...any) error { return tc.cause })}
			got, err := categories.NewRepository(db).Create(context.Background(), "exact")
			if got != (categories.Category{}) || err == nil {
				t.Fatal("erreur Create attendue")
			}
			if tc.semantic != errors.Is(err, categories.ErrCategoryNameConflict) {
				t.Fatal("classement du conflit incorrect")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatal("sentinelle attendue absente")
			}
			if strings.Contains(err.Error(), sensitive) {
				t.Fatal("message technique sensible exposé")
			}
			if !errors.Is(err, tc.cause) {
				t.Fatal("cause technique perdue")
			}
		})
	}
}

func TestList(t *testing.T) {
	t0 := time.Date(2026, 9, 4, 10, 0, 0, 0, time.UTC)
	want := []categories.Category{
		{ID: 1, Name: "Première", Active: true, CreatedAt: t0, UpdatedAt: t0},
		{ID: 9, Name: "Inactive", Active: false, CreatedAt: t0.Add(time.Hour), UpdatedAt: t0.Add(2 * time.Hour)},
	}
	rows := newRows(categoryValues(want[0]), categoryValues(want[1]))
	db := &dbDouble{rows: rows}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	got, err := categories.NewRepository(db).List(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("liste incorrectement mappée")
	}
	wantSQL := "SELECT id, name, active, created_at, updated_at FROM categories ORDER BY id ASC;"
	if normalizedSQL(db.sql) != wantSQL || len(db.args) != 0 || db.ctx != ctx || db.queryCalls != 1 {
		t.Fatal("SQL, arguments ou contexte List incorrects")
	}
	if !rows.closed {
		t.Fatal("rows non fermées")
	}
}

func TestListEmpty(t *testing.T) {
	rows := newRows()
	got, err := categories.NewRepository(&dbDouble{rows: rows}).List(context.Background())
	if err != nil || got == nil || len(got) != 0 || !rows.closed {
		t.Fatal("la liste vide doit être non nil et les rows fermées")
	}
}

func TestListErrors(t *testing.T) {
	const sensitive = "SENTINEL_PRIVATE_ROWS_VALUE"
	first := categories.Category{ID: 1, Name: "Partielle", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	for _, tc := range []struct {
		name     string
		queryErr error
		rows     *rowsDouble
	}{
		{"query", errors.New(sensitive), nil},
		{"scan", nil, &rowsDouble{values: [][]any{categoryValues(first)}, index: -1, scanErrAt: 0, scanErr: errors.New(sensitive)}},
		{"rows_final", nil, &rowsDouble{values: [][]any{categoryValues(first)}, index: -1, scanErrAt: -1, finalErr: errors.New(sensitive)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := categories.NewRepository(&dbDouble{rows: tc.rows, queryErr: tc.queryErr}).List(context.Background())
			if err == nil || got != nil || strings.Contains(err.Error(), sensitive) {
				t.Fatal("erreur List mal gérée ou liste partielle retournée")
			}
			if tc.rows != nil && !tc.rows.closed {
				t.Fatal("rows non fermées après erreur")
			}
		})
	}
}

func TestUpdate(t *testing.T) {
	now := time.Date(2026, 9, 4, 14, 0, 0, 0, time.UTC)
	for _, active := range []bool{true, false} {
		want := categories.Category{ID: 7, Name: "  Exact  ", Active: active, CreatedAt: now.Add(-time.Hour), UpdatedAt: now}
		db := &dbDouble{row: categoryRow(want)}
		got, err := categories.NewRepository(db).Update(context.Background(), want.ID, want.Name, active)
		if err != nil || got != want {
			t.Fatal("Update incorrect")
		}
		wantSQL := "UPDATE categories SET name = $2, active = $3, updated_at = NOW() WHERE id = $1 RETURNING id, name, active, created_at, updated_at;"
		if normalizedSQL(db.sql) != wantSQL || !reflect.DeepEqual(db.args, []any{want.ID, want.Name, active}) {
			t.Fatal("SQL ou arguments Update incorrects")
		}
	}
}

func TestUpdateErrors(t *testing.T) {
	const sensitive = "SENTINEL_PRIVATE_UPDATE_VALUE"
	for _, tc := range []struct {
		name     string
		cause    error
		want     error
		conflict bool
	}{
		{"absent", pgx.ErrNoRows, categories.ErrCategoryNotFound, false},
		{"conflict", &pgconn.PgError{Code: "23505", ConstraintName: "categories_name_ci_uidx", Message: sensitive}, categories.ErrCategoryNameConflict, true},
		{"other_unique", &pgconn.PgError{Code: "23505", ConstraintName: "future_unique", Message: sensitive}, nil, false},
		{"technical", errors.New(sensitive), nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &dbDouble{row: rowDouble(func(...any) error { return tc.cause })}
			got, err := categories.NewRepository(db).Update(context.Background(), 8, " exact ", false)
			if got != (categories.Category{}) || err == nil {
				t.Fatal("erreur Update attendue")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatal("mapping Update incorrect")
			}
			if tc.conflict != errors.Is(err, categories.ErrCategoryNameConflict) {
				t.Fatal("classement conflit Update incorrect")
			}
			if strings.Contains(err.Error(), sensitive) {
				t.Fatal("message technique exposé")
			}
			if !reflect.DeepEqual(db.args, []any{int64(8), " exact ", false}) {
				t.Fatal("arguments Update transformés")
			}
		})
	}
}

func TestDelete(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		want error
	}{
		{"DELETE 1", nil},
		{"DELETE 0", categories.ErrCategoryNotFound},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			db := &dbDouble{tag: pgconn.NewCommandTag(tc.tag)}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			err := categories.NewRepository(db).Delete(ctx, 42)
			if !errors.Is(err, tc.want) {
				t.Fatal("RowsAffected Delete mal interprété")
			}
			if normalizedSQL(db.sql) != "DELETE FROM categories WHERE id = $1;" ||
				!reflect.DeepEqual(db.args, []any{int64(42)}) || db.ctx != ctx || db.execCalls != 1 {
				t.Fatal("SQL, id ou contexte Delete incorrect")
			}
		})
	}
}

func TestDeleteErrors(t *testing.T) {
	const sensitive = "SENTINEL_PRIVATE_DELETE_VALUE"
	for _, tc := range []struct {
		name  string
		cause error
		inUse bool
	}{
		{"subcategory", &pgconn.PgError{Code: "23503", ConstraintName: "fk_subcategory_category", Message: sensitive}, true},
		{"product", &pgconn.PgError{Code: "23503", ConstraintName: "fk_product_category", Message: sensitive}, true},
		{"other_fk", &pgconn.PgError{Code: "23503", ConstraintName: "future_fk", Message: sensitive}, false},
		{"generic", errors.New(sensitive), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &dbDouble{execErr: tc.cause}
			err := categories.NewRepository(db).Delete(context.Background(), 99)
			if err == nil || errors.Is(err, categories.ErrCategoryInUse) != tc.inUse {
				t.Fatal("mapping FK Delete incorrect")
			}
			if !errors.Is(err, tc.cause) || strings.Contains(err.Error(), sensitive) {
				t.Fatal("cause perdue ou message technique exposé")
			}
		})

	}

	db := &dbDouble{tag: pgconn.NewCommandTag("DELETE 2")}
	err := categories.NewRepository(db).Delete(context.Background(), 1)
	if err == nil || errors.Is(err, categories.ErrCategoryNotFound) || errors.Is(err, categories.ErrCategoryInUse) {
		t.Fatal("RowsAffected impossible non traité comme erreur technique")
	}
}

func TestCategoryModelHasOnlyPersistenceFields(t *testing.T) {
	typeOf := reflect.TypeOf(categories.Category{})
	want := []string{"ID", "Name", "Active", "CreatedAt", "UpdatedAt"}
	if typeOf.NumField() != len(want) {
		t.Fatal("nombre de champs Category inattendu")
	}
	for i, name := range want {
		field := typeOf.Field(i)
		if field.Name != name || field.Tag.Get("json") != "" {
			t.Fatalf("champ ou tag inattendu : %s", field.Name)
		}
	}
}

func TestErrorsRemainInspectableWithoutSensitiveText(t *testing.T) {
	const sensitive = "SENTINEL_DATABASE_SECRET"
	cause := fmt.Errorf("driver: %s", sensitive)
	db := &dbDouble{row: rowDouble(func(...any) error { return cause })}
	_, err := categories.NewRepository(db).Create(context.Background(), "name")
	if !errors.Is(err, cause) || strings.Contains(err.Error(), sensitive) {
		t.Fatal("cause non inspectable ou texte sensible exposé")
	}
}
