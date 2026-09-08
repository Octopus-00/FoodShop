package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type clientOrderReaderDouble struct {
	listIdentity orders.ClientOrderIdentity
	getIdentity  orders.ClientOrderIdentity
	getID        int64
	listErr      error
	detailErr    error
}

func (reader *clientOrderReaderDouble) List(_ context.Context, identity orders.ClientOrderIdentity, filter orders.ClientOrderFilter) (orders.ClientOrderPage, error) {
	reader.listIdentity = identity
	return orders.ClientOrderPage{Items: []orders.ClientOrderSummary{}, Page: filter.Page, Limit: filter.Limit}, reader.listErr
}

func TestClientOrdersRoutesRejectInvalidInputsAndHideFailures(t *testing.T) {
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: "USER", CustomerType: "INDIVIDUAL"}}
	for _, target := range []string{"/orders?unknown=1", "/orders?page=01", "/orders?limit=101", "/orders/01", "/orders/0", "/orders/-1", "/orders/abc", "/orders/9223372036854775808"} {
		response := httptest.NewRecorder()
		clientOrdersRouter(&clientOrderReaderDouble{}, validator).ServeHTTP(response, clientOrdersRequest(target, true))
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"invalid_request"`) || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}

	for _, reader := range []*clientOrderReaderDouble{{listErr: context.DeadlineExceeded}, {detailErr: context.DeadlineExceeded}} {
		target := "/orders"
		if reader.detailErr != nil {
			target = "/orders/42"
		}
		response := httptest.NewRecorder()
		clientOrdersRouter(reader, validator).ServeHTTP(response, clientOrdersRequest(target, true))
		if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), `"code":"internal_error"`) || strings.Contains(response.Body.String(), "deadline") {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
		if response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("headers=%v", response.Header())
		}
	}
}
func (reader *clientOrderReaderDouble) Get(_ context.Context, identity orders.ClientOrderIdentity, id int64) (orders.ClientOrderDetail, error) {
	reader.getIdentity, reader.getID = identity, id
	return orders.ClientOrderDetail{}, reader.detailErr
}

func clientOrdersRouter(reader orders.ClientOrderReader, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	handler := orders.NewHandler(nil).WithClientOrders(reader)
	return NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
		subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), handler,
		auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config))
}

func clientOrdersRequest(target string, cookie bool) *http.Request {
	request := httptest.NewRequest(http.MethodGet, target, nil)
	if cookie {
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	}
	return request
}

func TestClientOrdersRoutesAuthenticateAndForwardIdentity(t *testing.T) {
	reader := &clientOrderReaderDouble{detailErr: orders.ErrOrderNotFound}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 9007199254740993, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}}
	router := clientOrdersRouter(reader, validator)

	list := httptest.NewRecorder()
	router.ServeHTTP(list, clientOrdersRequest("/orders?page=1&limit=40", true))
	if list.Code != 200 || reader.listIdentity.UserID != 9007199254740993 || list.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list=%d identity=%+v", list.Code, reader.listIdentity)
	}

	detail := httptest.NewRecorder()
	router.ServeHTTP(detail, clientOrdersRequest("/orders/9223372036854775807", true))
	if detail.Code != 404 || reader.getID != 9223372036854775807 || !strings.Contains(detail.Body.String(), `"code":"not_found"`) {
		t.Fatalf("detail=%d %s", detail.Code, detail.Body.String())
	}

	anonymous := httptest.NewRecorder()
	router.ServeHTTP(anonymous, clientOrdersRequest("/orders", false))
	if anonymous.Code != 401 {
		t.Fatalf("anonymous=%d", anonymous.Code)
	}
}

func TestClientOrdersAdminIsRefusedByService(t *testing.T) {
	service := orders.NewClientOrderService(nil)
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: "ADMIN", CustomerType: "INDIVIDUAL"}}
	response := httptest.NewRecorder()
	clientOrdersRouter(service, validator).ServeHTTP(response, clientOrdersRequest("/orders", true))
	if response.Code != 403 || !strings.Contains(response.Body.String(), `"code":"forbidden"`) {
		t.Fatalf("response=%d %s", response.Code, response.Body.String())
	}
}
