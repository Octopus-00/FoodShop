package categories_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/categories"
)

type handlerServiceDouble struct {
	ctx          context.Context
	id           int64
	name         string
	active       bool
	createResult categories.Category
	listResult   []categories.Category
	updateResult categories.Category
	createErr    error
	listErr      error
	updateErr    error
	deleteErr    error
	createCalls  int
	listCalls    int
	updateCalls  int
	deleteCalls  int
}

func (s *handlerServiceDouble) Create(ctx context.Context, name string) (categories.Category, error) {
	s.ctx, s.name = ctx, name
	s.createCalls++
	return s.createResult, s.createErr
}
func (s *handlerServiceDouble) List(ctx context.Context) ([]categories.Category, error) {
	s.ctx = ctx
	s.listCalls++
	return s.listResult, s.listErr
}
func (s *handlerServiceDouble) Update(ctx context.Context, id int64, name string, active bool) (categories.Category, error) {
	s.ctx, s.id, s.name, s.active = ctx, id, name, active
	s.updateCalls++
	return s.updateResult, s.updateErr
}
func (s *handlerServiceDouble) Delete(ctx context.Context, id int64) error {
	s.ctx, s.id = ctx, id
	s.deleteCalls++
	return s.deleteErr
}

var _ categories.CategoryService = (*categories.Service)(nil)

func TestHandlerList(t *testing.T) {
	created := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	service := &handlerServiceDouble{listResult: []categories.Category{
		{ID: math.MaxInt64, Name: "Première", Active: true, CreatedAt: created, UpdatedAt: created},
		{ID: 2, Name: "Inactive", Active: false, CreatedAt: created, UpdatedAt: created},
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	body := &panicReader{}
	req := httptest.NewRequest(http.MethodGet, "/admin/categories", nil).WithContext(ctx)
	req.Body = body
	w := httptest.NewRecorder()
	categories.NewHandler(service).List(w, req)

	want := `{"categories":[{"id":"9223372036854775807","name":"Première","active":true},{"id":"2","name":"Inactive","active":false}]}` + "\n"
	if w.Code != http.StatusOK || w.Body.String() != want || service.listCalls != 1 || service.ctx != ctx || body.read {
		t.Fatal("List incorrect ou body lu")
	}
	assertJSONHeaders(t, w)
	if strings.Contains(w.Body.String(), "created_at") || strings.Contains(w.Body.String(), "updated_at") {
		t.Fatal("timestamp interne exposé")
	}
}

func TestHandlerListEmptyAndError(t *testing.T) {
	service := &handlerServiceDouble{listResult: make([]categories.Category, 0)}
	w := httptest.NewRecorder()
	categories.NewHandler(service).List(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != 200 || w.Body.String() != "{\"categories\":[]}\n" {
		t.Fatal("liste vide doit être []")
	}

	service = &handlerServiceDouble{listErr: errors.New("SENTINEL_SQL_PRIVATE")}
	w = httptest.NewRecorder()
	categories.NewHandler(service).List(w, httptest.NewRequest(http.MethodGet, "/", nil))
	assertError(t, w, 500, "internal_error", "Une erreur interne est survenue.")
	if strings.Contains(w.Body.String(), "SENTINEL") {
		t.Fatal("erreur technique exposée")
	}
}

func TestHandlerCreateSuccess(t *testing.T) {
	now := time.Now()
	result := categories.Category{ID: math.MaxInt64, Name: "Boissons", Active: true, CreatedAt: now, UpdatedAt: now}
	for _, contentType := range []string{"application/json", "application/json; charset=utf-8"} {
		t.Run(contentType, func(t *testing.T) {
			service := &handlerServiceDouble{createResult: result}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req := httptest.NewRequest(http.MethodPost, "/admin/categories", strings.NewReader(`{"name":"  Boissons  "}`)).WithContext(ctx)
			req.Header.Set("Content-Type", contentType)
			w := httptest.NewRecorder()
			categories.NewHandler(service).Create(w, req)
			if w.Code != 201 || service.createCalls != 1 || service.name != "  Boissons  " || service.ctx != ctx {
				t.Fatal("Create n'a pas transmis le nom ou contexte exact")
			}
			if w.Header().Get("Location") != "/admin/categories/9223372036854775807" {
				t.Fatal("Location incorrecte")
			}
			assertJSONHeaders(t, w)
			assertCategoryResponse(t, w.Body.String(), "9223372036854775807", "Boissons", true)
		})
	}
}

func TestHandlerCreateRequestErrors(t *testing.T) {
	valid := `{"name":"x"}`
	exact := valid + strings.Repeat(" ", 16*1024-len(valid))
	invalidUTF8 := string(append([]byte(`{"name":"`), 0xff, '"', '}'))
	for _, tc := range []struct {
		name, contentType, body, code string
		status                        int
		wantCall                      bool
	}{
		{"exact_limit", "application/json", exact, "", 201, true},
		{"missing_content_type", "", valid, "unsupported_media_type", 415, false},
		{"wrong_content_type", "text/plain", valid, "unsupported_media_type", 415, false},
		{"malformed_content_type", "application/json; charset", valid, "unsupported_media_type", 415, false},
		{"malformed_json", "application/json", `{"name":`, "invalid_request", 400, false},
		{"empty_object", "application/json", `{}`, "invalid_request", 400, false},
		{"missing_name", "application/json", `{"other":1}`, "invalid_request", 400, false},
		{"active_unknown", "application/json", `{"name":"x","active":true}`, "invalid_request", 400, false},
		{"unknown", "application/json", `{"name":"x","other":true}`, "invalid_request", 400, false},
		{"second_document", "application/json", valid + ` {}`, "invalid_request", 400, false},
		{"trailing", "application/json", valid + ` !`, "invalid_request", 400, false},
		{"array", "application/json", `[]`, "invalid_request", 400, false},
		{"null", "application/json", `null`, "invalid_request", 400, false},
		{"invalid_utf8", "application/json", invalidUTF8, "invalid_request", 400, false},
		{"too_large", "application/json", strings.Repeat(" ", 16*1024+1), "payload_too_large", 413, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &handlerServiceDouble{createResult: categories.Category{ID: 1, Name: "x", Active: true}}
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			w := httptest.NewRecorder()
			categories.NewHandler(service).Create(w, req)
			wantCalls := 0
			if tc.wantCall {
				wantCalls = 1
			}
			if w.Code != tc.status || service.createCalls != wantCalls {
				t.Fatal("statut ou appel service Create incorrect")
			}
			if tc.code != "" {
				assertErrorCode(t, w, tc.code)
			}
		})
	}
}

func TestHandlerCreateServiceErrors(t *testing.T) {
	for _, tc := range []struct {
		cause  error
		status int
		code   string
	}{
		{categories.ErrInvalidCategoryName, 400, "invalid_request"},
		{categories.ErrCategoryNameConflict, 409, "conflict"},
		{errors.New("SENTINEL_INDEX_PRIVATE"), 500, "internal_error"},
	} {
		service := &handlerServiceDouble{createErr: tc.cause}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		categories.NewHandler(service).Create(w, req)
		if w.Code != tc.status || service.createCalls != 1 {
			t.Fatal("mapping Create incorrect")
		}
		assertErrorCode(t, w, tc.code)
		if strings.Contains(w.Body.String(), "SENTINEL") {
			t.Fatal("détail Create exposé")
		}
	}
}

func TestHandlerUpdateIDs(t *testing.T) {
	invalid := []string{"", "0", "00", "01", "-1", "+1", " 1", "1 ", "1.0", "1e2", "abc", "9223372036854775808"}
	for _, id := range invalid {
		service := &handlerServiceDouble{}
		req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(strings.Repeat("x", 16*1024+1)))
		req.SetPathValue("id", id)
		w := httptest.NewRecorder()
		categories.NewHandler(service).Update(w, req)
		if w.Code != 400 || service.updateCalls != 0 {
			t.Fatalf("ID invalide accepté : %q", id)
		}
	}
	for _, id := range []string{"1", "12", "9223372036854775807"} {
		service := &handlerServiceDouble{updateResult: categories.Category{ID: 1, Name: "x", Active: true}}
		req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"x","active":true}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("id", id)
		w := httptest.NewRecorder()
		categories.NewHandler(service).Update(w, req)
		if w.Code != 200 || service.updateCalls != 1 {
			t.Fatalf("ID valide refusé : %q", id)
		}
	}
}

