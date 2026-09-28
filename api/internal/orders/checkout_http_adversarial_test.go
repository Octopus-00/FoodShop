package orders

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
)

// La suite adversariale vérifie les bornes de transport et l'isolation entre requêtes concurrentes
// ; aucune donnée sensible ou état d'une requête ne doit contaminer une autre réponse.
func TestCheckoutHTTPAdversarialContentTypes(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		ok     bool
	}{
		{name: "absent"},
		{name: "text", values: []string{"text/plain"}},
		{name: "xml", values: []string{"application/xml"}},
		{name: "json", values: []string{"application/json"}, ok: true},
		{name: "utf8", values: []string{"application/json; charset=utf-8"}, ok: true},
		{name: "utf8_upper", values: []string{"application/json; charset=UTF-8"}, ok: true},
		{name: "other_charset", values: []string{"application/json; charset=iso-8859-1"}},
		{name: "extra_parameter", values: []string{"application/json; charset=utf-8; version=1"}},
		{name: "invalid", values: []string{`application/json; charset="`}},
		{name: "multiple", values: []string{"application/json", "application/json"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spy := &checkoutProcessorSpy{}
			request := httptest.NewRequest(http.MethodPost, "/orders/checkout", strings.NewReader(`{"items":[{"product_id":"1","quantity":"1"}]}`))
			request.Header.Set("Idempotency-Key", "key")
			for _, value := range test.values {
				request.Header.Add("Content-Type", value)
			}
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
			if test.ok {
				assertCheckoutSuccess(t, recorder)
				if spy.calls != 1 {
					t.Fatalf("service calls = %d", spy.calls)
				}
				return
			}
			assertCheckoutErrorResponse(t, recorder, http.StatusUnsupportedMediaType, "unsupported_media_type")
			if spy.calls != 0 {
				t.Fatalf("service calls = %d", spy.calls)
			}
		})
	}
}

