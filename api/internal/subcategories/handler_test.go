package subcategories_test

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
	"testing"
	"time"

	"foodshop/api/internal/subcategories"
)

type handlerServiceDouble struct {
	ctx          context.Context
	categoryID   int64
	id           int64
	name         string
	active       bool
	createResult subcategories.Subcategory
	listResult   []subcategories.Subcategory
	updateResult subcategories.Subcategory
	createErr    error
	listErr      error
	updateErr    error
	deleteErr    error
	createCalls  int
	listCalls    int
	updateCalls  int
	deleteCalls  int
}

func (s *handlerServiceDouble) Create(ctx context.Context, categoryID int64, name string) (subcategories.Subcategory, error) {
	s.ctx, s.categoryID, s.name = ctx, categoryID, name
	s.createCalls++
	return s.createResult, s.createErr
}
func (s *handlerServiceDouble) List(ctx context.Context) ([]subcategories.Subcategory, error) {
	s.ctx = ctx
	s.listCalls++
	return s.listResult, s.listErr
}
func (s *handlerServiceDouble) Update(ctx context.Context, id int64, name string, active bool) (subcategories.Subcategory, error) {
	s.ctx, s.id, s.name, s.active = ctx, id, name, active
	s.updateCalls++
	return s.updateResult, s.updateErr
}
func (s *handlerServiceDouble) Delete(ctx context.Context, id int64) error {
	s.ctx, s.id = ctx, id
	s.deleteCalls++
	return s.deleteErr
}

var _ subcategories.SubcategoryService = (*subcategories.Service)(nil)

func TestHandlerList(t *testing.T) {
	now := time.Now()
	service := &handlerServiceDouble{listResult: []subcategories.Subcategory{
		{ID: math.MaxInt64, CategoryID: 4, Name: "Frais", Active: true, CreatedAt: now, UpdatedAt: now},
		{ID: 2, CategoryID: math.MaxInt64, Name: "Inactive", Active: false, CreatedAt: now, UpdatedAt: now},
	}}
	ctx := context.Background()
	body := &panicReader{}
	req := httptest.NewRequest(http.MethodGet, "/admin/subcategories", nil).WithContext(ctx)
	req.Body = body
	w := httptest.NewRecorder()
	subcategories.NewHandler(service).List(w, req)
	want := `{"subcategories":[{"id":"9223372036854775807","category_id":"4","name":"Frais","active":true},{"id":"2","category_id":"9223372036854775807","name":"Inactive","active":false}]}` + "\n"
	if w.Code != 200 || w.Body.String() != want || service.listCalls != 1 || service.ctx != ctx || body.read {
		t.Fatal("List, ordre, contexte ou lecture body incorrect")
	}
	assertSubcategoryJSONHeaders(t, w)
	if strings.Contains(w.Body.String(), "created_at") || strings.Contains(w.Body.String(), "updated_at") {
		t.Fatal("timestamp interne exposé")
	}
}

