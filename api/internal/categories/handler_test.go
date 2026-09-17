package categories_test

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
)

type categoryHTTPDouble struct {
	created, updated categories.Category
	listed           []categories.Category
	reordered        []categories.Category
	err              error
	calls            int
	id               int64
	name             string
	active           bool
	version          time.Time
	audience         catalogaudience.Audience
	ids              []int64
}

func (d *categoryHTTPDouble) Create(_ context.Context, audience catalogaudience.Audience, n string, a bool) (categories.Category, error) {
	d.calls++
	d.audience = audience
	d.name, d.active = n, a
	return d.created, d.err
}
func (d *categoryHTTPDouble) List(_ context.Context, audience catalogaudience.Audience) ([]categories.Category, error) {
	d.calls++
	d.audience = audience
	return d.listed, d.err
}
func (d *categoryHTTPDouble) Update(_ context.Context, audience catalogaudience.Audience, id int64, n string, a bool, v time.Time) (categories.Category, error) {
	d.calls++
	d.audience = audience
	d.id, d.name, d.active, d.version = id, n, a, v
	return d.updated, d.err
}
func (d *categoryHTTPDouble) Delete(_ context.Context, audience catalogaudience.Audience, id int64, v time.Time) error {
	d.calls++
	d.audience = audience
	d.id, d.version = id, v
	return d.err
}
func (d *categoryHTTPDouble) Reorder(_ context.Context, audience catalogaudience.Audience, ids []int64) ([]categories.Category, error) {
	d.calls++
	d.audience, d.ids = audience, append([]int64(nil), ids...)
	return d.reordered, d.err
}
func categoryRequest(method, url, body string) *http.Request {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func TestCategoryHandlerReorder(t *testing.T) {
	d := &categoryHTTPDouble{reordered: []categories.Category{{ID: 3, Name: "C"}, {ID: 1, Name: "A"}, {ID: 2, Name: "B"}}}
	w := httptest.NewRecorder()
	categories.NewHandler(d).Reorder(w, categoryRequest("PUT", "/?customer_type=COMPANY", `{"ids":["3","1","2"]}`))
	if w.Code != 200 || d.audience != catalogaudience.Company || len(d.ids) != 3 || d.ids[0] != 3 || !strings.Contains(w.Body.String(), `"categories":[{"id":"3"`) {
		t.Fatalf("status=%d ids=%v body=%s", w.Code, d.ids, w.Body.String())
	}
	for _, body := range []string{`{}`, `{"ids":null}`, `{"ids":[]}`, `{"ids":["01"]}`, `{"ids":["1"],"extra":true}`, `{"ids":["1","1"]}`} {
		d = &categoryHTTPDouble{err: categories.ErrInvalidCategoryOrder}
		w = httptest.NewRecorder()
		categories.NewHandler(d).Reorder(w, categoryRequest("PUT", "/", body))
		if w.Code != 400 {
			t.Fatalf("body=%s status=%d response=%s", body, w.Code, w.Body.String())
		}
	}
	d = &categoryHTTPDouble{err: categories.ErrCategoryOrderConflict}
	w = httptest.NewRecorder()
	categories.NewHandler(d).Reorder(w, categoryRequest("PUT", "/", `{"ids":["1"]}`))
	if w.Code != 409 || !strings.Contains(w.Body.String(), `"code":"category_order_conflict"`) {
		t.Fatal(w.Body.String())
	}
}

func TestCategoryHandlerContract(t *testing.T) {
	now := time.Date(2026, 9, 10, 12, 0, 0, 123000, time.UTC)
	d := &categoryHTTPDouble{listed: []categories.Category{{ID: math.MaxInt64, Name: "Frais", Active: true, CreatedAt: now, UpdatedAt: now}}}
	w := httptest.NewRecorder()
	categories.NewHandler(d).List(w, categoryRequest("GET", "/", ""))
	if w.Code != 200 || d.audience != catalogaudience.Individual || !strings.Contains(w.Body.String(), `"id":"9223372036854775807"`) || !strings.Contains(w.Body.String(), `"created_at":"2026-09-10T12:00:00.000123Z"`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Body.String())
	}
	d = &categoryHTTPDouble{listed: []categories.Category{}}
	w = httptest.NewRecorder()
	categories.NewHandler(d).List(w, categoryRequest("GET", "/?customer_type=COMPANY", ""))
	if w.Code != 200 || d.audience != catalogaudience.Company {
		t.Fatalf("Company audience not forwarded: status=%d audience=%q", w.Code, d.audience)
	}
	d = &categoryHTTPDouble{created: categories.Category{ID: 8, Name: "Frais", Active: true, CreatedAt: now, UpdatedAt: now}}
	w = httptest.NewRecorder()
	categories.NewHandler(d).Create(w, categoryRequest("POST", "/", `{"name":" Frais ","active":true}`))
	if w.Code != 201 || d.name != " Frais " || w.Header().Get("Location") != "/admin/categories/8" {
		t.Fatal("create")
	}
	d = &categoryHTTPDouble{updated: categories.Category{ID: 8, Name: "Sec", Active: false, CreatedAt: now, UpdatedAt: now.Add(time.Microsecond)}}
	r := categoryRequest("PUT", "/", `{"name":"Sec","active":false,"expected_updated_at":"2026-09-10T12:00:00.000123Z"}`)
	r.SetPathValue("id", "8")
	w = httptest.NewRecorder()
	categories.NewHandler(d).Update(w, r)
	if w.Code != 200 || d.id != 8 || !d.version.Equal(now) {
		t.Fatal("update")
	}
	d = &categoryHTTPDouble{}
	r = categoryRequest("DELETE", "/", `{"expected_updated_at":"2026-09-10T12:00:00.000123Z"}`)
	r.SetPathValue("id", "8")
	w = httptest.NewRecorder()
	categories.NewHandler(d).Delete(w, r)
	if w.Code != 204 || d.calls != 1 || !d.version.Equal(now) || w.Body.Len() != 0 {
		t.Fatal("delete")
	}
}