func TestHandlerUpdateRequestAndSuccess(t *testing.T) {
	for _, tc := range []struct {
		name, body, contentType string
		active                  bool
		status                  int
	}{
		{"active_true", `{"name":" raw ","active":true}`, "application/json", true, 200},
		{"active_false", `{"name":" raw ","active":false}`, "application/json; charset=utf-8", false, 200},
		{"name_absent", `{"active":true}`, "application/json", false, 400},
		{"active_absent", `{"name":"x"}`, "application/json", false, 400},
		{"unknown", `{"name":"x","active":true,"other":1}`, "application/json", false, 400},
		{"invalid_json", `{`, "application/json", false, 400},
		{"second_json", `{"name":"x","active":true}{}`, "application/json", false, 400},
		{"invalid_utf8", string([]byte{'{', '"', 'n', 'a', 'm', 'e', '"', ':', '"', 0xff, '"', ',', '"', 'a', 'c', 't', 'i', 'v', 'e', '"', ':', 't', 'r', 'u', 'e', '}'}), "application/json", false, 400},
		{"missing_content_type", `{"name":"x","active":true}`, "", false, 415},
		{"too_large", strings.Repeat("x", 16*1024+1), "application/json", false, 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &handlerServiceDouble{updateResult: categories.Category{ID: 12, Name: "raw", Active: tc.active}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(tc.body)).WithContext(ctx)
			req.SetPathValue("id", "12")
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			w := httptest.NewRecorder()
			categories.NewHandler(service).Update(w, req)
			if w.Code != tc.status {
				t.Fatal("statut Update incorrect")
			}
			if tc.status == 200 {
				if service.updateCalls != 1 || service.ctx != ctx || service.id != 12 || service.name != " raw " || service.active != tc.active {
					t.Fatal("paramètres Update transformés")
				}
				assertCategoryResponse(t, w.Body.String(), "12", "raw", tc.active)
			} else if service.updateCalls != 0 {
				t.Fatal("service Update appelé après requête invalide")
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
		{categories.ErrInvalidCategoryName, 400, "invalid_request"},
		{categories.ErrCategoryNotFound, 404, "not_found"},
		{categories.ErrCategoryNameConflict, 409, "conflict"},
		{errors.New("SENTINEL_SQLSTATE_PRIVATE"), 500, "internal_error"},
	} {
		service := &handlerServiceDouble{updateErr: tc.cause}
		req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"x","active":false}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("id", "7")
		w := httptest.NewRecorder()
		categories.NewHandler(service).Update(w, req)
		if w.Code != tc.status || service.updateCalls != 1 {
			t.Fatal("mapping Update incorrect")
		}
		assertErrorCode(t, w, tc.code)
		if strings.Contains(w.Body.String(), "SENTINEL") {
			t.Fatal("détail Update exposé")
		}
	}
}

func TestHandlerDelete(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := &handlerServiceDouble{}
	body := &panicReader{}
	req := httptest.NewRequest(http.MethodDelete, "/", nil).WithContext(ctx)
	req.SetPathValue("id", "9223372036854775807")
	req.Body = body
	w := httptest.NewRecorder()
	categories.NewHandler(service).Delete(w, req)
	if w.Code != 204 || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "" || w.Header().Get("Cache-Control") != "no-store" || body.read {
		t.Fatal("réponse Delete ou lecture body incorrecte")
	}
	if service.deleteCalls != 1 || service.id != math.MaxInt64 || service.ctx != ctx {
		t.Fatal("id, contexte ou appel Delete incorrect")
	}
}

func TestHandlerDeleteErrors(t *testing.T) {
	for _, invalid := range []string{"", "0", "01", "-1", "+1", "abc", "9223372036854775808"} {
		service := &handlerServiceDouble{}
		req := httptest.NewRequest(http.MethodDelete, "/", strings.NewReader("ignored"))
		req.SetPathValue("id", invalid)
		w := httptest.NewRecorder()
		categories.NewHandler(service).Delete(w, req)
		if w.Code != 400 || service.deleteCalls != 0 {
			t.Fatal("Delete ID invalide incorrect")
		}
	}
	for _, tc := range []struct {
		cause  error
		status int
		code   string
	}{
		{categories.ErrCategoryNotFound, 404, "not_found"},
		{categories.ErrCategoryInUse, 409, "conflict"},
		{errors.New("SENTINEL_FK_PRIVATE"), 500, "internal_error"},
	} {
		service := &handlerServiceDouble{deleteErr: tc.cause}
		req := httptest.NewRequest(http.MethodDelete, "/", strings.NewReader(`{"ignored":true}`))
		req.SetPathValue("id", "9")
		w := httptest.NewRecorder()
		categories.NewHandler(service).Delete(w, req)
		if w.Code != tc.status || service.deleteCalls != 1 {
			t.Fatal("mapping Delete incorrect")
		}
		assertErrorCode(t, w, tc.code)
		if strings.Contains(w.Body.String(), "SENTINEL") {
			t.Fatal("détail Delete exposé")
		}
	}
}

type panicReader struct{ read bool }

func (r *panicReader) Read([]byte) (int, error) {
	r.read = true
	return 0, errors.New("body must not be read")
}
func (r *panicReader) Close() error { return nil }

func assertJSONHeaders(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("headers JSON incorrects")
	}
}