func TestHandlerListEmptyAndError(t *testing.T) {
	service := &handlerServiceDouble{listResult: make([]subcategories.Subcategory, 0)}
	w := httptest.NewRecorder()
	subcategories.NewHandler(service).List(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != 200 || w.Body.String() != "{\"subcategories\":[]}\n" {
		t.Fatal("liste vide doit être []")
	}

	service = &handlerServiceDouble{listErr: errors.New("SENTINEL_PRIVATE_LIST")}
	w = httptest.NewRecorder()
	subcategories.NewHandler(service).List(w, httptest.NewRequest(http.MethodGet, "/", nil))
	assertSubcategoryError(t, w, 500, "internal_error", "Une erreur interne est survenue.")
	if strings.Contains(w.Body.String(), "SENTINEL") {
		t.Fatal("erreur technique List exposée")
	}
}

func TestHandlerCreateSuccess(t *testing.T) {
	result := subcategories.Subcategory{ID: 25, CategoryID: math.MaxInt64, Name: "Frais", Active: true}
	for _, contentType := range []string{"application/json", "application/json; charset=utf-8"} {
		t.Run(contentType, func(t *testing.T) {
			service := &handlerServiceDouble{createResult: result}
			ctx := context.Background()
			req := httptest.NewRequest(http.MethodPost, "/admin/subcategories", strings.NewReader(`{"category_id":"9223372036854775807","name":"  Frais  "}`)).WithContext(ctx)
			req.Header.Set("Content-Type", contentType)
			w := httptest.NewRecorder()
			subcategories.NewHandler(service).Create(w, req)
			if w.Code != 201 || service.createCalls != 1 || service.categoryID != math.MaxInt64 || service.name != "  Frais  " || service.ctx != ctx {
				t.Fatal("Create n'a pas transmis categoryID, nom brut ou contexte")
			}
			if w.Header().Get("Location") != "/admin/subcategories/25" {
				t.Fatal("Location incorrecte")
			}
			assertSubcategoryResponse(t, w.Body.Bytes(), "25", "9223372036854775807", "Frais", true)
			assertSubcategoryJSONHeaders(t, w)
		})
	}
}

func TestHandlerCreateRequestErrors(t *testing.T) {
	valid := `{"category_id":"1","name":"x"}`
	exact := valid + strings.Repeat(" ", 16*1024-len(valid))
	invalidUTF8 := string(append([]byte(`{"category_id":"1","name":"`), 0xff, '"', '}'))
	for _, tc := range []struct {
		name, contentType, body, code string
		status                        int
		wantCall                      bool
	}{
		{"exact_limit", "application/json", exact, "", 201, true},
		{"missing_content_type", "", valid, "unsupported_media_type", 415, false},
		{"text", "text/plain", valid, "unsupported_media_type", 415, false},
		{"malformed_media", "application/json; charset", valid, "unsupported_media_type", 415, false},
		{"invalid_json", "application/json", `{`, "invalid_request", 400, false},
		{"unknown", "application/json", `{"category_id":"1","name":"x","other":1}`, "invalid_request", 400, false},
		{"active_unknown", "application/json", `{"category_id":"1","name":"x","active":true}`, "invalid_request", 400, false},
		{"second", "application/json", valid + `{}`, "invalid_request", 400, false},
		{"garbage", "application/json", valid + `!`, "invalid_request", 400, false},
		{"array", "application/json", `[]`, "invalid_request", 400, false},
		{"invalid_utf8", "application/json", invalidUTF8, "invalid_request", 400, false},
		{"too_large", "application/json", strings.Repeat(" ", 16*1024+1), "payload_too_large", 413, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &handlerServiceDouble{createResult: subcategories.Subcategory{ID: 1, CategoryID: 1, Name: "x", Active: true}}
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			w := httptest.NewRecorder()
			subcategories.NewHandler(service).Create(w, req)
			wantCalls := 0
			if tc.wantCall {
				wantCalls = 1
			}
			if w.Code != tc.status || service.createCalls != wantCalls {
				t.Fatal("statut ou appel Create incorrect")
			}
			if tc.code != "" {
				assertSubcategoryErrorCode(t, w, tc.code)
			}
		})
	}
}

func TestHandlerCreateCategoryIDs(t *testing.T) {
	for _, id := range []string{"1", "12", "9223372036854775807"} {
		service := &handlerServiceDouble{createResult: subcategories.Subcategory{ID: 1, CategoryID: 1, Name: "x", Active: true}}
		req := validCreateRequest(id)
		w := httptest.NewRecorder()
		subcategories.NewHandler(service).Create(w, req)
		if w.Code != 201 || service.createCalls != 1 {
			t.Fatalf("category_id valide refusé : %q", id)
		}
	}
	for _, id := range []string{"", "0", "00", "01", "-1", "+1", "1.0", "1e2", " 1", "1 ", "abc", "9223372036854775808"} {
		service := &handlerServiceDouble{}
		w := httptest.NewRecorder()
		subcategories.NewHandler(service).Create(w, validCreateRequest(id))
		if w.Code != 400 || service.createCalls != 0 {
			t.Fatalf("category_id invalide accepté : %q", id)
		}
	}
}

func TestHandlerCreateServiceErrors(t *testing.T) {
	for _, tc := range []struct {
		cause  error
		status int
		code   string
	}{
		{subcategories.ErrInvalidSubcategoryName, 400, "invalid_request"},
		{subcategories.ErrParentCategoryNotFound, 404, "not_found"},
		{subcategories.ErrSubcategoryNameConflict, 409, "conflict"},
		{errors.New("SENTINEL_PRIVATE_CREATE"), 500, "internal_error"},
	} {
		service := &handlerServiceDouble{createErr: tc.cause}
		w := httptest.NewRecorder()
		subcategories.NewHandler(service).Create(w, validCreateRequest("4"))
		if w.Code != tc.status || service.createCalls != 1 {
			t.Fatal("mapping Create incorrect")
		}
		assertSubcategoryErrorCode(t, w, tc.code)
		if strings.Contains(w.Body.String(), "SENTINEL") {
			t.Fatal("détail Create exposé")
		}
	}
}

