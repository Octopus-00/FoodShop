package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type cartProjectionDB struct {
	rows  [][]any
	query string
	args  []any
}

func (*cartProjectionDB) QueryRow(context.Context, string, ...any) pgx.Row {
	panic("unexpected QueryRow")
}

func (db *cartProjectionDB) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	db.query = query
	db.args = append([]any(nil), args...)
	projectionCount, err := cartProjectionColumnCount(query)
	if err != nil {
		return nil, err
	}
	if projectionCount != 24 {
		return nil, fmt.Errorf("cart projection columns=%d, want 24", projectionCount)
	}
	stockIndex := strings.Index(query, "COALESCE(st.quantity >= requested.quantity, FALSE)")
	imageIndex := strings.Index(query, "p.image_path IS NOT NULL")
	promotionIndex := strings.Index(query, "promotion.id")
	if stockIndex < 0 || imageIndex <= stockIndex || promotionIndex <= imageIndex {
		return nil, fmt.Errorf("cart image projection is missing or out of order")
	}
	return &cartProjectionRows{rows: db.rows, current: -1}, nil
}

func cartProjectionColumnCount(query string) (int, error) {
	const selectPrefix = "SELECT\n"
	start := strings.Index(query, selectPrefix)
	end := strings.Index(query, "\nFROM requested")
	if start < 0 || end <= start {
		return 0, fmt.Errorf("cart SELECT projection not found")
	}
	projection := query[start+len(selectPrefix) : end]
	depth := 0
	count := 1
	for _, character := range projection {
		switch character {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return 0, fmt.Errorf("unbalanced cart SELECT projection")
			}
		case ',':
			if depth == 0 {
				count++
			}
		}
	}
	if depth != 0 {
		return 0, fmt.Errorf("unbalanced cart SELECT projection")
	}
	return count, nil
}

type cartProjectionRows struct {
	rows    [][]any
	current int
	err     error
}

func (rows *cartProjectionRows) Close()                        {}
func (rows *cartProjectionRows) Err() error                    { return rows.err }
func (rows *cartProjectionRows) CommandTag() pgconn.CommandTag { return pgconn.CommandTag{} }
func (rows *cartProjectionRows) FieldDescriptions() []pgconn.FieldDescription {
	if len(rows.rows) == 0 {
		return nil
	}
	return make([]pgconn.FieldDescription, len(rows.rows[0]))
}
func (rows *cartProjectionRows) Next() bool {
	if rows.current+1 >= len(rows.rows) {
		return false
	}
	rows.current++
	return true
}
func (rows *cartProjectionRows) Scan(destinations ...any) error {
	if rows.current < 0 || rows.current >= len(rows.rows) {
		return fmt.Errorf("Scan called without a current row")
	}
	values := rows.rows[rows.current]
	if len(destinations) != len(values) {
		return fmt.Errorf("number of field descriptions must equal number of destinations, got %d and %d", len(values), len(destinations))
	}
	for index := range values {
		if err := assignCartProjectionValue(destinations[index], values[index]); err != nil {
			return fmt.Errorf("scan column %d: %w", index, err)
		}
	}
	return nil
}
func (rows *cartProjectionRows) Values() ([]any, error) {
	if rows.current < 0 || rows.current >= len(rows.rows) {
		return nil, fmt.Errorf("Values called without a current row")
	}
	return append([]any(nil), rows.rows[rows.current]...), nil
}
func (*cartProjectionRows) RawValues() [][]byte { return nil }
func (*cartProjectionRows) Conn() *pgx.Conn     { return nil }

func assignCartProjectionValue(destination, source any) error {
	target := reflect.ValueOf(destination)
	if target.Kind() != reflect.Pointer || target.IsNil() {
		return fmt.Errorf("destination must be a non-nil pointer")
	}
	target = target.Elem()
	if source == nil {
		target.SetZero()
		return nil
	}
	value := reflect.ValueOf(source)
	if value.Type().AssignableTo(target.Type()) {
		target.Set(value)
		return nil
	}
	if target.Kind() == reflect.Pointer && value.Type().AssignableTo(target.Type().Elem()) {
		pointer := reflect.New(target.Type().Elem())
		pointer.Elem().Set(value)
		target.Set(pointer)
		return nil
	}
	return fmt.Errorf("cannot assign %T to %T", source, destination)
}

