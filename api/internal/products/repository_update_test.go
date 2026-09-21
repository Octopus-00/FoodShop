package products

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type updateRow func(...any) error

func (r updateRow) Scan(dest ...any) error { return r(dest...) }

type updateDBDouble struct {
	tx       pgx.Tx
	beginErr error
	ctx      context.Context
	begins   int
}

func (d *updateDBDouble) Begin(ctx context.Context) (pgx.Tx, error) {
	d.ctx, d.begins = ctx, d.begins+1
	return d.tx, d.beginErr
}
func (d *updateDBDouble) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return d.Begin(ctx)
}
func (*updateDBDouble) QueryRow(context.Context, string, ...any) pgx.Row {
	panic("QueryRow hors transaction")
}
func (*updateDBDouble) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("Query hors transaction")
}

type updateTxDouble struct {
	rows      []pgx.Row
	sql       []string
	args      [][]any
	contexts  []context.Context
	commitErr error
	commits   int
	rollbacks int
}

func (*updateTxDouble) Begin(context.Context) (pgx.Tx, error) { panic("transaction imbriquée") }
func (t *updateTxDouble) Commit(ctx context.Context) error {
	t.contexts, t.commits = append(t.contexts, ctx), t.commits+1
	return t.commitErr
}
func (t *updateTxDouble) Rollback(ctx context.Context) error {
	t.contexts, t.rollbacks = append(t.contexts, ctx), t.rollbacks+1
	return nil
}
func (*updateTxDouble) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	panic("CopyFrom inattendu")
}
func (*updateTxDouble) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults {
	panic("SendBatch inattendu")
}
func (*updateTxDouble) LargeObjects() pgx.LargeObjects { panic("LargeObjects inattendu") }
func (*updateTxDouble) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	panic("Prepare inattendu")
}
func (*updateTxDouble) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	panic("Exec inattendu")
}
func (*updateTxDouble) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("Query inattendu")
}
func (t *updateTxDouble) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	t.contexts, t.sql, t.args = append(t.contexts, ctx), append(t.sql, sql), append(t.args, args)
	row := t.rows[0]
	t.rows = t.rows[1:]
	return row
}
func (*updateTxDouble) Conn() *pgx.Conn { return nil }

func scalarUpdateRow(value any) pgx.Row {
	return updateRow(func(dest ...any) error {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(value))
		return nil
	})
}

func updateErrorRow(err error) pgx.Row { return updateRow(func(...any) error { return err }) }

func adminProductUpdateRow(product AdminProduct) pgx.Row {
	return updateRow(func(dest ...any) error {
		categoryName := product.CategoryName
		subcategoryName := product.SubcategoryName
		taxCategoryName := product.TaxCategoryName
		taxRate := product.TaxRate
		currentStock := product.CurrentStock
		values := []any{product.ID, product.Reference, product.Name, product.Detail,
			product.CategoryID, product.SubcategoryID, product.PriceCents, product.Unit,
			product.UnitQuantity, product.UnitContentValue, product.UnitContentUnit,
			product.WeightKg, product.Origin, product.ImagePath, product.TaxCategoryID,
			product.MinimumStock, product.Active, product.CreatedAt, product.UpdatedAt,
			&categoryName, &subcategoryName, &taxCategoryName,
			&taxRate, &currentStock}
		for i, value := range values {
			reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(value))
		}
		return nil
	})
}

func updateParamsForPrice(price int32) UpdateParams {
	return UpdateParams{Name: "Product", CategoryID: 2, SubcategoryID: 3,
		PriceCents: price, Unit: "PIECE", TaxCategoryID: 4, MinimumStock: "0", Active: true}
}

func productUpdatedTo(price int32) AdminProduct {
	return AdminProduct{Product: Product{ID: 1, Reference: "REF", Name: "Product",
		CategoryID: 2, SubcategoryID: 3, PriceCents: price, Unit: "PIECE",
		TaxCategoryID: 4, MinimumStock: "0", Active: true, CreatedAt: time.Unix(1, 0), UpdatedAt: time.Unix(2, 0)},
		CategoryName: "Category", SubcategoryName: "Subcategory", TaxCategoryName: "Tax", TaxRate: "8.20", CurrentStock: "0"}
}

func normalizedUpdateSQL(value string) string { return strings.Join(strings.Fields(value), " ") }