func TestHandlerUpdateIDsBeforeBody(t *testing.T) {
	for _, id := range []string{"", "0", "00", "01", "-1", "+1", "1.0", "1e2", " 1", "1 ", "abc", "9223372036854775808"} {
		service := &handlerServiceDouble{}
		body := &panicReader{}
		req := httptest.NewRequest(http.MethodPut, "/", nil)
		req.Body = body
		req.SetPathValue("id", id)
		w := httptest.NewRecorder()
		subcategories.NewHandler(service).Update(w, req)
		if w.Code != 400 || service.updateCalls != 0 || body.read {
			t.Fatalf("ID invalide accepté ou body lu : %q", id)
		}
	}
}

func TestHandlerUpdateValidIDs(t *testing.T) {
	for _, id := range []string{"1", "12", "9223372036854775807"} {
		service := &handlerServiceDouble{updateResult: subcategories.Subcategory{ID: 1, CategoryID: 4, Name: "x", Active: true}}
		req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"x","active":true}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("id", id)
		w := httptest.NewRecorder()
		subcategories.NewHandler(service).Update(w, req)
		if w.Code != 200 || service.updateCalls != 1 || strconv.FormatInt(service.id, 10) != id {
			t.Fatalf("ID Update valide refusé ou transformé : %q", id)
		}
	}
}

func TestHandlerUpdateRequests(t *testing.T) {
	invalidUTF8 := string([]byte{'{', '"', 'n', 'a', 'm', 'e', '"', ':', '"', 0xff, '"', ',', '"', 'a', 'c', 't', 'i', 'v', 'e', '"', ':', 't', 'r', 'u', 'e', '}'})
	for _, tc := range []struct {
		name, body, contentType string
		active                  bool
		status                  int
	}{
		{"true", `{"name":" raw ","active":true}`, "application/json", true, 200},
		{"false", `{"name":" raw ","active":false}`, "application/json; charset=utf-8", false, 200},
		{"name_absent", `{"active":true}`, "application/json", false, 400},
		{"active_absent", `{"name":"x"}`, "application/json", false, 400},
		{"category_id", `{"name":"x","active":true,"category_id":"4"}`, "application/json", false, 400},
		{"unknown", `{"name":"x","active":true,"other":1}`, "application/json", false, 400},
		{"no_content_type", `{"name":"x","active":true}`, "", false, 415},
		{"invalid_utf8", invalidUTF8, "application/json", false, 400},
		{"second", `{"name":"x","active":true}{}`, "application/json", false, 400},
		{"garbage", `{"name":"x","active":true}!`, "application/json", false, 400},
		{"too_large", strings.Repeat("x", 16*1024+1), "application/json", false, 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &handlerServiceDouble{updateResult: subcategories.Subcategory{ID: 12, CategoryID: 4, Name: "raw", Active: tc.active}}
			ctx := context.Background()
			req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(tc.body)).WithContext(ctx)
			req.SetPathValue("id", "12")
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			w := httptest.NewRecorder()
			subcategories.NewHandler(service).Update(w, req)
			if w.Code != tc.status {
				t.Fatal("statut Update incorrect")
			}
			if tc.status == 200 {
				if service.updateCalls != 1 || service.id != 12 || service.name != " raw " || service.active != tc.active || service.ctx != ctx {
					t.Fatal("paramètres Update transformés")
				}
				assertSubcategoryResponse(t, w.Body.Bytes(), "12", "4", "raw", tc.active)
			} else if service.updateCalls != 0 {
				t.Fatal("service appelé après Update invalide")
			}
		})
	}
}

func TestHandlerUpdateServiceErrors(t *testing.T) {
	for _, tc := range []struct {
		cause  error
		status int
		code   string
	}{
		{subcategories.ErrInvalidSubcategoryName, 400, "invalid_request"},
		{subcategories.ErrSubcategoryNotFound, 404, "not_found"},
		{subcategories.ErrSubcategoryNameConflict, 409, "conflict"},
		{errors.New("SENTINEL_PRIVATE_UPDATE"), 500, "internal_error"},
	} {
		service := &handlerServiceDouble{updateErr: tc.cause}
		req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"x","active":false}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("id", "7")
		w := httptest.NewRecorder()
		subcategories.NewHandler(service).Update(w, req)
		if w.Code != tc.status || service.updateCalls != 1 {
			t.Fatal("mapping Update incorrect")
		}
		assertSubcategoryErrorCode(t, w, tc.code)
		if strings.Contains(w.Body.String(), "SENTINEL") {
			t.Fatal("détail Update exposé")
		}
	}
}

