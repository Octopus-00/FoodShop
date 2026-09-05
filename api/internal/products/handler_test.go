package products_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/products"
	"foodshop/api/internal/sessions"
)

type handlerService struct {
	createIn                                                   products.CreateInput
	updateIn                                                   products.UpdateInput
	listIn                                                     products.ListInput
	id                                                         int64
	createOut, getOut, updateOut                               products.AdminProduct
	imageOut                                                   products.AdminProduct
	imageReadOut                                               products.ProductImage
	listOut                                                    products.ListResult
	createErr, getErr, listErr, updateErr, deleteErr           error
	imageErr, removeImageErr                                   error
	imageReadErr                                               error
	createCalls, getCalls, listCalls, updateCalls, deleteCalls int
	imageCalls, removeImageCalls                               int
	imageReadCalls                                             int
	imageID                                                    int64
	imageData                                                  []byte
}

func (s *handlerService) Create(_ context.Context, in products.CreateInput) (products.AdminProduct, error) {
	s.createCalls++
	s.createIn = in
	return s.createOut, s.createErr
}
func (s *handlerService) GetByID(_ context.Context, id int64) (products.AdminProduct, error) {
	s.getCalls++
	s.id = id
	return s.getOut, s.getErr
}
func (s *handlerService) List(_ context.Context, in products.ListInput) (products.ListResult, error) {
	s.listCalls++
	s.listIn = in
	return s.listOut, s.listErr
}
func (s *handlerService) Update(_ context.Context, id int64, in products.UpdateInput) (products.AdminProduct, error) {
	s.updateCalls++
	s.id = id
	s.updateIn = in
	return s.updateOut, s.updateErr
}
func (s *handlerService) Delete(_ context.Context, id int64) error {
	s.deleteCalls++
	s.id = id
	return s.deleteErr
}
func (s *handlerService) ReplaceImage(_ context.Context, id int64, source io.Reader) (products.AdminProduct, error) {
	s.imageCalls++
	s.imageID = id
	s.imageData, _ = io.ReadAll(source)
	return s.imageOut, s.imageErr
}
func (s *handlerService) RemoveImage(_ context.Context, id int64) error {
	s.removeImageCalls++
	s.imageID = id
	return s.removeImageErr
}
func (s *handlerService) GetImage(_ context.Context, id int64) (products.ProductImage, error) {
	s.imageReadCalls++
	s.imageID = id
	return s.imageReadOut, s.imageReadErr
}

func product() products.AdminProduct {
	detail := "d"
	return products.AdminProduct{Product: products.Product{ID: 9, Reference: "REF", Name: "Nom", Detail: &detail, CategoryID: 1, SubcategoryID: 2, PriceCents: 1200, Unit: "PIECE", TaxCategoryID: 3, MinimumStock: "1.000", Active: false, ImagePath: ptr("/secret/storage.jpg"), CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)}, CategoryName: "Cat", SubcategoryName: "Sub", TaxCategoryName: "TVA", TaxRate: "8.10", CurrentStock: "5.500"}
}
func ptr(v string) *string { return &v }
func validCreateJSON(active string) string {
	return `{"reference":"REF","name":"Nom","detail":null,"category_id":"1","subcategory_id":"2","price_cents":1200,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":"3","minimum_stock":"1.000","active":` + active + `,"initial_stock":"5.500"}`
}
func validUpdateJSON(active string) string {
	return `{"name":"Nom","detail":null,"category_id":"1","subcategory_id":"2","price_cents":1200,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":"3","minimum_stock":"1.000","active":` + active + `}`
}

// Le middleware réel est utilisé afin que le test ne puisse pas inventer la clé
// privée du contexte d'authentification.
type validator struct{ identity sessions.Identity }

func (v validator) Validate(context.Context, string) (sessions.Identity, error) {
	return v.identity, nil
}
func withIdentity(h http.Handler, id int64) http.Handler {
	return auth.RequireAuthentication(validator{sessions.Identity{UserID: id}}, auth.CookieConfig{LocalHTTP: true})(h)
}
func jsonRequest(method, target, body string) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}
func serveCreate(s *handlerService, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := jsonRequest(http.MethodPost, "/admin/products", body)
	r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "token"})
	withIdentity(http.HandlerFunc(products.NewHandler(s).Create), 42).ServeHTTP(w, r)
	return w
}

