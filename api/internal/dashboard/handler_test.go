package dashboard

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type providerStub struct {
	result Dashboard
	err    error
}

func (stub providerStub) Get(context.Context) (Dashboard, error) { return stub.result, stub.err }

func TestHandlerPreservesBIGINTCountsAndIDsAsStrings(t *testing.T) {
	quantity := "0.000"
	result := Dashboard{Summary: Summary{math.MaxInt64, 2, 1, 3, 4}, RecentOrders: []RecentOrder{{ID: math.MaxInt64, OrderNumber: "FS-20260907-ABC123", CustomerDisplayName: "Client", CustomerType: "INDIVIDUAL", TotalTTCCents: "999999999999999", Status: "PENDING", CreatedAt: time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)}}, OrdersByStatus: []StatusCount{{"PENDING", math.MaxInt64}}, CriticalStock: []CriticalStockProduct{{ID: 9, Reference: "REF", Name: "Produit", Unit: "KG", Quantity: &quantity, MinimumStock: "1.000"}}}
	w := httptest.NewRecorder()
	NewHandler(providerStub{result: result}).Get(w, httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil))
	body := w.Body.String()
	for _, want := range []string{`"pending_orders":"9223372036854775807"`, `"id":"9223372036854775807"`, `"count":"9223372036854775807"`, `"quantity":"0.000"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response=%d %v", w.Code, w.Header())
	}
}

func TestHandlerReturnsGlobalSafeError(t *testing.T) {
	w := httptest.NewRecorder()
	NewHandler(providerStub{err: errors.New("SENSITIVE SQL")}).Get(w, httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil))
	if w.Code != 500 || strings.Contains(w.Body.String(), "SENSITIVE") {
		t.Fatalf("response=%d %s", w.Code, w.Body.String())
	}
}
