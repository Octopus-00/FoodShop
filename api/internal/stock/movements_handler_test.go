package stock

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type movementReaderFunc func(context.Context, MovementQuery) (MovementPage, error)

func (function movementReaderFunc) ListMovements(ctx context.Context, query MovementQuery) (MovementPage, error) {
	return function(ctx, query)
}

func TestMovementHandlerExactJSONAndQuery(t *testing.T) {
	productID, actorID, itemID := int64(2), int64(3), int64(4)
	reason, actorName, actorEmail := "Inventaire", "Admin Test", "admin@example.invalid"
	handler := NewHandler(nil).WithMovementReader(movementReaderFunc(func(_ context.Context, query MovementQuery) (MovementPage, error) {
		if query.Page != 2 || query.Limit != 40 || query.Type != MovementSale || query.ProductID == nil || *query.ProductID != 2 || query.Search != `50%_\` {
			t.Fatalf("query=%+v", query)
		}
		return MovementPage{Items: []Movement{{ID: math.MaxInt64, ProductID: &productID, ProductReference: "SNAP", ProductName: "Snapshot", MovementType: MovementSale, Quantity: "2.000", QuantityBefore: "10.000", QuantityAfter: "8.000", Reason: &reason, CreatedBy: &actorID, ActorName: &actorName, ActorEmail: &actorEmail, CreatedAt: time.Date(2026, 9, 7, 10, 0, 0, 0, time.FixedZone("local", 3600)), OrderItemID: &itemID, Order: &MovementOrder{ID: math.MaxInt64, OrderNumber: "FS-TEST"}}}, Page: 2, Limit: 40, Total: math.MaxInt64}, nil
	}))
	w := httptest.NewRecorder()
	handler.ListMovements(w, httptest.NewRequest(http.MethodGet, `/admin/stock/movements?page=2&limit=40&type=SALE&product_id=2&q=50%25_%5C`, nil))
	body := w.Body.String()
	for _, expected := range []string{`"id":"9223372036854775807"`, `"product_id":"2"`, `"quantity":"2.000"`, `"quantity_before":"10.000"`, `"quantity_after":"8.000"`, `"created_by":"3"`, `"order_item_id":"4"`, `"order":{"id":"9223372036854775807","order_number":"FS-TEST"}`, `"page":2`, `"limit":40`, `"total":"9223372036854775807"`, `"created_at":"2026-09-07T09:00:00Z"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %s in %s", expected, body)
		}
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cache")
	}
}

func TestMovementHandlerRejectsInvalidQuery(t *testing.T) {
	for _, target := range []string{"?type=UNKNOWN", "?product_id=01", "?limit=101", "?q=", "?x=1", "?page=1&page=2"} {
		w := httptest.NewRecorder()
		NewHandler(nil).WithMovementReader(movementReaderFunc(func(context.Context, MovementQuery) (MovementPage, error) {
			t.Fatal("called")
			return MovementPage{}, nil
		})).ListMovements(w, httptest.NewRequest(http.MethodGet, "/admin/stock/movements"+target, nil))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("target=%s status=%d", target, w.Code)
		}
	}
}

func TestMovementHandlerAcceptsReplacementFilter(t *testing.T) {
	handler := NewHandler(nil).WithMovementReader(movementReaderFunc(func(_ context.Context, query MovementQuery) (MovementPage, error) {
		if query.Type != MovementReplacement {
			t.Fatalf("type=%q", query.Type)
		}
		return MovementPage{Items: []Movement{}, Page: query.Page, Limit: query.Limit}, nil
	}))
	w := httptest.NewRecorder()
	handler.ListMovements(w, httptest.NewRequest(http.MethodGet, "/admin/stock/movements?type=REPLACEMENT", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}
