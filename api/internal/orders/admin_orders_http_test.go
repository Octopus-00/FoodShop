package orders

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type adminOrderListerFunc func(context.Context, AdminOrderFilter) (AdminOrderPage, error)

func (function adminOrderListerFunc) ListAdminOrders(ctx context.Context, filter AdminOrderFilter) (AdminOrderPage, error) {
	return function(ctx, filter)
}

func TestListAdminOrdersHTTPContract(t *testing.T) {
	total, err := parsePersistedCents("999999999999999999999")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 7, 10, 11, 12, 0, time.UTC)
	company := "Entreprise Test"
	handler := NewHandler(nil, adminOrderListerFunc(func(_ context.Context, filter AdminOrderFilter) (AdminOrderPage, error) {
		if filter.Page != 2 || filter.Limit != 40 || filter.Status == nil || *filter.Status != OrderStatusPending {
			t.Fatalf("filter=%+v", filter)
		}
		return AdminOrderPage{Items: []AdminOrderSummary{{ID: 9007199254740993, OrderNumber: "FS-20260907-ABC123", CustomerType: "COMPANY", CustomerDisplayName: company, CompanyName: &company, Status: OrderStatusPending, PaymentMode: PaymentModeInvoice, PaymentStatus: PaymentStatusPending, TotalTTC: total, CreatedAt: now, PlannedDeliveryDate: now}}, Page: 2, Limit: 40, Total: 9007199254740993}, nil
	}))
	response := httptest.NewRecorder()
	handler.ListAdminOrders(response, httptest.NewRequest(http.MethodGet, "/admin/orders?page=2&limit=40&status=PENDING", nil))
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status/headers=%d/%v", response.Code, response.Header())
	}
	var body struct {
		Items []map[string]any `json:"items"`
		Total string           `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != "9007199254740993" || body.Items[0]["id"] != "9007199254740993" || body.Items[0]["total_ttc_cents"] != "999999999999999999999" {
		t.Fatalf("body=%s", response.Body.String())
	}
}

func TestListAdminOrdersRejectsInvalidQueryAndHidesFailures(t *testing.T) {
	tests := []struct {
		name, target string
		lister       AdminOrderLister
		status       int
	}{
		{"unknown", "/admin/orders?sort=id", adminOrderListerFunc(func(context.Context, AdminOrderFilter) (AdminOrderPage, error) {
			t.Fatal("called")
			return AdminOrderPage{}, nil
		}), 400},
		{"invalid status", "/admin/orders?status=UNKNOWN", adminOrderListerFunc(func(context.Context, AdminOrderFilter) (AdminOrderPage, error) {
			t.Fatal("called")
			return AdminOrderPage{}, nil
		}), 400},
		{"repository", "/admin/orders", adminOrderListerFunc(func(context.Context, AdminOrderFilter) (AdminOrderPage, error) {
			return AdminOrderPage{}, errors.New("SENSITIVE SQL")
		}), 500},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			NewHandler(nil, test.lister).ListAdminOrders(response, httptest.NewRequest(http.MethodGet, test.target, nil))
			if response.Code != test.status || test.name == "repository" && contains(response.Body.String(), "SENSITIVE") {
				t.Fatalf("response=%d %s", response.Code, response.Body.String())
			}
		})
	}
}

func contains(value, fragment string) bool {
	for i := 0; i+len(fragment) <= len(value); i++ {
		if value[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}