func TestHandlerCreate(t *testing.T) {
	for _, active := range []string{"true", "false"} {
		t.Run(active, func(t *testing.T) {
			s := &handlerService{createOut: product()}
			w := serveCreate(s, validCreateJSON(active))
			if w.Code != 201 || s.createCalls != 1 || s.createIn.CreatedBy == nil || *s.createIn.CreatedBy != 42 || s.createIn.Active != (active == "true") || w.Header().Get("Location") != "/admin/products/9" {
				t.Fatal("Create incorrect")
			}
		})
	}
	t.Run("charset", func(t *testing.T) {
		s := &handlerService{createOut: product()}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(validCreateJSON("true")))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "token"})
		withIdentity(http.HandlerFunc(products.NewHandler(s).Create), 42).ServeHTTP(w, r)
		if w.Code != http.StatusCreated || s.createCalls != 1 {
			t.Fatal("application/json avec charset refusé")
		}
	})
}
func TestHandlerCreateRejectsInvalidRequests(t *testing.T) {
	valid := validCreateJSON("true")
	cases := []struct {
		name, body, content string
		status              int
	}{
		{"active_absent", strings.Replace(valid, `,"active":true`, "", 1), "application/json", 400},
		{"created_by", strings.TrimSuffix(valid, "}") + `,"created_by":"42"}`, "application/json", 400},
		{"image_path", strings.TrimSuffix(valid, "}") + `,"image_path":"x"}`, "application/json", 400},
		{"unknown", strings.TrimSuffix(valid, "}") + `,"unexpected":1}`, "application/json", 400},
		{"malformed", "{", "application/json", 400}, {"empty", "", "application/json", 400}, {"second", valid + `{}`, "application/json", 400}, {"content_type", valid, "text/plain", 415},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &handlerService{}
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.content)
			r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "x"})
			withIdentity(http.HandlerFunc(products.NewHandler(s).Create), 42).ServeHTTP(w, r)
			if w.Code != tc.status || s.createCalls != 0 {
				t.Fatalf("status=%d calls=%d", w.Code, s.createCalls)
			}
		})
	}
}
func TestHandlerCreateErrorMappingAndNoLeak(t *testing.T) {
	secret := "postgres secret"
	for _, tc := range []struct {
		err    error
		status int
	}{{products.ValidationError{Field: "name", Reason: "bad"}, 400}, {products.ErrProductReferenceConflict, 409}, {errors.New(secret), 500}} {
		s := &handlerService{createErr: tc.err}
		w := serveCreate(s, validCreateJSON("true"))
		if w.Code != tc.status || strings.Contains(w.Body.String(), secret) {
			t.Fatal("mapping Create incorrect")
		}
	}
}

func TestHandlerGetByID(t *testing.T) {
	for _, tc := range []struct {
		id            string
		err           error
		status, calls int
	}{{"7", nil, 200, 1}, {"abc", nil, 400, 0}, {"0", nil, 400, 0}, {"-1", nil, 400, 0}, {"9223372036854775808", nil, 400, 0}, {"7", products.ErrProductNotFound, 404, 1}, {"7", errors.New("SECRET"), 500, 1}} {
		s := &handlerService{getOut: product(), getErr: tc.err}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue("id", tc.id)
		products.NewHandler(s).GetByID(w, r)
		if w.Code != tc.status || s.getCalls != tc.calls || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal("GetByID incorrect")
		}
	}
}

func TestHandlerList(t *testing.T) {
	cases := []struct {
		query  string
		status int
		want   products.ListInput
		calls  int
	}{{"", 200, products.ListInput{}, 1}, {"?page=2&limit=20", 200, products.ListInput{Page: 2, Limit: 20}, 1}, {"?q=%20abc%20", 200, products.ListInput{Search: " abc "}, 1}, {"?page=x", 400, products.ListInput{}, 0}, {"?limit=x", 400, products.ListInput{}, 0}, {"?limti=20", 400, products.ListInput{}, 0}, {"?page=1&page=2", 400, products.ListInput{}, 0}, {"?q=a&q=b", 400, products.ListInput{}, 0}}
	for _, tc := range cases {
		s := &handlerService{listOut: products.ListResult{Items: []products.AdminProduct{product()}, Total: 123}}
		w := httptest.NewRecorder()
		products.NewHandler(s).List(w, httptest.NewRequest(http.MethodGet, "/"+tc.query, nil))
		if w.Code != tc.status || s.listCalls != tc.calls || !reflect.DeepEqual(s.listIn, tc.want) {
			t.Fatalf("query %s incorrecte", tc.query)
		}
		if tc.status == 200 && !strings.Contains(w.Body.String(), `"page":`) {
			t.Fatal("enveloppe absente")
		}
		if tc.query == "" && (!strings.Contains(w.Body.String(), `"page":1`) || !strings.Contains(w.Body.String(), `"limit":80`) || !strings.Contains(w.Body.String(), `"total":123`)) {
			t.Fatal("pagination par défaut incorrecte")
		}
	}
	for _, tc := range []struct {
		err    error
		status int
	}{{products.ValidationError{Field: "page", Reason: "bad"}, 400}, {errors.New("SECRET"), 500}} {
		s := &handlerService{listErr: tc.err}
		w := httptest.NewRecorder()
		products.NewHandler(s).List(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != tc.status || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal("erreur List incorrecte")
		}
	}
}

