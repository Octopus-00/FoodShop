package orders

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type adminOrderCursorListerDouble struct {
	filter AdminOrderCursorFilter
	calls  int
	page   AdminOrderCursorPage
	err    error
}

func (*adminOrderCursorListerDouble) ListAdminOrders(context.Context, AdminOrderFilter) (AdminOrderPage, error) {
	panic("legacy list must not be called")
}

func (double *adminOrderCursorListerDouble) ListAdminOrdersCursor(_ context.Context, filter AdminOrderCursorFilter) (AdminOrderCursorPage, error) {
	double.filter, double.calls = filter, double.calls+1
	return double.page, double.err
}

func TestAdminOrdersCursorHTTPContract(t *testing.T) {
	now := time.Date(2026, 9, 19, 10, 0, 0, 0, time.UTC)
	double := &adminOrderCursorListerDouble{page: AdminOrderCursorPage{
		Items: []AdminOrderSummary{{ID: 4, OrderNumber: "FS-20260919-ABC123", CreatedAt: now}},
		Limit: 2, HasNext: true,
	}}
	response := httptest.NewRecorder()
	NewHandler(nil, double).ListAdminOrders(response, httptest.NewRequest(http.MethodGet,
		"/admin/orders?mode=cursor&limit=2&status=PENDING&q=%20%20Client%20%20", nil))
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || double.calls != 1 ||
		double.filter.Query != "Client" || double.filter.Status == nil || *double.filter.Status != OrderStatusPending ||
		double.filter.Anchor != nil || double.filter.Direction != AdminOrderCursorNext {
		t.Fatalf("response=%d filter=%+v body=%s", response.Code, double.filter, response.Body.String())
	}
	var result struct {
		Items          []map[string]any `json:"items"`
		Limit          int              `json:"limit"`
		NextCursor     *string          `json:"next_cursor"`
		PreviousCursor *string          `json:"previous_cursor"`
		HasNext        bool             `json:"has_next"`
		HasPrevious    bool             `json:"has_previous"`
		Total          *string          `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.NextCursor == nil || result.PreviousCursor != nil ||
		!result.HasNext || result.HasPrevious || result.Total != nil || result.Limit != 2 || len(result.Items) != 1 {
		t.Fatalf("cursor response=%+v err=%v", result, err)
	}
	position, direction, err := decodeAdminOrderCursor(*result.NextCursor, double.filter.Status, double.filter.Query)
	if err != nil || position.ID != 4 || direction != AdminOrderCursorNext {
		t.Fatalf("next cursor=%+v/%s err=%v", position, direction, err)
	}
	double.page = AdminOrderCursorPage{Items: []AdminOrderSummary{{ID: 3, CreatedAt: now}}, Limit: 2, HasPrevious: true}
	response = httptest.NewRecorder()
	NewHandler(nil, double).ListAdminOrders(response, httptest.NewRequest(http.MethodGet,
		"/admin/orders?mode=cursor&limit=2&status=PENDING&q=Client&cursor="+url.QueryEscape(*result.NextCursor), nil))
	if response.Code != 200 || double.filter.Anchor == nil || double.filter.Anchor.ID != 4 {
		t.Fatalf("second=%d filter=%+v", response.Code, double.filter)
	}
	var back struct {
		PreviousCursor *string `json:"previous_cursor"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &back); err != nil || back.PreviousCursor == nil {
		t.Fatalf("previous response=%s err=%v", response.Body.String(), err)
	}
	_, direction, err = decodeAdminOrderCursor(*back.PreviousCursor, double.filter.Status, double.filter.Query)
	if err != nil || direction != AdminOrderCursorPrevious {
		t.Fatalf("previous direction=%s err=%v", direction, err)
	}
}

func TestAdminOrdersCursorQueryValidationHTTP(t *testing.T) {
	status := OrderStatusPending
	cursor, err := encodeAdminOrderCursor(AdminOrderCursorPosition{
		CreatedAt: time.Date(2026, 9, 19, 10, 0, 0, 0, time.UTC), ID: 4,
	}, AdminOrderCursorNext, &status, "Client")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/admin/orders?mode=cursor&page=1", "/admin/orders?cursor=" + cursor,
		"/admin/orders?mode=cursor&cursor=", "/admin/orders?mode=cursor&cursor=%25%25",
		"/admin/orders?mode=cursor&limit=101", "/admin/orders?mode=cursor&q=a",
		"/admin/orders?mode=cursor&q=a%00b", "/admin/orders?mode=cursor&status=UNKNOWN",
		"/admin/orders?mode=cursor&cursor=" + cursor + "&status=DELIVERED&q=Client",
		"/admin/orders?mode=cursor&cursor=" + cursor + "&status=PENDING&q=Other",
		"/admin/orders?mode=cursor&cursor=" + strings.Repeat("a", adminOrderCursorMaxLength+1),
	} {
		t.Run(target, func(t *testing.T) {
			double := &adminOrderCursorListerDouble{}
			response := httptest.NewRecorder()
			NewHandler(nil, double).ListAdminOrders(response, httptest.NewRequest(http.MethodGet, target, nil))
			if response.Code != 400 || double.calls != 0 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, double.calls, response.Body.String())
			}
		})
	}
}

func TestAdminOrdersCursorHidesRepositoryErrors(t *testing.T) {
	double := &adminOrderCursorListerDouble{err: errors.New("sensitive SQLSTATE and DSN")}
	response := httptest.NewRecorder()
	NewHandler(nil, double).ListAdminOrders(response, httptest.NewRequest(http.MethodGet, "/admin/orders?mode=cursor", nil))
	if response.Code != 500 || double.calls != 1 || response.Header().Get("Cache-Control") != "no-store" ||
		strings.Contains(response.Body.String(), "SQLSTATE") || strings.Contains(response.Body.String(), "DSN") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
