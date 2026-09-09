package schedule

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
	result Schedule
	err    error
	input  UpdateInput
	calls  int
}

func (manager *managerDouble) Get(context.Context) (Schedule, error) {
	manager.calls++
	return manager.result, manager.err
}
func (manager *managerDouble) Update(_ context.Context, input UpdateInput) (Schedule, error) {
	manager.calls++
	manager.input = input
	return manager.result, manager.err
}

func TestHandlerGetCanonicalProjection(t *testing.T) {
	version := time.Date(2026, 9, 9, 12, 0, 0, 123000000, time.UTC)
	days := emptyWeek()
	days[6].Ranges = []Range{{Start: "18:30", End: "24:00"}}
	manager := &managerDouble{result: Schedule{Timezone: "Europe/Zurich", Version: version, Days: days}}
	w := httptest.NewRecorder()
	NewHandler(manager).Get(w, httptest.NewRequest("GET", "/admin/settings/company-shop-schedule", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"version":"2026-09-09T12:00:00.123Z"`) || !strings.Contains(w.Body.String(), `"end":"24:00"`) {
		t.Fatalf("réponse=%d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	NewHandler(manager).Get(w, httptest.NewRequest("GET", "/admin/settings/company-shop-schedule?x=1", nil))
	if w.Code != 400 {
		t.Fatalf("query acceptée: %d", w.Code)
	}
}

func TestHandlerUpdateStrictContract(t *testing.T) {
	version := "2026-09-09T12:00:00Z"
	valid := `{"expected_version":"` + version + `","days":[{"day_of_week":1,"ranges":[]},{"day_of_week":2,"ranges":[]},{"day_of_week":3,"ranges":[]},{"day_of_week":4,"ranges":[]},{"day_of_week":5,"ranges":[]},{"day_of_week":6,"ranges":[]},{"day_of_week":7,"ranges":[{"start":"18:30","end":"24:00"}]}]}`
	tests := []struct {
		name, body, contentType string
		err                     error
		status                  int
	}{
		{"success", valid, "application/json", nil, 200},
		{"stale", valid, "application/json", ErrStaleSchedule, 409},
		{"invalid service", valid, "application/json", ErrInvalidSchedule, 400},
		{"unknown", strings.Replace(valid, `"days":`, `"unknown":1,"days":`, 1), "application/json", nil, 400},
		{"duplicate nested", strings.Replace(valid, `"start":"18:30"`, `"start":"18:30","start":"19:00"`, 1), "application/json", nil, 400},
		{"multiple", valid + `{}`, "application/json", nil, 400},
		{"missing version", `{"days":[]}`, "application/json", nil, 400},
		{"null days", `{"expected_version":"` + version + `","days":null}`, "application/json", nil, 400},
		{"content type", valid, "text/plain", nil, 415},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := &managerDouble{result: Schedule{Timezone: "Europe/Zurich", Version: time.Now(), Days: emptyWeek()}, err: test.err}
			request := httptest.NewRequest("PUT", "/admin/settings/company-shop-schedule", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			w := httptest.NewRecorder()
			NewHandler(manager).Update(w, request)
			if w.Code != test.status || (test.status == 409 && !strings.Contains(w.Body.String(), "stale_shop_schedule")) {
				t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
	manager := &managerDouble{err: errors.New("database details")}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPut, "/admin/settings/company-shop-schedule", strings.NewReader(valid))
	r.Header.Set("Content-Type", "application/json")
	NewHandler(manager).Update(w, r)
	if w.Code != 500 || strings.Contains(w.Body.String(), "database") {
		t.Fatal("détail interne exposé")
	}
}