func assertErrorCode(t *testing.T, w *httptest.ResponseRecorder, code string) {
	t.Helper()
	assertJSONHeaders(t, w)
	var got struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Error.Code != code {
		t.Fatal("code d'erreur incorrect")
	}
}

func assertError(t *testing.T, w *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()
	if w.Code != status {
		t.Fatal("statut d'erreur incorrect")
	}
	assertJSONHeaders(t, w)
	want := `{"error":{"code":"` + code + `","message":"` + message + `"}}` + "\n"
	if w.Body.String() != want {
		t.Fatal("JSON d'erreur incorrect")
	}
}

func assertCategoryResponse(t *testing.T, body, id, name string, active bool) {
	t.Helper()
	var got map[string]any
	decoder := json.NewDecoder(strings.NewReader(body))
	if decoder.Decode(&got) != nil {
		t.Fatal("réponse catégorie invalide")
	}
	category, ok := got["category"].(map[string]any)
	if !ok || category["id"] != id || category["name"] != name || category["active"] != active || len(category) != 3 {
		t.Fatal("DTO catégorie incorrect")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF || !reflect.DeepEqual([]string{"category"}, mapKeys(got)) {
		t.Fatal("champ de réponse inattendu")
	}
}

func mapKeys(value map[string]any) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	return keys
}
