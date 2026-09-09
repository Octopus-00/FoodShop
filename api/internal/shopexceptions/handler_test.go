package shopexceptions

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type managerDouble struct {
	items  []Exception
	result Exception
	err    error
	create CreateInput
	update UpdateInput
	delete DeleteInput
}

func (manager *managerDouble) List(context.Context) ([]Exception, error) {
	return manager.items, manager.err
}
func (manager *managerDouble) Create(_ context.Context, input CreateInput) (Exception, error) {
	manager.create = input
	return manager.result, manager.err
}
func (manager *managerDouble) Update(_ context.Context, input UpdateInput) (Exception, error) {
	manager.update = input
	return manager.result, manager.err
}
func (manager *managerDouble) Delete(_ context.Context, input DeleteInput) error {
	manager.delete = input
	return manager.err
}

func sampleException() Exception {
	return Exception{ID: 9007199254740993, ExceptionDate: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), Ranges: []Range{{Start: "18:30", End: "24:00"}}, CreatedAt: time.Date(2026, 9, 10, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 9, 10, 8, 0, 0, 1, time.UTC)}
}

func TestHandlerListUsesCanonicalProjection(t *testing.T) {
	w := httptest.NewRecorder()
	NewHandler(&managerDouble{items: []Exception{sampleException()}}).List(w, httptest.NewRequest("GET", "/admin/settings/company-shop-date-exceptions", nil))
	body := w.Body.String()
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, `"id":"9007199254740993"`) || !strings.Contains(body, `"ranges":[{"start":"18:30","end":"24:00"}]`) {
		t.Fatalf("code=%d body=%s", w.Code, body)
	}
}

func TestHandlerStrictMutationsAndErrors(t *testing.T) {
	valid := `{"exception_date":"2026-12-24","reason":null,"ranges":[{"start":"10:00","end":"14:00"}]}`
	tests := []struct {
		name, method, path, body string
		cause                    error
		status                   int
	}{
		{"create", "POST", "/admin/settings/company-shop-date-exceptions", valid, nil, 201},
		{"date conflict", "POST", "/admin/settings/company-shop-date-exceptions", valid, ErrDateExists, 409},
		{"unknown", "POST", "/admin/settings/company-shop-date-exceptions", `{"exception_date":"2026-12-24","ranges":[],"x":1}`, nil, 400},
		{"nested duplicate", "POST", "/admin/settings/company-shop-date-exceptions", `{"exception_date":"2026-12-24","ranges":[{"start":"10:00","start":"11:00","end":"14:00"}]}`, nil, 400},
		{"missing ranges", "POST", "/admin/settings/company-shop-date-exceptions", `{"exception_date":"2026-12-24"}`, nil, 400},
		{"multiple", "POST", "/admin/settings/company-shop-date-exceptions", valid + `{}`, nil, 400},
		{"update", "PUT", "/admin/settings/company-shop-date-exceptions/7", `{"exception_date":"2026-12-24","reason":null,"ranges":[],"expected_updated_at":"2026-09-10T08:00:00Z"}`, nil, 200},
		{"stale", "PUT", "/admin/settings/company-shop-date-exceptions/7", `{"exception_date":"2026-12-24","reason":null,"ranges":[],"expected_updated_at":"2026-09-10T08:00:00Z"}`, ErrStale, 409},
		{"bad id", "PUT", "/admin/settings/company-shop-date-exceptions/01", `{"exception_date":"2026-12-24","reason":null,"ranges":[],"expected_updated_at":"2026-09-10T08:00:00Z"}`, nil, 400},
		{"delete", "DELETE", "/admin/settings/company-shop-date-exceptions/7", `{"expected_updated_at":"2026-09-10T08:00:00Z"}`, nil, 204},
		{"delete absent", "DELETE", "/admin/settings/company-shop-date-exceptions/7", `{"expected_updated_at":"2026-09-10T08:00:00Z"}`, ErrNotFound, 404},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := &managerDouble{result: sampleException(), err: test.cause}
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			if strings.HasSuffix(test.path, "/7") {
				request.SetPathValue("id", "7")
			}
			if strings.HasSuffix(test.path, "/01") {
				request.SetPathValue("id", "01")
			}
			writer := httptest.NewRecorder()
			handler := NewHandler(manager)
			switch test.method {
			case "POST":
				handler.Create(writer, request)
			case "PUT":
				handler.Update(writer, request)
			case "DELETE":
				handler.Delete(writer, request)
			}
			if writer.Code != test.status {
				t.Fatalf("code=%d body=%s", writer.Code, writer.Body.String())
			}
			if test.status == 204 && writer.Body.Len() != 0 {
				t.Fatalf("body=%q", writer.Body.String())
			}
		})
	}
}

func TestHandlerRejectsQueryMediaOversizeAndInvalidUTF8(t *testing.T) {
	handler := NewHandler(&managerDouble{})
	tests := []struct {
		path, content string
		status        int
	}{
		{"/admin/settings/company-shop-date-exceptions?x=1", `{"exception_date":"2026-12-24","ranges":[]}`, 400},
		{"/admin/settings/company-shop-date-exceptions", strings.Repeat("x", maxBody+1), 413},
		{"/admin/settings/company-shop-date-exceptions", string([]byte{'{', 0xff, '}'}), 400},
	}
	for _, test := range tests {
		request := httptest.NewRequest("POST", test.path, strings.NewReader(test.content))
		request.Header.Set("Content-Type", "application/json")
		writer := httptest.NewRecorder()
		handler.Create(writer, request)
		if writer.Code != test.status {
			t.Fatalf("code=%d body=%s", writer.Code, writer.Body.String())
		}
	}
	request := httptest.NewRequest("POST", "/admin/settings/company-shop-date-exceptions", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "text/plain")
	writer := httptest.NewRecorder()
	handler.Create(writer, request)
	if writer.Code != 415 {
		t.Fatalf("code=%d", writer.Code)
	}
}