func TestHandlerDelete(t *testing.T) {
	service := &handlerServiceDouble{}
	ctx := context.Background()
	body := &panicReader{}
	req := httptest.NewRequest(http.MethodDelete, "/", nil).WithContext(ctx)
	req.SetPathValue("id", "9223372036854775807")
	req.Header.Set("Content-Type", "text/plain")
	req.Body = body
	w := httptest.NewRecorder()
	subcategories.NewHandler(service).Delete(w, req)
	if w.Code != 204 || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "" || w.Header().Get("Cache-Control") != "no-store" || body.read || service.id != math.MaxInt64 || service.ctx != ctx || service.deleteCalls != 1 {
		t.Fatal("Delete succès, body, headers ou appel incorrect")
	}
}

func TestHandlerDeleteErrors(t *testing.T) {
	for _, id := range []string{"", "0", "01", "-1", "+1", "abc", "9223372036854775808"} {
		service := &handlerServiceDouble{}
		req := httptest.NewRequest(http.MethodDelete, "/", strings.NewReader("ignored"))
		req.SetPathValue("id", id)
		w := httptest.NewRecorder()
		subcategories.NewHandler(service).Delete(w, req)
		if w.Code != 400 || service.deleteCalls != 0 {
			t.Fatal("ID Delete invalide accepté")
		}
	}
	for _, tc := range []struct {
		cause  error
		status int
		code   string
	}{
		{subcategories.ErrSubcategoryNotFound, 404, "not_found"},
		{subcategories.ErrSubcategoryInUse, 409, "conflict"},
		{errors.New("SENTINEL_PRIVATE_DELETE"), 500, "internal_error"},
	} {
		service := &handlerServiceDouble{deleteErr: tc.cause}
		req := httptest.NewRequest(http.MethodDelete, "/", strings.NewReader("ignored"))
		req.SetPathValue("id", "9")
		w := httptest.NewRecorder()
		subcategories.NewHandler(service).Delete(w, req)
		if w.Code != tc.status || service.deleteCalls != 1 {
			t.Fatal("mapping Delete incorrect")
		}
		assertSubcategoryErrorCode(t, w, tc.code)
		if strings.Contains(w.Body.String(), "SENTINEL") {
			t.Fatal("détail Delete exposé")
		}
	}
}

func validCreateRequest(categoryID string) *http.Request {
	body, _ := json.Marshal(map[string]string{"category_id": categoryID, "name": "x"})
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	return req
}

type panicReader struct{ read bool }

func (r *panicReader) Read([]byte) (int, error) {
	r.read = true
	return 0, errors.New("body must not be read")
}
func (r *panicReader) Close() error { return nil }

func assertSubcategoryJSONHeaders(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("headers JSON incorrects")
	}
}

func assertSubcategoryErrorCode(t *testing.T, w *httptest.ResponseRecorder, code string) {
	t.Helper()
	assertSubcategoryJSONHeaders(t, w)
	var got struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Error.Code != code {
		t.Fatal("code d'erreur incorrect")
	}
}

func assertSubcategoryError(t *testing.T, w *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()
	if w.Code != status {
		t.Fatal("statut d'erreur incorrect")
	}
	assertSubcategoryJSONHeaders(t, w)
	want := `{"error":{"code":"` + code + `","message":"` + message + `"}}` + "\n"
	if w.Body.String() != want {
		t.Fatal("JSON d'erreur incorrect")
	}
}

func assertSubcategoryResponse(t *testing.T, body []byte, id, categoryID, name string, active bool) {
	t.Helper()
	var got struct {
		Subcategory map[string]any `json:"subcategory"`
	}
	if json.Unmarshal(body, &got) != nil || len(got.Subcategory) != 4 || got.Subcategory["id"] != id || got.Subcategory["category_id"] != categoryID || got.Subcategory["name"] != name || got.Subcategory["active"] != active {
		t.Fatal("DTO sous-catégorie incorrect")
	}
	if strings.Contains(string(body), "created_at") || strings.Contains(string(body), "updated_at") {
		t.Fatal("timestamp exposé")
	}
}

var _ io.Reader = (*panicReader)(nil)
