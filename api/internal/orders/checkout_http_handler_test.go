package orders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
)

type checkoutProcessorSpy struct {
	calls    int
	ctx      context.Context
	identity CheckoutIdentity
	request  CheckoutRequest
	detail   OrderDetail
	err      error
}

func (spy *checkoutProcessorSpy) Checkout(ctx context.Context, identity CheckoutIdentity, request CheckoutRequest) (OrderDetail, error) {
	spy.calls++
	spy.ctx = ctx
	spy.identity = identity
	spy.request = request
	return spy.detail, spy.err
}

type checkoutIdentityValidator struct {
	identity sessions.Identity
}

func (validator checkoutIdentityValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return validator.identity, nil
}

func TestCheckoutHandlerIndividualSuccess(t *testing.T) {
	detail := checkoutHandlerDetail(t)
	spy := &checkoutProcessorSpy{detail: detail}
	identity := sessions.Identity{UserID: 11, Email: "ignored@example.test", Role: "USER", CustomerType: "INDIVIDUAL"}
	request := checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"70","quantity":"1.500"}]}`, "exact-key")
	recorder, handlerContext := serveAuthenticatedCheckout(t, spy, identity, request)

	if spy.calls != 1 {
		t.Fatalf("service calls = %d", spy.calls)
	}
	if spy.ctx != handlerContext {
		t.Fatal("service did not receive the handler request context")
	}
	if spy.identity != (CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}) {
		t.Fatalf("identity = %#v", spy.identity)
	}
	if spy.request.IdempotencyKey != "exact-key" || spy.request.CompanyID != nil ||
		len(spy.request.Items) != 1 || spy.request.Items[0] != (CheckoutItemRequest{ProductID: 70, Quantity: "1.500"}) {
		t.Fatalf("request = %#v", spy.request)
	}
	assertCheckoutSuccess(t, recorder)

	var response checkoutResponseDTO
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("response JSON: %v", err)
	}
	if response.Order.ID != "42" || response.Order.Totals.TotalHTExactCents != "298.500" ||
		response.Items[0].Quantity != "1.500" || response.Items[0].UnitPriceCents != 199 ||
		response.Items[0].VATRate != "8.10" {
		t.Fatalf("response = %#v", response)
	}
}

func TestCheckoutHandlerPreservesRequestStringsForService(t *testing.T) {
	spy := &checkoutProcessorSpy{err: ErrInvalidIdempotencyKey}
	request := checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"70","quantity":"1.500"}]}`, " key with spaces ")
	recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 11}, request)

	if spy.calls != 1 || spy.request.IdempotencyKey != " key with spaces " || spy.request.Items[0].Quantity != "1.500" {
		t.Fatalf("request changed before service: %#v", spy.request)
	}
	assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
}

func TestCheckoutHandlerEmployeePassesCompanyWithoutAuthorization(t *testing.T) {
	spy := &checkoutProcessorSpy{detail: checkoutHandlerDetail(t)}
	identity := sessions.Identity{UserID: 30, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}
	request := checkoutHandlerRequest(t, context.Background(), `{"company_id":"50","items":[{"product_id":"70","quantity":"1.000"}]}`, "employee-key")
	recorder, _ := serveAuthenticatedCheckout(t, spy, identity, request)

	if spy.calls != 1 || spy.request.CompanyID == nil || *spy.request.CompanyID != 50 {
		t.Fatalf("calls = %d, request = %#v", spy.calls, spy.request)
	}
	if spy.identity.Role != "EMPLOYEE" {
		t.Fatalf("identity = %#v", spy.identity)
	}
	assertCheckoutSuccess(t, recorder)
}

