package subcategories_test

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
	"foodshop/api/internal/subcategories"
)

type subHTTPDouble struct {
	created, updated subcategories.Subcategory
	listed           []subcategories.Subcategory
	reordered        []subcategories.Subcategory
	err              error
	calls            int
	id, categoryID   int64
	name             string
	active           bool
	version          time.Time
	audience         catalogaudience.Audience
	ids              []int64
}

func (d *subHTTPDouble) Create(_ context.Context, audience catalogaudience.Audience, c int64, n string, a bool) (subcategories.Subcategory, error) {
	d.calls++
	d.audience = audience
	d.categoryID, d.name, d.active = c, n, a
	return d.created, d.err
}
func (d *subHTTPDouble) List(_ context.Context, audience catalogaudience.Audience) ([]subcategories.Subcategory, error) {
	d.calls++
	d.audience = audience
	return d.listed, d.err
}
func (d *subHTTPDouble) Update(_ context.Context, audience catalogaudience.Audience, id, c int64, n string, a bool, v time.Time) (subcategories.Subcategory, error) {
	d.calls++
	d.audience = audience
	d.id, d.categoryID, d.name, d.active, d.version = id, c, n, a, v
	return d.updated, d.err
}
func (d *subHTTPDouble) Delete(_ context.Context, audience catalogaudience.Audience, id int64, v time.Time) error {
	d.calls++
	d.audience = audience
	d.id, d.version = id, v
	return d.err
}
func (d *subHTTPDouble) Reorder(_ context.Context, audience catalogaudience.Audience, categoryID int64, ids []int64) ([]subcategories.Subcategory, error) {
	d.calls++
	d.audience, d.categoryID, d.ids = audience, categoryID, append([]int64(nil), ids...)
	return d.reordered, d.err
}
func subRequest(method, url, body string) *http.Request {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func TestSubcategoryHandlerReorder(t *testing.T) {
	d := &subHTTPDouble{reordered: []subcategories.Subcategory{{ID: 3, CategoryID: 9, Name: "C"}, {ID: 1, CategoryID: 9, Name: "A"}}}
	w := httptest.NewRecorder()
	subcategories.NewHandler(d).Reorder(w, subRequest("PUT", "/?customer_type=COMPANY", `{"category_id":"9","ids":["3","1"]}`))
	if w.Code != 200 || d.audience != catalogaudience.Company || d.categoryID != 9 || !strings.Contains(w.Body.String(), `"subcategories":[{"id":"3"`) {
		t.Fatalf("status=%d ids=%v body=%s", w.Code, d.ids, w.Body.String())
	}
	for _, body := range []string{`{}`, `{"category_id":"9","ids":[]}`, `{"category_id":"09","ids":["1"]}`, `{"category_id":"9","ids":["01"]}`, `{"category_id":"9","ids":["1","1"]}`} {
		d = &subHTTPDouble{err: subcategories.ErrInvalidSubcategoryOrder}
		w = httptest.NewRecorder()
		subcategories.NewHandler(d).Reorder(w, subRequest("PUT", "/", body))
		if w.Code != 400 {
			t.Fatalf("body=%s status=%d response=%s", body, w.Code, w.Body.String())
		}
	}
	d = &subHTTPDouble{err: subcategories.ErrSubcategoryOrderConflict}
	w = httptest.NewRecorder()
	subcategories.NewHandler(d).Reorder(w, subRequest("PUT", "/", `{"category_id":"9","ids":["1"]}`))
	if w.Code != 409 || !strings.Contains(w.Body.String(), `"code":"subcategory_order_conflict"`) {
		t.Fatal(w.Body.String())
	}
}

func TestSubcategoryHandlerContract(t *testing.T) {
	now := time.Date(2026, 9, 10, 12, 0, 0, 123000, time.UTC)
	d := &subHTTPDouble{listed: []subcategories.Subcategory{{ID: math.MaxInt64, CategoryID: math.MaxInt64, Name: "Frais", Active: true, CreatedAt: now, UpdatedAt: now}}}
	w := httptest.NewRecorder()
	subcategories.NewHandler(d).List(w, subRequest("GET", "/", ""))
	if w.Code != 200 || d.audience != catalogaudience.Individual || !strings.Contains(w.Body.String(), `"id":"9223372036854775807"`) || !strings.Contains(w.Body.String(), `"updated_at":"2026-09-10T12:00:00.000123Z"`) {
		t.Fatal(w.Body.String())
	}
	d = &subHTTPDouble{listed: []subcategories.Subcategory{}}
	w = httptest.NewRecorder()
	subcategories.NewHandler(d).List(w, subRequest("GET", "/?customer_type=COMPANY", ""))
	if w.Code != 200 || d.audience != catalogaudience.Company {
		t.Fatalf("Company audience not forwarded: status=%d audience=%q", w.Code, d.audience)
	}
	d = &subHTTPDouble{created: subcategories.Subcategory{ID: 8, CategoryID: 7, Name: "Frais", Active: true, CreatedAt: now, UpdatedAt: now}}
	w = httptest.NewRecorder()
	subcategories.NewHandler(d).Create(w, subRequest("POST", "/", `{"category_id":"7","name":" Frais ","active":true}`))
	if w.Code != 201 || d.categoryID != 7 || d.name != " Frais " {
		t.Fatal("create")
	}
	d = &subHTTPDouble{updated: subcategories.Subcategory{ID: 8, CategoryID: 9, Name: "Sec", Active: false, CreatedAt: now, UpdatedAt: now.Add(time.Microsecond)}}
	r := subRequest("PUT", "/", `{"category_id":"9","name":"Sec","active":false,"expected_updated_at":"2026-09-10T12:00:00.000123Z"}`)
	r.SetPathValue("id", "8")
	w = httptest.NewRecorder()
	subcategories.NewHandler(d).Update(w, r)
	if w.Code != 200 || d.categoryID != 9 || !d.version.Equal(now) {
		t.Fatal("update")
	}
	d = &subHTTPDouble{}
	r = subRequest("DELETE", "/", `{"expected_updated_at":"2026-09-10T12:00:00.000123Z"}`)
	r.SetPathValue("id", "8")
	w = httptest.NewRecorder()
	subcategories.NewHandler(d).Delete(w, r)
	if w.Code != 204 || d.calls != 1 || w.Body.Len() != 0 {
		t.Fatal("delete")
	}
}
func TestSubcategoryStrictJSONAndIDs(t *testing.T) {
	exact := `{"category_id":"1","name":"x","active":true}` + strings.Repeat(" ", 16*1024-len(`{"category_id":"1","name":"x","active":true}`))
	cases := []struct {
		name, url, body, ct string
		want                int
	}{{"query", "/?x=1", `{"category_id":"1","name":"x","active":true}`, "application/json", 400}, {"duplicate", "/", `{"category_id":"1","name":"x","name":"y","active":true}`, "application/json", 400}, {"unknown", "/", `{"category_id":"1","name":"x","active":true,"x":1}`, "application/json", 400}, {"bad id", "/", `{"category_id":"01","name":"x","active":true}`, "application/json", 400}, {"missing", "/", `{"category_id":"1","name":"x"}`, "application/json", 400}, {"null", "/", `{"category_id":null,"name":"x","active":true}`, "application/json", 400}, {"inactive", "/", `{"category_id":"1","name":"x","active":false}`, "application/json", 201}, {"multi", "/", `{"category_id":"1","name":"x","active":true}{}`, "application/json", 400}, {"media", "/", `{"category_id":"1","name":"x","active":true}`, "text/plain", 415}, {"exact", "/", exact, "application/json", 201}, {"large", "/", exact + " ", "application/json", 413}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &subHTTPDouble{created: subcategories.Subcategory{ID: 1}}
			r := subRequest("POST", tc.url, tc.body)
			r.Header.Set("Content-Type", tc.ct)
			w := httptest.NewRecorder()
			subcategories.NewHandler(d).Create(w, r)
			if w.Code != tc.want {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if tc.want >= 400 && d.calls != 0 {
				t.Fatal("service called")
			}
		})
	}
	for _, id := range []string{"01", "0", "-1", "abc", "9223372036854775808"} {
		d := &subHTTPDouble{}
		r := subRequest("DELETE", "/", `{"expected_updated_at":"2026-09-10T12:00:00Z"}`)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		subcategories.NewHandler(d).Delete(w, r)
		if w.Code != 400 || d.calls != 0 {
			t.Fatal(id)
		}
	}
}
func TestSubcategoryErrorsAndNoLeak(t *testing.T) {
	for err, code := range map[error]string{subcategories.ErrSubcategoryNameConflict: "subcategory_name_exists", subcategories.ErrSubcategoryInUse: "subcategory_in_use", subcategories.ErrStaleSubcategory: "stale_subcategory", subcategories.ErrParentCategoryInactive: "parent_category_inactive", subcategories.ErrSubcategoryNotFound: "not_found"} {
		d := &subHTTPDouble{err: err}
		r := subRequest("DELETE", "/", `{"expected_updated_at":"2026-09-10T12:00:00Z"}`)
		r.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		subcategories.NewHandler(d).Delete(w, r)
		if !strings.Contains(w.Body.String(), `"code":"`+code+`"`) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Body.String())
		}
	}
	d := &subHTTPDouble{err: errors.New("private SQL constraint")}
	w := httptest.NewRecorder()
	subcategories.NewHandler(d).List(w, subRequest("GET", "/", ""))
	if w.Code != 500 || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Body.String())
	}
}
