package deliveryexceptions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type managerDouble struct {
	result Exception
	items  []Exception
	err    error
	create CreateInput
	update UpdateInput
	delete DeleteInput
	calls  int
}

func (m *managerDouble) List(context.Context) ([]Exception, error) { m.calls++; return m.items, m.err }
func (m *managerDouble) Create(_ context.Context, input CreateInput) (Exception, error) {
	m.calls++
	m.create = input
	return m.result, m.err
}
func (m *managerDouble) Update(_ context.Context, input UpdateInput) (Exception, error) {
	m.calls++
	m.update = input
	return m.result, m.err
}
func (m *managerDouble) Delete(_ context.Context, input DeleteInput) error {
	m.calls++
	m.delete = input
	return m.err
}

func sampleException() Exception {
	return Exception{ID: 9007199254740993, ExceptionDate: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), Available: false, CreatedAt: time.Date(2026, 9, 9, 10, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 9, 9, 10, 0, 0, 1, time.UTC)}
}

func TestHandlerListCanonicalProjection(t *testing.T) {
	m := &managerDouble{items: []Exception{sampleException()}}
	w := httptest.NewRecorder()
	NewHandler(m).List(w, httptest.NewRequest("GET", "/admin/settings/delivery-exceptions", nil))
	body := w.Body.String()
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, `"id":"9007199254740993"`) || !strings.Contains(body, `"reason":null`) {
		t.Fatalf("code=%d body=%s", w.Code, body)
	}
}

func TestHandlerStrictMutationsAndErrors(t *testing.T) {
	validCreate := `{"exception_date":"2026-12-22","available":false,"reason":null}`
	for _, test := range []struct {
		name, method, path, body, contentType string
		managerErr                            error
		status                                int
	}{
		{"create", "POST", "/admin/settings/delivery-exceptions", validCreate, "application/json", nil, 201},
		{"duplicate", "POST", "/admin/settings/delivery-exceptions", validCreate, "application/json", ErrDateExists, 409},
		{"unknown", "POST", "/admin/settings/delivery-exceptions", `{"exception_date":"2026-12-22","available":false,"x":1}`, "application/json", nil, 400},
		{"duplicate key", "POST", "/admin/settings/delivery-exceptions", `{"exception_date":"2026-12-22","available":false,"available":true}`, "application/json", nil, 400},
		{"multiple", "POST", "/admin/settings/delivery-exceptions", validCreate + ` {}`, "application/json", nil, 400},
		{"media", "POST", "/admin/settings/delivery-exceptions", validCreate, "text/plain", nil, 415},
		{"update", "PUT", "/admin/settings/delivery-exceptions/7", `{"exception_date":"2026-12-23","available":true,"expected_updated_at":"2026-09-09T10:00:00Z"}`, "application/json", nil, 200},
		{"update stale", "PUT", "/admin/settings/delivery-exceptions/7", `{"exception_date":"2026-12-23","available":true,"expected_updated_at":"2026-09-09T10:00:00Z"}`, "application/json", ErrStale, 409},
		{"bad id", "PUT", "/admin/settings/delivery-exceptions/01", `{"exception_date":"2026-12-23","available":true,"expected_updated_at":"2026-09-09T10:00:00Z"}`, "application/json", nil, 400},
		{"delete", "DELETE", "/admin/settings/delivery-exceptions/7", `{"expected_updated_at":"2026-09-09T10:00:00Z"}`, "application/json", nil, 204},
		{"delete absent", "DELETE", "/admin/settings/delivery-exceptions/7", `{"expected_updated_at":"2026-09-09T10:00:00Z"}`, "application/json", ErrNotFound, 404},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := &managerDouble{result: sampleException(), err: test.managerErr}
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			if strings.Contains(test.path, "/7") {
				request.SetPathValue("id", "7")
			} else if strings.Contains(test.path, "/01") {
				request.SetPathValue("id", "01")
			}
			w := httptest.NewRecorder()
			handler := NewHandler(m)
			switch test.method {
			case "POST":
				handler.Create(w, request)
			case "PUT":
				handler.Update(w, request)
			case "DELETE":
				handler.Delete(w, request)
			}
			if w.Code != test.status {
				t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
			}
			if test.status == 204 && w.Body.Len() != 0 {
				t.Fatalf("body=%q", w.Body.String())
			}
		})
	}
}

func TestHandlerRejectsQueryOversizeInvalidUTF8AndMissingFields(t *testing.T) {
	handler := NewHandler(&managerDouble{})
	requests := []*http.Request{
		httptest.NewRequest("POST", "/admin/settings/delivery-exceptions?x=1", strings.NewReader(`{"exception_date":"2026-12-22","available":false}`)),
		httptest.NewRequest("POST", "/admin/settings/delivery-exceptions", strings.NewReader(`{"exception_date":"2026-12-22"}`)),
		httptest.NewRequest("POST", "/admin/settings/delivery-exceptions", strings.NewReader(strings.Repeat("x", maxBody+1))),
		httptest.NewRequest("POST", "/admin/settings/delivery-exceptions", strings.NewReader(string([]byte{'{', 0xff, '}'}))),
	}
	for index, request := range requests {
		request.Header.Set("Content-Type", "application/json")
		writer := httptest.NewRecorder()
		handler.Create(writer, request)
		if writer.Code != 400 && writer.Code != 413 {
			t.Fatalf("case=%d code=%d body=%s", index, writer.Code, writer.Body.String())
		}
	}
}