func TestCheckoutHTTPAdversarialJSON(t *testing.T) {
	protocolInvalid := []struct{ name, body string }{
		{name: "empty"}, {name: "whitespace", body: " \n\t"}, {name: "null", body: "null"},
		{name: "array", body: "[]"}, {name: "string", body: `""`}, {name: "zero", body: "0"},
		{name: "boolean", body: "true"}, {name: "truncated", body: `{"items":`},
		{name: "extra_brace", body: `{}}`}, {name: "bom", body: "\ufeff{}"},
		{name: "second", body: `{} []`}, {name: "third", body: `{} [] {}`},
		{name: "unknown_root", body: `{"unexpected":true}`},
		{name: "unknown_item", body: `{"items":[{"product_id":"1","quantity":"1","unexpected":true}]}`},
		{name: "near_name", body: `{"items":[{"productId":"1","quantity":"1"}]}`},
		{name: "different_case", body: `{"Items":[]}`},
		{name: "items_object", body: `{"items":{}}`}, {name: "items_string", body: `{"items":"x"}`},
		{name: "item_null", body: `{"items":[null]}`}, {name: "item_array", body: `{"items":[[]]}`},
		{name: "company_number", body: `{"company_id":1,"items":[]}`},
		{name: "product_number", body: `{"items":[{"product_id":1,"quantity":"1"}]}`},
		{name: "quantity_number", body: `{"items":[{"product_id":"1","quantity":1.5}]}`},
		{name: "quantity_boolean", body: `{"items":[{"product_id":"1","quantity":true}]}`},
	}
	for _, test := range protocolInvalid {
		t.Run(test.name, func(t *testing.T) {
			spy := &checkoutProcessorSpy{}
			request := checkoutHandlerRequest(t, context.Background(), test.body, "key")
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
			assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
			if spy.calls != 0 {
				t.Fatalf("service calls = %d", spy.calls)
			}
		})
	}

	t.Run("invalid_utf8", func(t *testing.T) {
		spy := &checkoutProcessorSpy{}
		request := checkoutHandlerRequest(t, context.Background(), `{}`, "key")
		request.Body = io.NopCloser(strings.NewReader(string([]byte{'{', 0xff, '}'})))
		recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
		assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
		if spy.calls != 0 {
			t.Fatalf("service calls = %d", spy.calls)
		}
	})

	for _, test := range []struct{ name, body string }{
		{name: "duplicate_root", body: `{"items":[],"items":[{"product_id":"1","quantity":"1"}]}`},
		{name: "duplicate_item", body: `{"items":[{"product_id":"10","product_id":"20","quantity":"1.000"}]}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			spy := &checkoutProcessorSpy{}
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), test.body, "key"))
			assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
			if spy.calls != 0 {
				t.Fatalf("ambiguous JSON reached service %d times", spy.calls)
			}
		})
	}
}

func TestCheckoutHTTPBusinessEmptyShapesReachService(t *testing.T) {
	for _, body := range []string{`{}`, `{"items":null}`} {
		spy := &checkoutProcessorSpy{err: ErrEmptyOrderItems}
		recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), body, "key"))
		assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
		if spy.calls != 1 {
			t.Fatalf("body %s: service calls = %d", body, spy.calls)
		}
	}
}

func TestCheckoutHTTPBodyLimitAdversarial(t *testing.T) {
	for _, size := range []int{maxCheckoutBody - 1, maxCheckoutBody, maxCheckoutBody + 1} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			spy := &checkoutProcessorSpy{}
			request := checkoutHandlerRequest(t, context.Background(), strings.Repeat("x", size), "key")
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
			if size > maxCheckoutBody {
				assertCheckoutErrorResponse(t, recorder, http.StatusRequestEntityTooLarge, "payload_too_large")
			} else {
				assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
			}
			if spy.calls != 0 {
				t.Fatalf("service calls = %d", spy.calls)
			}
		})
	}

	reader := &countingInfiniteCheckoutReader{}
	spy := &checkoutProcessorSpy{}
	request := checkoutHandlerRequest(t, context.Background(), `{}`, "key")
	request.Body = io.NopCloser(reader)
	recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
	assertCheckoutErrorResponse(t, recorder, http.StatusRequestEntityTooLarge, "payload_too_large")
	if reader.read != maxCheckoutBody+1 {
		t.Fatalf("read bytes = %d, want %d", reader.read, maxCheckoutBody+1)
	}
}

type countingInfiniteCheckoutReader struct{ read int }

func (reader *countingInfiniteCheckoutReader) Read(buffer []byte) (int, error) {
	for index := range buffer {
		buffer[index] = 'x'
	}
	reader.read += len(buffer)
	return len(buffer), nil
}

func TestCheckoutHTTPIdempotencyAdversarial(t *testing.T) {
	invalidUTF8 := string([]byte{0xff})
	tests := []struct {
		name         string
		values       []string
		serviceError error
		serviceCalls int
	}{
		{name: "absent"},
		{name: "empty", values: []string{""}, serviceError: ErrInvalidIdempotencyKey, serviceCalls: 1},
		{name: "valid", values: []string{"ABC"}, serviceCalls: 1},
		{name: "leading_space", values: []string{" ABC"}, serviceError: ErrInvalidIdempotencyKey, serviceCalls: 1},
		{name: "trailing_space", values: []string{"ABC "}, serviceError: ErrInvalidIdempotencyKey, serviceCalls: 1},
		{name: "too_long", values: []string{strings.Repeat("a", 129)}, serviceError: ErrInvalidIdempotencyKey, serviceCalls: 1},
		{name: "invalid_utf8", values: []string{invalidUTF8}, serviceError: ErrInvalidIdempotencyKey, serviceCalls: 1},
		{name: "two_lines", values: []string{"A", "B"}},
		{name: "comma_single_value", values: []string{"A,B"}, serviceCalls: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spy := &checkoutProcessorSpy{err: test.serviceError}
			request := httptest.NewRequest(http.MethodPost, "/orders/checkout", strings.NewReader(`{"items":[{"product_id":"1","quantity":"1"}]}`))
			request.Header.Set("Content-Type", "application/json")
			for _, value := range test.values {
				request.Header.Add("idempotency-key", value)
			}
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, request)
			if spy.calls != test.serviceCalls {
				t.Fatalf("service calls = %d", spy.calls)
			}
			if test.serviceCalls == 1 && test.serviceError == nil {
				assertCheckoutSuccess(t, recorder)
			} else {
				assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
			}
			for _, value := range test.values {
				if value != "" && utf8.ValidString(value) && (strings.Contains(recorder.Body.String(), value) || checkoutHeaderContains(recorder.Header(), value)) {
					t.Fatalf("Idempotency-Key reflected: %q", value)
				}
			}
		})
	}
}

func checkoutHeaderContains(header http.Header, value string) bool {
	for key, values := range header {
		if strings.Contains(key, value) {
			return true
		}
		for _, candidate := range values {
			if strings.Contains(candidate, value) {
				return true
			}
		}
	}
	return false
}

func TestCheckoutHTTPAdversarialIDs(t *testing.T) {
	invalid := []string{"0", "-1", "+1", "01", "00", " 1", "1 ", "1.0", "1e3", "１２", strings.Repeat("9", 200), "9223372036854775808"}
	for _, field := range []string{"product", "company"} {
		for _, value := range invalid {
			t.Run(field+"_"+value, func(t *testing.T) {
				body := `{"items":[{"product_id":"` + value + `","quantity":"1"}]}`
				if field == "company" {
					body = `{"company_id":"` + value + `","items":[{"product_id":"1","quantity":"1"}]}`
				}
				spy := &checkoutProcessorSpy{}
				recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), body, "key"))
				assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
				if spy.calls != 0 {
					t.Fatalf("service calls = %d", spy.calls)
				}
			})
		}
	}

	spy := &checkoutProcessorSpy{}
	maximum := strconv.FormatInt(math.MaxInt64, 10)
	body := `{"company_id":"` + maximum + `","items":[{"product_id":"` + maximum + `","quantity":"1"}]}`
	recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), body, "key"))
	assertCheckoutSuccess(t, recorder)
	if spy.calls != 1 || *spy.request.CompanyID != math.MaxInt64 || spy.request.Items[0].ProductID != math.MaxInt64 {
		t.Fatalf("request = %#v", spy.request)
	}
}

func TestCheckoutHTTPQuantityBoundary(t *testing.T) {
	for _, value := range []string{"1", "1.000", "0.125", "", " 1.000", "1.000 ", "1e3", "1,5"} {
		t.Run(value, func(t *testing.T) {
			serviceErr := error(nil)
			if value == "" || strings.TrimSpace(value) != value || strings.ContainsAny(value, "e,") {
				serviceErr = ErrInvalidQuantitySyntax
			}
			spy := &checkoutProcessorSpy{err: serviceErr}
			body, _ := json.Marshal(checkoutRequestDTO{Items: []checkoutItemRequestDTO{{ProductID: "1", Quantity: value}}})
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), string(body), "key"))
			if spy.calls != 1 || spy.request.Items[0].Quantity != value {
				t.Fatalf("request = %#v, calls = %d", spy.request, spy.calls)
			}
			if serviceErr == nil {
				assertCheckoutSuccess(t, recorder)
			} else {
				assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
			}
		})
	}

	for _, raw := range []string{"null", "true", "1.5"} {
		t.Run(raw, func(t *testing.T) {
			spy := &checkoutProcessorSpy{err: ErrInvalidQuantitySyntax}
			body := `{"items":[{"product_id":"1","quantity":` + raw + `}]}`
			recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), body, "key"))
			assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
			wantCalls := 0
			if raw == "null" {
				wantCalls = 1
			}
			if spy.calls != wantCalls {
				t.Fatalf("service calls = %d, want %d", spy.calls, wantCalls)
			}
		})
	}
}

func TestCheckoutHTTPExtremeSuccessAndEscaping(t *testing.T) {
	quantity := mustCheckoutHTTPQuantity(t, "999999999.999")
	vat := mustCheckoutHTTPVATRate(t, "999.99")
	exact, err := ExactLineAmount(quantity, UnitPriceCents(math.MaxInt32))
	if err != nil {
		t.Fatal(err)
	}
	largeCents := mustCheckoutHTTPCents(t, "9007199254740993")
	maximum := int64(math.MaxInt64)
	text := "Épicerie d'\"été\" </script>\nligne"
	createdAt := time.Date(2026, 9, 6, 20, 30, 0, 987654321, time.FixedZone("CEST", 2*60*60))
	detail := OrderDetail{
		Order: Order{ID: maximum, CustomerUserID: maximum, CompanyID: &maximum, CreatedByUserID: maximum,
			CustomerName: &text, DeliveryAddress: text, PlannedDeliveryDate: createdAt,
			TotalHTExact: exact, TotalHT: largeCents, TotalVAT: largeCents, TotalTTC: largeCents,
			CreatedAt: createdAt, UpdatedAt: createdAt},
		Items: []OrderItem{{ID: maximum, ProductID: &maximum, ProductReference: text, ProductName: text,
			ProductDetail: &text, ProductOrigin: &text, Quantity: quantity, UnitPrice: UnitPriceCents(math.MaxInt32),
			VATRate: vat, LineHTExact: exact, LineTotal: largeCents, CreatedAt: createdAt}},
		Events: []OrderEvent{{ID: maximum, CreatedByUserID: &maximum, CreatedAt: createdAt}},
	}
	key := "DO-NOT-REFLECT-THIS-KEY"
	spy := &checkoutProcessorSpy{detail: detail}
	recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"1","quantity":"1"}]}`, key))
	assertCheckoutSuccess(t, recorder)
	body := recorder.Body.String()
	for _, fragment := range []string{`"9223372036854775807"`, `"9007199254740993"`, `"999999999.999"`, `"999.99"`, `"unit_price_cents":2147483647`, `"2026-09-06T18:30:00.987654321Z"`} {
		if !strings.Contains(body, fragment) {
			t.Errorf("response does not contain %s: %s", fragment, body)
		}
	}
	if strings.Contains(body, key) || checkoutHeaderContains(recorder.Header(), key) {
		t.Fatal("Idempotency-Key reflected")
	}
	var response checkoutResponseDTO
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || response.Order.Customer.Name == nil || *response.Order.Customer.Name != text || response.Items[0].ProductName != text {
		t.Fatalf("escaped strings changed: response=%#v err=%v", response, err)
	}
}