func TestHandlerUpdate(t *testing.T) {
	s := &handlerService{updateOut: product()}
	w := httptest.NewRecorder()
	r := jsonRequest(http.MethodPut, "/", validUpdateJSON("false"))
	r.SetPathValue("id", "7")
	products.NewHandler(s).Update(w, r)
	if w.Code != 200 || s.updateCalls != 1 || s.id != 7 || s.updateIn.Active {
		t.Fatal("Update valide incorrect")
	}
	for _, field := range []string{`"reference":"R",`, `"image_path":"x",`, `"stock":"1",`, `"promotion":true,`} {
		s := &handlerService{}
		w := httptest.NewRecorder()
		r := jsonRequest(http.MethodPut, "/", "{"+field+strings.TrimPrefix(validUpdateJSON("true"), "{"))
		r.SetPathValue("id", "7")
		products.NewHandler(s).Update(w, r)
		if w.Code != 400 || s.updateCalls != 0 {
			t.Fatal("champ interdit accepté")
		}
	}
	for _, tc := range []struct {
		id, body string
		err      error
		status   int
	}{{"0", validUpdateJSON("true"), nil, 400}, {"7", strings.Replace(validUpdateJSON("true"), `,"active":true`, "", 1), nil, 400}, {"7", validUpdateJSON("true"), products.ValidationError{}, 400}, {"7", validUpdateJSON("true"), products.ErrProductNotFound, 404}, {"7", validUpdateJSON("true"), products.ErrProductReferenceConflict, 409}, {"7", validUpdateJSON("true"), products.ErrProductPricePromotionConflict, 409}, {"7", validUpdateJSON("true"), errors.New("SECRET"), 500}} {
		s := &handlerService{updateErr: tc.err}
		w := httptest.NewRecorder()
		r := jsonRequest(http.MethodPut, "/", tc.body)
		r.SetPathValue("id", tc.id)
		products.NewHandler(s).Update(w, r)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal("Update mapping incorrect")
		}
	}
}

func TestHandlerDelete(t *testing.T) {
	for _, tc := range []struct {
		id            string
		err           error
		status, calls int
	}{{"7", nil, 204, 1}, {"abc", nil, 400, 0}, {"7", products.ErrProductNotFound, 404, 1}, {"7", errors.New("SECRET"), 500, 1}} {
		s := &handlerService{deleteErr: tc.err}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodDelete, "/", nil)
		r.SetPathValue("id", tc.id)
		products.NewHandler(s).Delete(w, r)
		if w.Code != tc.status || s.deleteCalls != tc.calls || strings.Contains(w.Body.String(), "SECRET") || (tc.status == 204 && w.Body.Len() != 0) {
			t.Fatal("Delete incorrect")
		}
	}
}

func TestHandlerResponseContract(t *testing.T) {
	s := &handlerService{getOut: product()}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.SetPathValue("id", strconvInt(math.MaxInt64))
	s.getOut.ID = math.MaxInt64
	products.NewHandler(s).GetByID(w, r)
	var payload map[string]any
	if json.Unmarshal(w.Body.Bytes(), &payload) != nil {
		t.Fatal("JSON invalide")
	}
	p := payload["product"].(map[string]any)
	for _, key := range []string{"detail", "origin", "weight_kg", "unit_quantity", "unit_content_value", "unit_content_unit"} {
		if _, ok := p[key]; !ok {
			t.Fatal("champ null absent")
		}
	}
	if _, ok := p["image_path"]; ok || strings.Contains(w.Body.String(), "/secret/") || p["current_stock"] != "5.500" || p["tax_rate"] != "8.10" {
		t.Fatal("contrat réponse incorrect")
	}
	if p["image_url"] != "/admin/products/9223372036854775807/image" {
		t.Fatal("image_url calculée incorrectement")
	}
}
func strconvInt(v int64) string { return fmt.Sprintf("%d", v) }
