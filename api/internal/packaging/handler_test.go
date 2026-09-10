package packaging

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type listerStub struct {
	items []Type
	err   error
}

func (stub listerStub) ListActive(context.Context) ([]Type, error) { return stub.items, stub.err }

func TestHandlerListsActiveTypesWithExactIDs(t *testing.T) {
	handler := NewHandler(listerStub{items: []Type{{ID: math.MaxInt64, Name: "Palox", UnitValueCents: 8000, Active: true, SortOrder: 4}}})
	response := httptest.NewRecorder()
	handler.ListActive(response, httptest.NewRequest(http.MethodGet, "/admin/packaging-types", nil))
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), `"id":"9223372036854775807"`) || !strings.Contains(response.Body.String(), `"unit_value_cents":8000`) {
		t.Fatalf("response=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
}

func TestHandlerHidesRepositoryErrors(t *testing.T) {
	response := httptest.NewRecorder()
	NewHandler(listerStub{err: errors.New("SENSITIVE SQL")}).ListActive(response, httptest.NewRequest(http.MethodGet, "/admin/packaging-types", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "SENSITIVE") {
		t.Fatalf("response=%d body=%s", response.Code, response.Body.String())
	}
}