func TestCheckoutHTTPDeepWrappedSensitiveError(t *testing.T) {
	spy := &checkoutProcessorSpy{err: errors.New("postgres user=foo email=a@b.ch SQLSTATE=23505 secret=XYZ")}
	recorder, _ := serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"1","quantity":"1"}]}`, "secret-key"))
	assertCheckoutErrorResponse(t, recorder, http.StatusInternalServerError, "internal_error")
	for _, sensitive := range []string{"postgres", "foo", "a@b.ch", "23505", "XYZ", "secret-key"} {
		if strings.Contains(recorder.Body.String(), sensitive) || checkoutHeaderContains(recorder.Header(), sensitive) {
			t.Fatalf("sensitive fragment %q leaked", sensitive)
		}
	}

	spy = &checkoutProcessorSpy{err: wrapCheckoutError(ErrInsufficientStock)}
	recorder, _ = serveAuthenticatedCheckout(t, spy, sessions.Identity{UserID: 1}, checkoutHandlerRequest(t, context.Background(), `{"items":[{"product_id":"1","quantity":"1"}]}`, "key"))
	assertCheckoutErrorResponse(t, recorder, http.StatusConflict, "conflict")
}

func wrapCheckoutError(err error) error {
	return errors.Join(errors.New("outer"), errors.Join(errors.New("inner"), err))
}

func TestCheckoutHTTPContextDeadlineAndCancellationDuringService(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	processor := &cancellingCheckoutProcessor{cancel: cancel}
	request := checkoutHandlerRequest(t, ctx, `{"items":[{"product_id":"1","quantity":"1"}]}`, "key")
	recorder, handlerContext := serveAuthenticatedCheckoutProcessor(t, processor, sessions.Identity{UserID: 1}, request)
	assertCheckoutErrorResponse(t, recorder, http.StatusInternalServerError, "internal_error")
	if processor.calls != 1 || processor.ctx != handlerContext || !errors.Is(processor.ctx.Err(), context.Canceled) {
		t.Fatalf("calls=%d context error=%v", processor.calls, processor.ctx.Err())
	}
	if _, ok := processor.ctx.Deadline(); !ok {
		t.Fatal("request deadline was lost")
	}
}

type cancellingCheckoutProcessor struct {
	calls  int
	ctx    context.Context
	cancel context.CancelFunc
}

func (processor *cancellingCheckoutProcessor) Checkout(ctx context.Context, _ CheckoutIdentity, _ CheckoutRequest) (OrderDetail, error) {
	processor.calls++
	processor.ctx = ctx
	processor.cancel()
	return OrderDetail{}, ctx.Err()
}

func serveAuthenticatedCheckoutProcessor(t *testing.T, processor CheckoutProcessor, identity sessions.Identity, request *http.Request) (*httptest.ResponseRecorder, context.Context) {
	t.Helper()
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "opaque-test-token"})
	var handlerContext context.Context
	endpoint := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerContext = r.Context()
		NewHandler(processor).Checkout(w, r)
	})
	protected := authenticatedCheckoutTestHandler(identity, endpoint)
	recorder := httptest.NewRecorder()
	protected.ServeHTTP(recorder, request)
	return recorder, handlerContext
}

func TestCheckoutHandlerConcurrentRequestsRemainIsolated(t *testing.T) {
	processor := &concurrentCheckoutProcessor{seen: make(map[string]int64)}
	handler := NewHandler(processor)
	const requests = 24
	var wait sync.WaitGroup
	for index := 1; index <= requests; index++ {
		index := index
		wait.Add(1)
		go func() {
			defer wait.Done()
			key := "parallel-" + strconv.Itoa(index)
			body := `{"items":[{"product_id":"` + strconv.Itoa(index) + `","quantity":"1.000"}]}`
			request := checkoutHandlerRequest(t, context.Background(), body, key)
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "opaque-test-token"})
			recorder := httptest.NewRecorder()
			authenticatedCheckoutTestHandler(sessions.Identity{UserID: int64(index)}, http.HandlerFunc(handler.Checkout)).ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Errorf("request %d status = %d", index, recorder.Code)
			}
		}()
	}
	wait.Wait()
	processor.mu.Lock()
	defer processor.mu.Unlock()
	if len(processor.seen) != requests {
		t.Fatalf("seen requests = %d", len(processor.seen))
	}
	for index := 1; index <= requests; index++ {
		key := "parallel-" + strconv.Itoa(index)
		if processor.seen[key] != int64(index) {
			t.Fatalf("key %s associated with user %d", key, processor.seen[key])
		}
	}
}

type concurrentCheckoutProcessor struct {
	mu   sync.Mutex
	seen map[string]int64
}

func (processor *concurrentCheckoutProcessor) Checkout(_ context.Context, identity CheckoutIdentity, request CheckoutRequest) (OrderDetail, error) {
	processor.mu.Lock()
	processor.seen[request.IdempotencyKey] = identity.UserID
	processor.mu.Unlock()
	return OrderDetail{}, nil
}

func authenticatedCheckoutTestHandler(identity sessions.Identity, next http.Handler) http.Handler {
	return auth.RequireAuthentication(checkoutIdentityValidator{identity: identity}, auth.CookieConfig{LocalHTTP: true})(next)
}
