package stock

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type readerFunc func(context.Context, Query) (Page, error)

func (f readerFunc) List(ctx context.Context, q Query) (Page, error) { return f(ctx, q) }
func TestHandlerQueryAndExactJSON(t *testing.T) {
	quantity := "0.000"
	handler := NewHandler(readerFunc(func(_ context.Context, q Query) (Page, error) {
		if q.Page != 2 || q.Limit != 40 || q.Search != `50%_\` || !q.CriticalOnly {
			t.Fatalf("query=%+v", q)
		}
		return Page{Items: []Item{{ProductID: math.MaxInt64, Reference: "REF", Name: "Nom", Unit: "KG", Quantity: &quantity, MinimumStock: "1.000", Critical: true}, {ProductID: 2, Reference: "NONE", Name: "Absent", Unit: "PIECE", Quantity: nil, MinimumStock: "0.000", Critical: true}}, Page: 2, Limit: 40, Total: math.MaxInt64}, nil
	}))
	w := httptest.NewRecorder()
	handler.List(w, httptest.NewRequest(http.MethodGet, `/admin/stock?page=2&limit=40&critical=true&q=50%25_%5C`, nil))
	body := w.Body.String()
	for _, want := range []string{`"product_id":"9223372036854775807"`, `"quantity":"0.000"`, `"quantity":null`, `"total":"9223372036854775807"`, `"critical":true`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cache")
	}
}
func TestHandlerRejectsInvalidQueriesAndHidesErrors(t *testing.T) {
	for _, target := range []string{"/admin/stock?page=01", "/admin/stock?limit=101", "/admin/stock?critical=false", "/admin/stock?q=", "/admin/stock?x=1", "/admin/stock?page=1&page=2"} {
		w := httptest.NewRecorder()
		NewHandler(readerFunc(func(context.Context, Query) (Page, error) { t.Fatal("called"); return Page{}, nil })).List(w, httptest.NewRequest(http.MethodGet, target, nil))
		if w.Code != 400 {
			t.Fatalf("%s=%d", target, w.Code)
		}
	}
	w := httptest.NewRecorder()
	NewHandler(readerFunc(func(context.Context, Query) (Page, error) { return Page{}, errors.New("SENSITIVE SQL") })).List(w, httptest.NewRequest(http.MethodGet, "/admin/stock", nil))
	if w.Code != 500 || strings.Contains(w.Body.String(), "SENSITIVE") {
		t.Fatalf("response=%d %s", w.Code, w.Body.String())
	}
}
func TestEscapeLikeLiteral(t *testing.T) {
	for input, want := range map[string]string{
		`50%_\`:                   `50\%\_\\`,
		`' OR 1=1 --`:             `' OR 1=1 --`,
		`UNION SELECT`:            `UNION SELECT`,
		`Robert'); SELECT 1;--`:   `Robert'); SELECT 1;--`,
		`é ç İ 東京 '; SELECT 1;--`: `é ç İ 東京 '; SELECT 1;--`,
	} {
		if got := escapeLike(input); got != want {
			t.Fatalf("escapeLike(%q)=%q, want %q", input, got, want)
		}
	}
}
