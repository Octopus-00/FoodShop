package subcategories_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/subcategories"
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

var _ subcategories.DBTX = (*pgx.Conn)(nil)
var _ subcategories.DBTX = (*pgxpool.Pool)(nil)

type rowDouble func(...any) error

func (r rowDouble) Scan(dest ...any) error { return r(dest...) }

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
		panic("nombre de colonnes incorrect")
	}
	for i, value := range values {
		target := reflect.ValueOf(dest[i]).Elem()
		if target.Type() != reflect.TypeOf(value) {
			panic("type de colonne incorrect")
		}
		target.Set(reflect.ValueOf(value))
	}
}

func values(s subcategories.Subcategory) []any {
	return []any{s.ID, s.CategoryID, s.Name, s.Active, s.CreatedAt, s.UpdatedAt}
}

func row(s subcategories.Subcategory) pgx.Row {
	return rowDouble(func(dest ...any) error {
		assign(dest, values(s))
		return nil
	})
}

func normalizedSQL(sql string) string { return strings.Join(strings.Fields(sql), " ") }

func TestCreate(t *testing.T) {
	now := time.Date(2026, 9, 5, 10, 0, 0, 0, time.UTC)
	want := subcategories.Subcategory{ID: 42, CategoryID: 7, Name: "  Nom exact  ", Active: true, CreatedAt: now, UpdatedAt: now}
	db := &dbDouble{row: row(want)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	got, err := subcategories.NewRepository(db).Create(ctx, want.CategoryID, want.Name)
	if err != nil || got != want {
		t.Fatal("Create incorrect")
	}
	wantSQL := "INSERT INTO subcategories ( category_id, name ) VALUES ($1, $2) RETURNING id, category_id, name, active, created_at, updated_at;"
	if normalizedSQL(db.sql) != wantSQL || !reflect.DeepEqual(db.args, []any{want.CategoryID, want.Name}) || db.ctx != ctx || db.rowCalls != 1 {
		t.Fatal("SQL, paramètres, contexte ou scan Create incorrect")
	}
}

func TestCreateErrors(t *testing.T) {
	const sensitive = "SENTINEL_PRIVATE_CREATE"
	for _, tc := range []struct {
		name  string
		cause error
		want  error
	}{
		{"parent_absent", &pgconn.PgError{Code: "23503", ConstraintName: "fk_subcategory_category", Message: sensitive}, subcategories.ErrParentCategoryNotFound},
		{"name_conflict", &pgconn.PgError{Code: "23505", ConstraintName: "subcategories_category_name_ci_uidx", Message: sensitive}, subcategories.ErrSubcategoryNameConflict},
		{"other_fk", &pgconn.PgError{Code: "23503", ConstraintName: "future_fk", Message: sensitive}, nil},
		{"other_unique", &pgconn.PgError{Code: "23505", ConstraintName: "future_unique", Message: sensitive}, nil},
		{"technical", errors.New(sensitive), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &dbDouble{row: rowDouble(func(...any) error { return tc.cause })}
			got, err := subcategories.NewRepository(db).Create(context.Background(), -9, " exact ")
			if got != (subcategories.Subcategory{}) || err == nil || !errors.Is(err, tc.cause) {
				t.Fatal("erreur Create ou cause incorrecte")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatal("sentinelle Create absente")
			}
			for _, sentinel := range []error{subcategories.ErrParentCategoryNotFound, subcategories.ErrSubcategoryNameConflict} {
				if sentinel != tc.want && errors.Is(err, sentinel) {
					t.Fatal("contrainte Create reclassée à tort")
				}
			}
			if strings.Contains(err.Error(), sensitive) || !reflect.DeepEqual(db.args, []any{int64(-9), " exact "}) {
				t.Fatal("détail exposé ou paramètres transformés")
			}
		})
	}
}

