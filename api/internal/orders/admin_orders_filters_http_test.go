package orders

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAdminOrdersFiltersHTTPContract(t *testing.T) {
	var legacy AdminOrderFilter
	legacyHandler := NewHandler(nil, adminOrderListerFunc(func(_ context.Context, filter AdminOrderFilter) (AdminOrderPage, error) {
		legacy = filter
		return AdminOrderPage{Items: []AdminOrderSummary{}, Page: filter.Page, Limit: filter.Limit, Total: 0}, nil
	}))
	target := "/admin/orders?page=2&limit=10&status=PENDING&q=%20Client%20&customer_type=COMPANY&created_from=2026-03-29&created_to=2026-10-25"
	response := httptest.NewRecorder()
	legacyHandler.ListAdminOrders(response, httptest.NewRequest(http.MethodGet, target, nil))
	if response.Code != 200 || legacy.Page != 2 || legacy.Limit != 10 || legacy.Status == nil ||
		*legacy.Status != OrderStatusPending || legacy.Query != "Client" || legacy.CustomerType == nil ||
		*legacy.CustomerType != OrderCustomerTypeCompany || legacy.CreatedFrom != "2026-03-29" || legacy.CreatedTo != "2026-10-25" ||
		!strings.Contains(response.Body.String(), `"total":"0"`) {
		t.Fatalf("legacy status=%d filter=%+v body=%s", response.Code, legacy, response.Body.String())
	}

	cursorDouble := &adminOrderCursorListerDouble{page: AdminOrderCursorPage{
		Items: []AdminOrderSummary{{ID: 4, CreatedAt: time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC)}},
		Limit: 2, HasNext: true,
	}}
	cursorHandler := NewHandler(nil, cursorDouble)
	cursorTarget := "/admin/orders?mode=cursor&limit=2&status=PENDING&q=%20Client%20&customer_type=COMPANY&created_from=2026-03-29&created_to=2026-10-25"
	response = httptest.NewRecorder()
	cursorHandler.ListAdminOrders(response, httptest.NewRequest(http.MethodGet, cursorTarget, nil))
	if response.Code != 200 || cursorDouble.calls != 1 || cursorDouble.filter.CustomerType == nil ||
		*cursorDouble.filter.CustomerType != OrderCustomerTypeCompany || cursorDouble.filter.CreatedFrom != "2026-03-29" ||
		cursorDouble.filter.CreatedTo != "2026-10-25" || cursorDouble.filter.Query != "Client" || strings.Contains(response.Body.String(), `"total"`) {
		t.Fatalf("cursor status=%d filter=%+v body=%s", response.Code, cursorDouble.filter, response.Body.String())
	}
}

func TestAdminOrdersFiltersRejectInvalidHTTPBeforeRepository(t *testing.T) {
	for _, suffix := range []string{
		"customer_type=individual", "customer_type=company", "customer_type=%20COMPANY%20",
		"customer_type=INDIVIDUAL%2CCOMPANY", "customer_type=%27%20OR%201%3D1%20--",
		"customer_type=COMPANY%27--", "customer_type=UNION%20SELECT", "customer_type=COMPANY&customer_type=INDIVIDUAL",
		"created_from=", "created_to=", "created_from=2026-02-30", "created_from=2026-13-01",
		"created_from=2026-00-10", "created_from=2026-09-19T12%3A00%3A00Z",
		"created_from=%202026-09-19%20", "created_to=19.09.2026", "created_to=2026%2F09%2F19",
		"created_from=2026-09-20&created_to=2026-09-19", "created_from=2026-09-19&created_from=2026-09-20",
		"created_to=2026-09-19&created_to=2026-09-20", "created_from=%27%20OR%201%3D1%20--",
		"created_to=2026-09-19%27%3BDROP%20TABLE%20orders%3B--",
	} {
		for _, mode := range []string{"", "mode=cursor&"} {
			t.Run(mode+suffix, func(t *testing.T) {
				double := &adminOrderCursorListerDouble{}
				response := httptest.NewRecorder()
				NewHandler(nil, double).ListAdminOrders(response, httptest.NewRequest(http.MethodGet, "/admin/orders?"+mode+suffix, nil))
				if response.Code != 400 || double.calls != 0 || response.Header().Get("Cache-Control") != "no-store" ||
					strings.Contains(response.Body.String(), "SQLSTATE") {
					t.Fatalf("status=%d calls=%d body=%s", response.Code, double.calls, response.Body.String())
				}
			})
		}
	}
}

func TestAdminOrdersFilterCursorMismatchHTTP(t *testing.T) {
	company := OrderCustomerTypeCompany
	position := AdminOrderCursorPosition{CreatedAt: time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC), ID: 42}
	filter := AdminOrderCursorFilter{CustomerType: &company, CreatedFrom: "2026-09-01", CreatedTo: "2026-09-19", Query: "Client"}
	cursor, err := encodeAdminOrderCursor(position, AdminOrderCursorNext, filter)
	if err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{
		"customer_type=INDIVIDUAL&created_from=2026-09-01&created_to=2026-09-19&q=Client",
		"created_from=2026-09-01&created_to=2026-09-19&q=Client",
		"customer_type=COMPANY&created_from=2026-09-02&created_to=2026-09-19&q=Client",
		"customer_type=COMPANY&created_from=2026-09-01&created_to=2026-09-20&q=Client",
		"customer_type=COMPANY&q=Client",
	} {
		double := &adminOrderCursorListerDouble{}
		response := httptest.NewRecorder()
		NewHandler(nil, double).ListAdminOrders(response, httptest.NewRequest(http.MethodGet,
			"/admin/orders?mode=cursor&cursor="+url.QueryEscape(cursor)+"&"+suffix, nil))
		if response.Code != 400 || double.calls != 0 || strings.Contains(response.Body.String(), "SQLSTATE") {
			t.Fatalf("suffix=%s status=%d calls=%d body=%s", suffix, response.Code, double.calls, response.Body.String())
		}
	}
}