func TestCheckoutHandlerReplayIsOrdinarySuccess(t *testing.T) {
	spy := &checkoutProcessorSpy{detail: checkoutHandlerDetail(t)}
	request := checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"70","quantity":"1"}]}`, "replay-key")
	recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, request)

	assertCheckoutSuccess(t, recorder)
	if recorder.Header().Get("Location") != "" || spy.calls != 1 {
		t.Fatalf("unexpected replay distinction: headers = %#v, calls = %d", recorder.Header(), spy.calls)
	}
}

func TestCheckoutHandlerRejectsMissingIdentity(t *testing.T) {
	spy := &checkoutProcessorSpy{}
	request := checkoutHandlerRequest(t, context.Background(), `{}`, "key")
	recorder := httptest.NewRecorder()
	NewHandler(spy).Checkout(recorder, request)

	assertCheckoutErrorResponse(t, recorder, http.StatusInternalServerError, "internal_error")
	if spy.calls != 0 {
		t.Fatalf("service calls = %d", spy.calls)
	}
}

func TestCheckoutHandlerRejectsInvalidProtocolBeforeService(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		contentType string
		headers     []string
		status      int
		code        string
	}{
		{name: "missing_key", body: `{}`, contentType: "application/json", status: 400, code: "invalid_request"},
		{name: "duplicate_key", body: `{}`, contentType: "application/json", headers: []string{"one", "two"}, status: 400, code: "invalid_request"},
		{name: "content_type", body: `{}`, contentType: "text/plain", headers: []string{"key"}, status: 415, code: "unsupported_media_type"},
		{name: "malformed", body: `{`, contentType: "application/json", headers: []string{"key"}, status: 400, code: "invalid_request"},
		{name: "unknown", body: `{"unknown":true}`, contentType: "application/json", headers: []string{"key"}, status: 400, code: "invalid_request"},
		{name: "numeric_quantity", body: `{"items":[{"product_id":"1","quantity":1.5}]}`, contentType: "application/json", headers: []string{"key"}, status: 400, code: "invalid_request"},
		{name: "too_large", body: `{}` + strings.Repeat(" ", maxCheckoutBody), contentType: "application/json", headers: []string{"key"}, status: 413, code: "payload_too_large"},
		{name: "invalid_id", body: `{"items":[{"product_id":"01","quantity":"1"}]}`, contentType: "application/json", headers: []string{"key"}, status: 400, code: "invalid_request"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spy := &checkoutProcessorSpy{}
			request := httptest.NewRequest(http.MethodPost, "/orders/checkout", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			for _, value := range test.headers {
				request.Header.Add("Idempotency-Key", value)
			}
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
			assertCheckoutErrorResponse(t, recorder, test.status, test.code)
			if spy.calls != 0 {
				t.Fatalf("service calls = %d", spy.calls)
			}
		})
	}
}

func TestCheckoutHandlerMapsServiceErrors(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "request", err: ErrInvalidIdempotencyKey, status: 400, code: "invalid_request"},
		{name: "forbidden", err: ErrCustomerInactive, status: 403, code: "forbidden"},
		{name: "not_found", err: ErrProductNotFound, status: 404, code: "not_found"},
		{name: "stock", err: ErrInsufficientStock, status: 409, code: "conflict"},
		{name: "idempotency", err: ErrIdempotencyConflict, status: 409, code: "conflict"},
		{name: "unprocessable", err: ErrMinimumOrderAmount, status: 422, code: "unprocessable_order"},
		{name: "delivery", err: ErrDeliveryConfigurationMissing, status: 500, code: "internal_error"},
		{name: "retries", err: ErrOrderNumberRetriesExhausted, status: 500, code: "internal_error"},
		{name: "unknown", err: errors.New("private postgres detail"), status: 500, code: "internal_error"},
		{name: "wrapped", err: fmt.Errorf("wrapped: %w", ErrInsufficientStock), status: 409, code: "conflict"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spy := &checkoutProcessorSpy{err: test.err}
			request := checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"1","quantity":"1"}]}`, "key")
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
			assertCheckoutErrorResponse(t, recorder, test.status, test.code)
			if spy.calls != 1 || strings.Contains(recorder.Body.String(), test.err.Error()) {
				t.Fatalf("calls = %d, body = %s", spy.calls, recorder.Body.String())
			}
		})
	}
}

func TestCheckoutHandlerPassesCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	spy := &checkoutProcessorSpy{err: context.Canceled}
	request := checkoutHandlerRequest(t, ctx, `{"items":[{"product_id":"1","quantity":"1"}]}`, "key")
	recorder, handlerContext := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)

	if spy.ctx != handlerContext || !errors.Is(spy.ctx.Err(), context.Canceled) {
		t.Fatalf("context = %v, err = %v", spy.ctx, spy.ctx.Err())
	}
	assertCheckoutErrorResponse(t, recorder, http.StatusInternalServerError, "internal_error")
}

func TestCheckoutHandlerResponsePreservesNullsAndEmptyCollections(t *testing.T) {
	spy := &checkoutProcessorSpy{detail: checkoutHandlerDetail(t)}
	request := checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"1","quantity":"1"}]}`, "key")
	recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
	assertCheckoutSuccess(t, recorder)

	body := recorder.Body.String()
	for _, fragment := range []string{`"company_id":null`, `"number":null`, `"email":null`, `"phone":null`, `"product_id":null`, `"product_detail":null`, `"product_origin":null`, `"created_by_user_id":null`} {
		if !strings.Contains(body, fragment) {
			t.Errorf("response %s does not contain %s", body, fragment)
		}
	}

	spy = &checkoutProcessorSpy{detail: OrderDetail{}}
	request = checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"1","quantity":"1"}]}`, "key")
	recorder, _ = serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
	assertCheckoutSuccess(t, recorder)
	if !strings.Contains(recorder.Body.String(), `"items":[]`) || !strings.Contains(recorder.Body.String(), `"events":[]`) {
		t.Fatalf("empty collections are not JSON arrays: %s", recorder.Body.String())
	}
}

func checkoutHandlerRequest(t *testing.T, ctx context.Context, body, key string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/orders/checkout", strings.NewReader(body)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", key)
	return request
}

func serveAuthenticatedCheckout(t *testing.T, spy *checkoutProcessorSpy, identity sessions.Identity, request *http.Request) (*httptest.ResponseRecorder, context.Context) {
	t.Helper()
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "opaque-test-token"})
	handler := NewHandler(spy)
	var handlerContext context.Context
	endpoint := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerContext = r.Context()
		handler.Checkout(w, r)
	})
	protected := auth.RequireAuthentication(checkoutIdentityValidator{identity: identity}, auth.CookieConfig{LocalHTTP: true})(endpoint)
	recorder := httptest.NewRecorder()
	protected.ServeHTTP(recorder, request)
	return recorder, handlerContext
}

func assertCheckoutSuccess(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "application/json" || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d, headers = %#v, body = %s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}

func checkoutHandlerDetail(t *testing.T) OrderDetail {
	t.Helper()
	quantity := mustCheckoutHTTPQuantity(t, "1.500")
	vat := mustCheckoutHTTPVATRate(t, "8.10")
	exact, err := ExactLineAmount(quantity, UnitPriceCents(199))
	if err != nil {
		t.Fatalf("ExactLineAmount: %v", err)
	}
	lineTotal := mustCheckoutHTTPCents(t, "299")
	createdAt := time.Date(2026, 9, 6, 20, 30, 0, 0, time.UTC)
	return OrderDetail{
		Order: Order{ID: 42, OrderNumber: "FS-42", CustomerUserID: 11, CreatedByUserID: 11,
			Status: OrderStatusPending, PaymentMode: PaymentModeDelivery, PaymentStatus: PaymentStatusPending,
			PlannedDeliveryDate: time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC), CreatedAt: createdAt, UpdatedAt: createdAt,
			TotalHTExact: exact, TotalHT: lineTotal, TotalVAT: mustCheckoutHTTPCents(t, "24"),
			TotalTTC: mustCheckoutHTTPCents(t, "323")},
		Items: []OrderItem{{ID: 1, ProductReference: "REF", ProductName: "Produit", ProductUnit: "KG",
			Quantity: quantity, UnitPrice: UnitPriceCents(199), VATRate: vat, LineHTExact: exact,
			LineTotal: lineTotal, CreatedAt: createdAt}},
		Events: []OrderEvent{{ID: 1, EventType: OrderEventCreated, CreatedAt: createdAt}},
	}
}

var _ CheckoutProcessor = (*CheckoutService)(nil)