func TestList(t *testing.T) {
	t0 := time.Date(2026, 9, 5, 11, 0, 0, 0, time.UTC)
	want := []subcategories.Subcategory{
		{ID: 8, CategoryID: 2, Name: "Active", Active: true, CreatedAt: t0, UpdatedAt: t0},
		{ID: 3, CategoryID: 9, Name: "Inactive", Active: false, CreatedAt: t0.Add(time.Hour), UpdatedAt: t0.Add(2 * time.Hour)},
	}
	rows := newRows(values(want[0]), values(want[1]))
	db := &dbDouble{rows: rows}
	ctx := context.Background()
	got, err := subcategories.NewRepository(db).List(ctx)
	if err != nil || !reflect.DeepEqual(got, want) || !rows.closed {
		t.Fatal("résultat, ordre ou Close List incorrect")
	}
	wantSQL := "SELECT id, category_id, name, active, created_at, updated_at FROM subcategories ORDER BY category_id ASC, id ASC;"
	if normalizedSQL(db.sql) != wantSQL || len(db.args) != 0 || db.ctx != ctx || db.queryCalls != 1 {
		t.Fatal("SQL, ordre, paramètres ou contexte List incorrect")
	}
}

func TestListEmptyAndErrors(t *testing.T) {
	rows := newRows()
	got, err := subcategories.NewRepository(&dbDouble{rows: rows}).List(context.Background())
	if err != nil || got == nil || len(got) != 0 || !rows.closed {
		t.Fatal("liste vide doit être non nil et fermée")
	}

	const sensitive = "SENTINEL_PRIVATE_LIST"
	first := subcategories.Subcategory{ID: 1, CategoryID: 2, Name: "Partielle", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	for _, tc := range []struct {
		name     string
		queryErr error
		rows     *rowsDouble
	}{
		{"query", errors.New(sensitive), nil},
		{"scan", nil, &rowsDouble{values: [][]any{values(first)}, index: -1, scanErrAt: 0, scanErr: errors.New(sensitive)}},
		{"rows", nil, &rowsDouble{values: [][]any{values(first)}, index: -1, scanErrAt: -1, finalErr: errors.New(sensitive)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := subcategories.NewRepository(&dbDouble{rows: tc.rows, queryErr: tc.queryErr}).List(context.Background())
			if err == nil || got != nil || strings.Contains(err.Error(), sensitive) {
				t.Fatal("erreur List mal gérée")
			}
			if tc.rows != nil && !tc.rows.closed {
				t.Fatal("rows non fermées après erreur")
			}
		})
	}
}

func TestUpdate(t *testing.T) {
	now := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	for _, active := range []bool{true, false} {
		want := subcategories.Subcategory{ID: 7, CategoryID: 99, Name: " exact ", Active: active, CreatedAt: now.Add(-time.Hour), UpdatedAt: now}
		db := &dbDouble{row: row(want)}
		ctx := context.Background()
		got, err := subcategories.NewRepository(db).Update(ctx, want.ID, want.Name, active)
		if err != nil || got != want {
			t.Fatal("Update incorrect")
		}
		wantSQL := "UPDATE subcategories SET name = $2, active = $3, updated_at = NOW() WHERE id = $1 RETURNING id, category_id, name, active, created_at, updated_at;"
		if normalizedSQL(db.sql) != wantSQL || !reflect.DeepEqual(db.args, []any{want.ID, want.Name, active}) || db.ctx != ctx {
			t.Fatal("SQL Update, paramètres ou immutabilité category_id incorrects")
		}
	}
}

func TestUpdateErrors(t *testing.T) {
	const sensitive = "SENTINEL_PRIVATE_UPDATE"
	for _, tc := range []struct {
		name  string
		cause error
		want  error
	}{
		{"absent", pgx.ErrNoRows, subcategories.ErrSubcategoryNotFound},
		{"conflict", &pgconn.PgError{Code: "23505", ConstraintName: "subcategories_category_name_ci_uidx", Message: sensitive}, subcategories.ErrSubcategoryNameConflict},
		{"other_unique", &pgconn.PgError{Code: "23505", ConstraintName: "future_unique", Message: sensitive}, nil},
		{"technical", errors.New(sensitive), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &dbDouble{row: rowDouble(func(...any) error { return tc.cause })}
			got, err := subcategories.NewRepository(db).Update(context.Background(), 8, " exact ", false)
			if got != (subcategories.Subcategory{}) || err == nil {
				t.Fatal("erreur Update attendue")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatal("sentinelle Update absente")
			}
			if tc.want == nil && errors.Is(err, subcategories.ErrSubcategoryNameConflict) {
				t.Fatal("autre contrainte reclassée")
			}
			if strings.Contains(err.Error(), sensitive) || !reflect.DeepEqual(db.args, []any{int64(8), " exact ", false}) {
				t.Fatal("détail exposé ou paramètres transformés")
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
		{"DELETE 0", subcategories.ErrSubcategoryNotFound},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			db := &dbDouble{tag: pgconn.NewCommandTag(tc.tag)}
			ctx := context.Background()
			err := subcategories.NewRepository(db).Delete(ctx, 42)
			if !errors.Is(err, tc.want) || normalizedSQL(db.sql) != "DELETE FROM subcategories WHERE id = $1;" ||
				!reflect.DeepEqual(db.args, []any{int64(42)}) || db.ctx != ctx || db.execCalls != 1 {
				t.Fatal("Delete incorrect")
			}
		})
	}
}

func TestDeleteErrors(t *testing.T) {
	const sensitive = "SENTINEL_PRIVATE_DELETE"
	for _, tc := range []struct {
		name  string
		cause error
		inUse bool
	}{
		{"product", &pgconn.PgError{Code: "23503", ConstraintName: "fk_product_subcategory", Message: sensitive}, true},
		{"other_fk", &pgconn.PgError{Code: "23503", ConstraintName: "future_fk", Message: sensitive}, false},
		{"technical", errors.New(sensitive), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &dbDouble{execErr: tc.cause}
			err := subcategories.NewRepository(db).Delete(context.Background(), 9)
			if err == nil || errors.Is(err, subcategories.ErrSubcategoryInUse) != tc.inUse || !errors.Is(err, tc.cause) || strings.Contains(err.Error(), sensitive) {
				t.Fatal("mapping Delete, cause ou masquage incorrect")
			}
		})
	}

	err := subcategories.NewRepository(&dbDouble{tag: pgconn.NewCommandTag("DELETE 2")}).Delete(context.Background(), 1)
	if err == nil || errors.Is(err, subcategories.ErrSubcategoryNotFound) || errors.Is(err, subcategories.ErrSubcategoryInUse) {
		t.Fatal("RowsAffected impossible non traité comme erreur technique")
	}
}

func TestModelAndTechnicalError(t *testing.T) {
	typeOf := reflect.TypeOf(subcategories.Subcategory{})
	want := []string{"ID", "CategoryID", "Name", "Active", "CreatedAt", "UpdatedAt"}
	if typeOf.NumField() != len(want) {
		t.Fatal("nombre de champs inattendu")
	}
	for i, name := range want {
		field := typeOf.Field(i)
		if field.Name != name || field.Tag.Get("json") != "" {
			t.Fatal("champ ou tag JSON inattendu")
		}
	}

	const sensitive = "SENTINEL_DATABASE_SECRET"
	cause := fmt.Errorf("driver: %s", sensitive)
	db := &dbDouble{row: rowDouble(func(...any) error { return cause })}
	_, err := subcategories.NewRepository(db).Create(context.Background(), 1, "name")
	if !errors.Is(err, cause) || strings.Contains(err.Error(), sensitive) {
		t.Fatal("cause technique non inspectable ou texte exposé")
	}
}
