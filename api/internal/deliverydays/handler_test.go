package deliverydays

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type managerDouble struct {
	result Configuration
	err    error
	input  UpdateInput
	calls  int
}

func (manager *managerDouble) Get(context.Context) (Configuration, error) {
	manager.calls++
	return manager.result, manager.err
}
func (manager *managerDouble) Update(_ context.Context, input UpdateInput) (Configuration, error) {
	manager.calls++
	manager.input = input
	return manager.result, manager.err
}

func TestHandlerGetReturnsCanonicalNoStoreProjection(t *testing.T) {
	manager := &managerDouble{result: Configuration{Version: time.Date(2026, 9, 9, 12, 0, 0, 123000000, time.UTC), Days: historicalDays()}}
	w := httptest.NewRecorder()
	NewHandler(manager).Get(w, httptest.NewRequest(http.MethodGet, "/admin/settings/delivery-days", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"version":"2026-09-09T12:00:00.123Z"`) || !strings.Contains(w.Body.String(), `"day_of_week":7`) {
		t.Fatalf("status=%d headers=%v body=%s", w.Code, w.Header(), w.Body.String())
	}
	w = httptest.NewRecorder()
	NewHandler(manager).Get(w, httptest.NewRequest(http.MethodGet, "/admin/settings/delivery-days?x=1", nil))
	if w.Code != 400 {
		t.Fatalf("query acceptée: %d", w.Code)
	}
}

func TestHandlerUpdateStrictContract(t *testing.T) {
	valid := validBody()
	tests := []struct {
		name, body, contentType string
		err                     error
		status                  int
	}{
		{"success", valid, "application/json", nil, 200},
		{"stale", valid, "application/json", ErrStaleDeliveryDays, 409},
		{"invalid", valid, "application/json", ErrInvalidDeliveryDays, 400},
		{"unknown top", strings.Replace(valid, `"days":`, `"unknown":1,"days":`, 1), "application/json", nil, 400},
		{"unknown day", strings.Replace(valid, `"active":false`, `"active":false,"unknown":1`, 1), "application/json", nil, 400},
		{"duplicate", strings.Replace(valid, `"active":false`, `"active":false,"active":true`, 1), "application/json", nil, 400},
		{"multiple", valid + `{}`, "application/json", nil, 400},
		{"missing version", `{"days":[]}`, "application/json", nil, 400},
		{"null version", strings.Replace(valid, `"2026-09-09T12:00:00Z"`, `null`, 1), "application/json", nil, 400},
		{"wrong version", strings.Replace(valid, `"2026-09-09T12:00:00Z"`, `3`, 1), "application/json", nil, 400},
		{"missing days", `{"expected_version":"2026-09-09T12:00:00Z"}`, "application/json", nil, 400},
		{"null days", `{"expected_version":"2026-09-09T12:00:00Z","days":null}`, "application/json", nil, 400},
		{"wrong days", `{"expected_version":"2026-09-09T12:00:00Z","days":{}}`, "application/json", nil, 400},
		{"wrong day", strings.Replace(valid, `"day_of_week":1`, `"day_of_week":"1"`, 1), "application/json", nil, 400},
		{"wrong active", strings.Replace(valid, `"active":false`, `"active":0`, 1), "application/json", nil, 400},
		{"missing active", strings.Replace(valid, `,"active":false`, ``, 1), "application/json", nil, 400},
		{"content type", valid, "text/plain", nil, 415},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := &managerDouble{result: Configuration{Version: time.Now(), Days: historicalDays()}, err: test.err}
			request := httptest.NewRequest(http.MethodPut, "/admin/settings/delivery-days", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			w := httptest.NewRecorder()
			NewHandler(manager).Update(w, request)
			if w.Code != test.status || (test.status == 409 && !strings.Contains(w.Body.String(), "stale_delivery_days")) {
				t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}

func TestHandlerRejectsOversizedBodyAndHidesInternalErrors(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"padding":"`+strings.Repeat("x", maxDeliveryDaysBody)+`"}`))
	r.Header.Set("Content-Type", "application/json")
	NewHandler(&managerDouble{}).Update(w, r)
	if w.Code != 413 {
		t.Fatalf("status=%d", w.Code)
	}
	manager := &managerDouble{err: errors.New("sensitive database detail")}
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(validBody()))
	r.Header.Set("Content-Type", "application/json")
	NewHandler(manager).Update(w, r)
	if w.Code != 500 || strings.Contains(w.Body.String(), "database") {
		t.Fatalf("réponse=%s", w.Body.String())
	}
}

func validBody() string {
	return `{"expected_version":"2026-09-09T12:00:00Z","days":[{"day_of_week":1,"active":false},{"day_of_week":2,"active":true},{"day_of_week":3,"active":false},{"day_of_week":4,"active":true},{"day_of_week":5,"active":false},{"day_of_week":6,"active":false},{"day_of_week":7,"active":false}]}`
}