func TestCategoryHandlerStrictJSON(t *testing.T) {
	exact := `{"name":"x","active":true}` + strings.Repeat(" ", 16*1024-len(`{"name":"x","active":true}`))
	cases := []struct {
		name, url, body, content string
		want                     int
	}{
		{"query", "/?x=1", `{"name":"x","active":true}`, "application/json", 400},
		{"duplicate", "/", `{"name":"x","name":"y","active":true}`, "application/json", 400},
		{"nested duplicate", "/", `{"name":"x","active":true,"future":{"a":1,"a":2}}`, "application/json", 400},
		{"unknown", "/", `{"name":"x","active":true,"x":1}`, "application/json", 400},
		{"missing", "/", `{"name":"x"}`, "application/json", 400},
		{"null", "/", `{"name":null,"active":true}`, "application/json", 400},
		{"inactive create", "/", `{"name":"x","active":false}`, "application/json", 201},
		{"multiple", "/", `{"name":"x","active":true}{}`, "application/json", 400},
		{"array", "/", `[]`, "application/json", 400},
		{"invalid utf8", "/", string([]byte{'{', '"', 'n', 'a', 'm', 'e', '"', ':', '"', 0xff, '"', '}'}), "application/json", 400},
		{"media", "/", `{"name":"x","active":true}`, "text/plain", 415},
		{"parameter", "/", `{"name":"x","active":true}`, "application/json; profile=x", 415},
		{"exact limit", "/", exact, "application/json", 201},
		{"too large", "/", exact + " ", "application/json", 413},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &categoryHTTPDouble{created: categories.Category{ID: 1}}
			r := categoryRequest("POST", tc.url, tc.body)
			r.Header.Set("Content-Type", tc.content)
			w := httptest.NewRecorder()
			categories.NewHandler(d).Create(w, r)
			if w.Code != tc.want {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if tc.want >= 400 && d.calls != 0 {
				t.Fatal("service called")
			}
		})
	}
}

func TestCategoryHandlerErrorsCanonicalIDsAndDeleteBody(t *testing.T) {
	for err, code := range map[error]string{categories.ErrCategoryNameConflict: "category_name_exists", categories.ErrCategoryInUse: "category_in_use", categories.ErrStaleCategory: "stale_category", categories.ErrCategoryNotFound: "not_found"} {
		d := &categoryHTTPDouble{err: err}
		r := categoryRequest("DELETE", "/", `{"expected_updated_at":"2026-09-10T12:00:00Z"}`)
		r.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		categories.NewHandler(d).Delete(w, r)
		if !strings.Contains(w.Body.String(), `"code":"`+code+`"`) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Body.String())
		}
	}
	for _, id := range []string{"01", "0", "-1", "abc", "9223372036854775808"} {
		d := &categoryHTTPDouble{}
		r := categoryRequest("DELETE", "/", `{"expected_updated_at":"2026-09-10T12:00:00Z"}`)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		categories.NewHandler(d).Delete(w, r)
		if w.Code != 400 || d.calls != 0 {
			t.Fatal(id)
		}
	}
	for _, body := range []string{"", `{}`, `{"expected_updated_at":null}`, `{"expected_updated_at":"bad"}`} {
		d := &categoryHTTPDouble{}
		r := categoryRequest("DELETE", "/", body)
		r.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		categories.NewHandler(d).Delete(w, r)
		if w.Code < 400 || d.calls != 0 {
			t.Fatal(body)
		}
	}
	d := &categoryHTTPDouble{err: errors.New("private SQL constraint")}
	w := httptest.NewRecorder()
	categories.NewHandler(d).List(w, categoryRequest("GET", "/", ""))
	if w.Code != 500 || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Body.String())
	}
}