func TestRepositoryUpdatePromotionPriceRules(t *testing.T) {
	for _, tc := range []struct {
		name          string
		newPrice      int32
		promotionRow  pgx.Row
		want          error
		queries       int
		readPromotion bool
	}{
		{"no_promotion", 900, updateErrorRow(pgx.ErrNoRows), nil, 3, true},
		{"valid_1200", 1200, scalarUpdateRow(int32(800)), nil, 3, true},
		{"valid_900", 900, scalarUpdateRow(int32(800)), nil, 3, true},
		{"valid_801", 801, scalarUpdateRow(int32(800)), nil, 3, true},
		{"equal", 800, scalarUpdateRow(int32(800)), ErrProductPricePromotionConflict, 2, true},
		{"below", 700, scalarUpdateRow(int32(800)), ErrProductPricePromotionConflict, 2, true},
		{"same_price", 1000, nil, nil, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := []pgx.Row{scalarUpdateRow(int32(1000))}
			if tc.readPromotion {
				rows = append(rows, tc.promotionRow)
			}
			if tc.want == nil {
				rows = append(rows, adminProductUpdateRow(productUpdatedTo(tc.newPrice)))
			}
			tx := &updateTxDouble{rows: rows}
			db := &updateDBDouble{tx: tx}
			ctx := context.WithValue(context.Background(), struct{}{}, tc.name)
			got, err := NewRepository(db).Update(ctx, 1, updateParamsForPrice(tc.newPrice))
			if !errors.Is(err, tc.want) || len(tx.sql) != tc.queries || tx.rollbacks != 1 {
				t.Fatalf("Update incorrect: got=%+v err=%v queries=%d", got, err, len(tx.sql))
			}
			if tc.want == nil && (got.PriceCents != tc.newPrice || tx.commits != 1) {
				t.Fatal("Update valide non committé")
			}
			if tc.want != nil && tx.commits != 0 {
				t.Fatal("conflit committé")
			}
			if normalizedUpdateSQL(tx.sql[0]) != "SELECT price_cents FROM products WHERE id=$1 FOR UPDATE;" {
				t.Fatal("Product non verrouillé en premier")
			}
			if tc.readPromotion && normalizedUpdateSQL(tx.sql[1]) != "SELECT promotional_price_cents FROM product_promotions WHERE product_id=$1;" {
				t.Fatal("lecture Promotion incorrecte")
			}
			for _, seen := range tx.contexts {
				if seen != ctx {
					t.Fatal("contexte remplacé")
				}
			}
		})
	}
}

func TestRepositoryUpdateErrors(t *testing.T) {
	private := errors.New("PRIVATE_UPDATE_DB")
	trigger := &pgconn.PgError{Code: "23514", ConstraintName: "chk_product_promotion_below_product_price", Message: "PRIVATE_TRIGGER"}
	otherCheck := &pgconn.PgError{Code: "23514", ConstraintName: "chk_product_price", Message: "PRIVATE_CHECK"}
	for _, tc := range []struct {
		name       string
		beginErr   error
		rows       []pgx.Row
		commitErr  error
		want       error
		queries    int
		wantCommit int
	}{
		{"begin", private, nil, nil, private, 0, 0},
		{"product_absent", nil, []pgx.Row{updateErrorRow(pgx.ErrNoRows)}, nil, ErrProductNotFound, 1, 0},
		{"lock_technical", nil, []pgx.Row{updateErrorRow(private)}, nil, private, 1, 0},
		{"promotion_technical", nil, []pgx.Row{scalarUpdateRow(int32(1000)), updateErrorRow(private)}, nil, private, 2, 0},
		{"trigger_conflict", nil, []pgx.Row{scalarUpdateRow(int32(1000)), updateErrorRow(pgx.ErrNoRows), updateErrorRow(trigger)}, nil, ErrProductPricePromotionConflict, 3, 0},
		{"other_check", nil, []pgx.Row{scalarUpdateRow(int32(1000)), updateErrorRow(pgx.ErrNoRows), updateErrorRow(otherCheck)}, nil, otherCheck, 3, 0},
		{"commit", nil, []pgx.Row{scalarUpdateRow(int32(1000)), updateErrorRow(pgx.ErrNoRows), adminProductUpdateRow(productUpdatedTo(900))}, private, private, 3, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &updateTxDouble{rows: tc.rows, commitErr: tc.commitErr}
			db := &updateDBDouble{tx: tx, beginErr: tc.beginErr}
			got, err := NewRepository(db).Update(context.Background(), 1, updateParamsForPrice(900))
			if got != (AdminProduct{}) || !errors.Is(err, tc.want) || len(tx.sql) != tc.queries || tx.commits != tc.wantCommit {
				t.Fatalf("erreur Update incorrecte: got=%+v err=%v", got, err)
			}
			if strings.Contains(err.Error(), "PRIVATE_") {
				t.Fatal("détail technique exposé")
			}
		})
	}
}