func TestFindCartProductsScansImagePresenceAndPromotionColumns(t *testing.T) {
	now := time.Date(2026, 9, 19, 8, 0, 0, 0, time.UTC)
	db := &cartProjectionDB{rows: [][]any{
		cartProjectionRow(49411, true, true, nil, now),
		cartProjectionRow(49412, true, false, &cartProjectionPromotion{id: 9, price: 300, minimum: 10}, now),
	}}
	quantity, err := orders.ParseQuantity("10")
	if err != nil {
		t.Fatal(err)
	}

	products, err := NewRepository(db).FindCartProducts(context.Background(), catalogaudience.Individual, []CartValidationItem{
		{ProductID: 49411, Quantity: quantity},
		{ProductID: 49412, Quantity: quantity},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 2 {
		t.Fatalf("products=%+v", products)
	}
	if !products[0].HasPositiveStock || !products[0].HasImage || products[0].Promotion != nil {
		t.Fatalf("image product=%+v", products[0])
	}
	if !products[1].HasPositiveStock || products[1].HasImage || products[1].Promotion == nil ||
		products[1].Promotion.ID != 9 || products[1].Promotion.PromotionalPriceCents != 300 ||
		products[1].Promotion.MinimumQuantity == nil || *products[1].Promotion.MinimumQuantity != 10 {
		t.Fatalf("promoted product=%+v", products[1])
	}
	if products[0].PriceCents != 355 || products[1].PriceCents != 355 {
		t.Fatalf("prices=%d/%d", products[0].PriceCents, products[1].PriceCents)
	}
}

func TestCartValidationHandlerUsesRepositoryProjectionForPieceQuantity(t *testing.T) {
	for _, test := range []struct {
		name     string
		hasImage bool
	}{
		{name: "with image", hasImage: true},
		{name: "without image", hasImage: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			now := time.Date(2026, 9, 19, 8, 0, 0, 0, time.UTC)
			db := &cartProjectionDB{rows: [][]any{cartProjectionRow(49411, true, test.hasImage, nil, now)}}
			request := catalogTestRequest(http.MethodPost, "/catalog/cart/validate", strings.NewReader(
				`{"items":[{"product_id":"49411","quantity":"10"}]}`,
			))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()

			NewHandler(NewService(NewRepository(db), func() time.Time { return now }), nil).ValidateCart(response, request)

			if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "internal_error") {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			var body cartValidationResponseDTO
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if len(body.Items) != 1 || len(body.UnavailableProductIDs) != 0 {
				t.Fatalf("body=%+v", body)
			}
			product := body.Items[0]
			if product.ID != "49411" || product.Reference != "RIZ001" || product.Name != "ALEVA PAPRIKA FORT 150G" ||
				product.Unit != "PIECE" || product.Price.NormalNetCents != 355 || product.Price.EffectiveNetCents != 355 ||
				product.Price.IsPromotional || !product.Available || product.HasImage != test.hasImage {
				t.Fatalf("product=%+v", product)
			}

			quantity, _ := orders.ParseQuantity("10")
			price, _ := orders.NewUnitPriceCents(355)
			exact, err := orders.ExactPackageV2LineAmount(quantity, "PIECE", nil, price)
			if err != nil || exact.PostgreSQLString() != "3550.000" {
				t.Fatalf("line exact=%s error=%v", exact.PostgreSQLString(), err)
			}
			rounded, err := orders.RoundToCents(exact)
			if err != nil || rounded.PostgreSQLString() != "3550" {
				t.Fatalf("line cents=%s error=%v", rounded.PostgreSQLString(), err)
			}
		})
	}
}

type cartProjectionPromotion struct {
	id      int64
	price   int32
	minimum int32
}

func cartProjectionRow(id int64, stock, hasImage bool, promotion *cartProjectionPromotion, now time.Time) []any {
	row := []any{
		id, "RIZ001", "ALEVA PAPRIKA FORT 150G", "Paprika fort - 150 g",
		int64(14096), int64(14528), int32(355), "PIECE", "1.000", nil, nil,
		"0.150", nil, "2.60", stock, hasImage,
		nil, nil, nil, nil, nil, nil, nil, nil,
	}
	if promotion != nil {
		row[16] = promotion.id
		row[17] = promotion.price
		row[18] = promotion.minimum
		row[21] = true
		row[22] = now
		row[23] = now
	}
	return row
}
