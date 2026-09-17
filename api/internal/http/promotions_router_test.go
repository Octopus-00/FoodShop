package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type promotionServiceDouble struct {
	state                          promotions.PromotionState
	getErr, upsertErr, deleteErr   error
	getCalls, upsertCalls, deletes int
	productID                      int64
}

type adminPromotionServiceDouble struct {
	listCalls, createCalls, updateCalls, disableCalls int
}

func (s *adminPromotionServiceDouble) List(context.Context, promotions.AdminListInput) (promotions.AdminListResult, error) {
	s.listCalls++
	return promotions.AdminListResult{}, nil
}

func (s *adminPromotionServiceDouble) Create(_ context.Context, input promotions.AdminCreateInput) (promotions.AdminPromotion, error) {
	s.createCalls++
	return promotions.AdminPromotion{Promotion: promotions.Promotion{ID: 1, ProductID: input.ProductID}}, nil
}

func (s *adminPromotionServiceDouble) Update(_ context.Context, id int64, _ promotions.AdminUpdateInput) (promotions.AdminPromotion, error) {
	s.updateCalls++
	return promotions.AdminPromotion{Promotion: promotions.Promotion{ID: id, ProductID: 12}}, nil
}

func (s *adminPromotionServiceDouble) Disable(context.Context, int64) error {
	s.disableCalls++
	return nil
}

func (s *promotionServiceDouble) GetByProductID(_ context.Context, productID int64) (promotions.PromotionState, error) {
	s.getCalls++
	s.productID = productID
	return s.state, s.getErr
}

func (s *promotionServiceDouble) Upsert(_ context.Context, input promotions.UpsertInput) (promotions.PromotionState, error) {
	s.upsertCalls++
	s.productID = input.ProductID
	return s.state, s.upsertErr
}

func (s *promotionServiceDouble) DeleteByProductID(_ context.Context, productID int64) error {
	s.deletes++
	s.productID = productID
	return s.deleteErr
}

func newPromotionRouter(service *promotionServiceDouble, validator *categorySessionDouble) *http.ServeMux {
	return newPromotionRouterWithAdmin(service, nil, validator)
}

func newPromotionRouterWithAdmin(service *promotionServiceDouble, admin promotions.AdminPromotionService, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	handler := promotions.NewHandler(service)
	if admin != nil {
		handler.WithAdminService(admin)
	}
	return NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		products.NewHandler(nil), handler, orders.NewHandler(nil), auth.RequireAuthentication(validator, config),
		auth.RequireMutationAuthentication(validator, config))
}

func promotionRouterRequest(method, path, csrf string, cookie bool, body string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie {
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if method == http.MethodPut || method == http.MethodPost || method == http.MethodPatch {
		request.Header.Set("Content-Type", "application/json")
	}
	return request
}

func TestRouterAdminPromotionRuntimeRoutesAndProtection(t *testing.T) {
	const createBody = `{"product_id":"12","promotional_price_net_cents":800,"minimum_quantity":3,"active":true,"starts_at":null,"ends_at":null}`
	const updateBody = `{"promotional_price_net_cents":700,"minimum_quantity":null,"active":true,"starts_at":null,"ends_at":null}`
	for _, test := range []struct {
		name, method, path, role, csrf, body string
		cookie                               bool
		wantStatus                           int
		wantCalls                            [4]int
	}{
		{"list_admin", http.MethodGet, "/admin/promotions", "ADMIN", "", "", true, http.StatusOK, [4]int{1, 0, 0, 0}},
		{"list_user", http.MethodGet, "/admin/promotions", "USER", "", "", true, http.StatusForbidden, [4]int{}},
		{"create_no_session", http.MethodPost, "/admin/promotions", "", "VALID_CSRF", createBody, false, http.StatusUnauthorized, [4]int{}},
		{"create_no_csrf", http.MethodPost, "/admin/promotions", "ADMIN", "", createBody, true, http.StatusForbidden, [4]int{}},
		{"create_employee", http.MethodPost, "/admin/promotions", "EMPLOYEE", "VALID_CSRF", createBody, true, http.StatusForbidden, [4]int{}},
		{"create_admin", http.MethodPost, "/admin/promotions", "ADMIN", "VALID_CSRF", createBody, true, http.StatusCreated, [4]int{0, 1, 0, 0}},
		{"update_admin", http.MethodPatch, "/admin/promotions/1", "ADMIN", "VALID_CSRF", updateBody, true, http.StatusOK, [4]int{0, 0, 1, 0}},
		{"disable_admin", http.MethodPost, "/admin/promotions/1/disable", "ADMIN", "VALID_CSRF", "", true, http.StatusNoContent, [4]int{0, 0, 0, 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			legacy := &promotionServiceDouble{}
			admin := &adminPromotionServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: test.role}}
			recorder := httptest.NewRecorder()
			newPromotionRouterWithAdmin(legacy, admin, validator).ServeHTTP(recorder,
				promotionRouterRequest(test.method, test.path, test.csrf, test.cookie, test.body))
			gotCalls := [4]int{admin.listCalls, admin.createCalls, admin.updateCalls, admin.disableCalls}
			if recorder.Code != test.wantStatus || gotCalls != test.wantCalls {
				t.Fatalf("status=%d calls=%v body=%s", recorder.Code, gotCalls, recorder.Body.String())
			}
		})
	}
}

const validPromotionBody = `{"price_cents":800,"active":true,"starts_at":null,"ends_at":null}`

func TestRouterPromotionsReadAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, role string
		cookie     bool
		sessionErr error
		status     int
		calls      int
	}{
		{"admin_no_csrf", "ADMIN", true, nil, 200, 1},
		{"user", "USER", true, nil, 403, 0},
		{"employee", "EMPLOYEE", true, nil, 403, 0},
		{"no_session", "", false, nil, 401, 0},
		{"invalid_session", "", true, sessions.ErrInvalidSession, 401, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &promotionServiceDouble{state: promotions.PromotionState{Promotion: promotions.Promotion{ID: 1, ProductID: 12}}}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: tc.role}, sessionErr: tc.sessionErr}
			recorder := httptest.NewRecorder()
			newPromotionRouter(service, validator).ServeHTTP(recorder,
				promotionRouterRequest(http.MethodGet, "/admin/products/12/promotion", "", tc.cookie, ""))
			if recorder.Code != tc.status || service.getCalls != tc.calls || validator.csrfCalls != 0 {
				t.Fatalf("status=%d get=%d csrf=%d", recorder.Code, service.getCalls, validator.csrfCalls)
			}
			if tc.calls == 1 && (service.productID != 12 || validator.validateCalls != 1) {
				t.Fatal("PathValue ou middleware GET incorrect")
			}
		})
	}
}

type headRecorder struct{ *httptest.ResponseRecorder }

func (w headRecorder) Write(payload []byte) (int, error) { return len(payload), nil }

func TestRouterPromotionsHEADUsesGETWithoutCSRF(t *testing.T) {
	service := &promotionServiceDouble{state: promotions.PromotionState{Promotion: promotions.Promotion{ID: 1, ProductID: 12}}}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: "ADMIN"}}
	base := httptest.NewRecorder()
	// Le serveur net/http appelle le Handler GET pour HEAD mais supprime ses
	// octets de réponse. Ce writer reproduit cette frontière sans ouvrir de port.
	w := headRecorder{ResponseRecorder: base}
	newPromotionRouter(service, validator).ServeHTTP(w,
		promotionRouterRequest(http.MethodHead, "/admin/products/12/promotion", "", true, ""))
	if base.Code != 200 || base.Body.Len() != 0 || service.getCalls != 1 || validator.csrfCalls != 0 || base.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("HEAD Promotions incorrect")
	}
}

func TestRouterPromotionsMutationPriority(t *testing.T) {
	for _, tc := range []struct {
		name, method, role, csrf string
		cookie                   bool
		sessionErr               error
		status, calls            int
		code                     string
	}{
		{"put_invalid_session_before_csrf", "PUT", "", "", true, sessions.ErrInvalidSession, 401, 0, "unauthorized"},
		{"put_no_session", "PUT", "", "", false, nil, 401, 0, "unauthorized"},
		{"put_no_csrf", "PUT", "ADMIN", "", true, nil, 403, 0, "csrf_invalid"},
		{"put_wrong_csrf", "PUT", "ADMIN", "WRONG", true, nil, 403, 0, "csrf_invalid"},
		{"put_user", "PUT", "USER", "VALID_CSRF", true, nil, 403, 0, "forbidden"},
		{"put_employee", "PUT", "EMPLOYEE", "VALID_CSRF", true, nil, 403, 0, "forbidden"},
		{"put_admin", "PUT", "ADMIN", "VALID_CSRF", true, nil, 200, 1, ""},
		{"delete_invalid_session_before_csrf", "DELETE", "", "", true, sessions.ErrInvalidSession, 401, 0, "unauthorized"},
		{"delete_no_csrf", "DELETE", "ADMIN", "", true, nil, 403, 0, "csrf_invalid"},
		{"delete_user", "DELETE", "USER", "VALID_CSRF", true, nil, 403, 0, "forbidden"},
		{"delete_employee", "DELETE", "EMPLOYEE", "VALID_CSRF", true, nil, 403, 0, "forbidden"},
		{"delete_admin", "DELETE", "ADMIN", "VALID_CSRF", true, nil, 204, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &promotionServiceDouble{state: promotions.PromotionState{Promotion: promotions.Promotion{ID: 1, ProductID: 12}}}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: tc.role}, sessionErr: tc.sessionErr}
			recorder := httptest.NewRecorder()
			body := ""
			if tc.method == http.MethodPut {
				body = validPromotionBody
			}
			newPromotionRouter(service, validator).ServeHTTP(recorder,
				promotionRouterRequest(tc.method, "/admin/products/12/promotion", tc.csrf, tc.cookie, body))
			calls := service.upsertCalls
			if tc.method == http.MethodDelete {
				calls = service.deletes
			}
			if recorder.Code != tc.status || calls != tc.calls {
				t.Fatalf("status=%d calls=%d", recorder.Code, calls)
			}
			if tc.calls == 1 && service.productID != 12 {
				t.Fatal("ProductID Router incorrect")
			}
			if tc.code != "" && !strings.Contains(recorder.Body.String(), `"code":"`+tc.code+`"`) {
				t.Fatal("priorité ou code public incorrect")
			}
		})
	}
}

func TestRouterPromotionsMethodsPathsAndScope(t *testing.T) {
	for _, tc := range []struct {
		method, path, allow string
		status              int
	}{
		{"POST", "/admin/products/12/promotion", "DELETE, GET, HEAD, PUT", 405},
		{"PATCH", "/admin/products/12/promotion", "DELETE, GET, HEAD, PUT", 405},
		{"GET", "/admin/products/12/promotion/", "", 404},
		{"GET", "/admin/products/12/promotion/unknown", "", 404},
		{"GET", "/products/12/promotion", "", 404},
		{"GET", "/promotions", "", 404},
		{"GET", "/public/promotions", "", 404},
		{"GET", "/shop/promotions", "", 404},
	} {
		service := &promotionServiceDouble{}
		validator := &categorySessionDouble{}
		recorder := httptest.NewRecorder()
		newPromotionRouter(service, validator).ServeHTTP(recorder, httptest.NewRequest(tc.method, tc.path, nil))
		if recorder.Code != tc.status || recorder.Header().Get("Allow") != tc.allow ||
			service.getCalls+service.upsertCalls+service.deletes != 0 || validator.validateCalls+validator.csrfCalls != 0 {
			t.Fatalf("%s %s: status=%d allow=%q", tc.method, tc.path, recorder.Code, recorder.Header().Get("Allow"))
		}
	}
}

func TestRouterHasNoPromotionCollectionBehindProductWildcard(t *testing.T) {
	service := &promotionServiceDouble{}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: "ADMIN"}}
	recorder := httptest.NewRecorder()
	newPromotionRouter(service, validator).ServeHTTP(recorder,
		promotionRouterRequest(http.MethodGet, "/admin/products/promotions", "", true, ""))
	if recorder.Code != 400 || service.getCalls+service.upsertCalls+service.deletes != 0 ||
		!strings.Contains(recorder.Body.String(), `"code":"invalid_request"`) {
		t.Fatal("le wildcard Product ne doit pas devenir une collection Promotions")
	}
}

func TestRouterPromotionsHandlerValidation(t *testing.T) {
	for _, tc := range []struct {
		name, path, body, contentType string
		status                        int
		calls                         int
	}{
		{"invalid_id", "/admin/products/01/promotion", "", "", 400, 0},
		{"wrong_content_type", "/admin/products/12/promotion", validPromotionBody, "text/plain", 415, 0},
		{"unknown_json", "/admin/products/12/promotion", `{"price_cents":800,"active":true,"starts_at":null,"ends_at":null,"foo":1}`, "application/json", 400, 0},
		{"timestamp_without_offset", "/admin/products/12/promotion", `{"price_cents":800,"active":true,"starts_at":"2026-09-10T08:00:00","ends_at":null}`, "application/json", 400, 0},
		{"timestamp_with_offset", "/admin/products/12/promotion", `{"price_cents":800,"active":true,"starts_at":"2026-09-10T08:00:00+02:00","ends_at":null}`, "application/json", 200, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &promotionServiceDouble{state: promotions.PromotionState{Promotion: promotions.Promotion{ID: 1, ProductID: 12}}}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: "ADMIN"}}
			request := promotionRouterRequest(http.MethodPut, tc.path, "VALID_CSRF", true, tc.body)
			request.Header.Set("Content-Type", tc.contentType)
			recorder := httptest.NewRecorder()
			newPromotionRouter(service, validator).ServeHTTP(recorder, request)
			if recorder.Code != tc.status || service.upsertCalls != tc.calls {
				t.Fatalf("status=%d calls=%d", recorder.Code, service.upsertCalls)
			}
		})
	}
}

func TestRouterPromotionsPreservesHandlerMappingsAndNoStore(t *testing.T) {
	private := errors.New("SENSITIVE_PROMOTION")
	for _, tc := range []struct {
		name, method string
		err          error
		status       int
	}{
		{"get_promotion_absent", "GET", promotions.ErrPromotionNotFound, 404},
		{"get_product_absent", "GET", promotions.ErrProductNotFound, 404},
		{"get_technical", "GET", private, 500},
		{"put_validation", "PUT", promotions.ValidationError{Field: "ends_at", Reason: "bad"}, 400},
		{"put_conflict", "PUT", promotions.ErrPromotionPriceConflict, 409},
		{"put_product_absent", "PUT", promotions.ErrProductNotFound, 404},
		{"delete_product_absent", "DELETE", promotions.ErrProductNotFound, 404},
		{"delete_technical", "DELETE", private, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &promotionServiceDouble{getErr: tc.err, upsertErr: tc.err, deleteErr: tc.err}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: "ADMIN"}}
			body, csrf := "", ""
			if tc.method == http.MethodPut {
				body, csrf = validPromotionBody, "VALID_CSRF"
			}
			if tc.method == http.MethodDelete {
				csrf = "VALID_CSRF"
			}
			recorder := httptest.NewRecorder()
			newPromotionRouter(service, validator).ServeHTTP(recorder,
				promotionRouterRequest(tc.method, "/admin/products/12/promotion", csrf, true, body))
			if recorder.Code != tc.status || recorder.Header().Get("Cache-Control") != "no-store" || strings.Contains(recorder.Body.String(), private.Error()) {
				t.Fatalf("mapping Router incorrect: status=%d body=%s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestRouterPromotionRoutePrecedence(t *testing.T) {
	promotionService := &promotionServiceDouble{state: promotions.PromotionState{Promotion: promotions.Promotion{ID: 1, ProductID: 12}}}
	productService := &productServiceDouble{}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: "ADMIN"}}
	config := auth.CookieConfig{LocalHTTP: true}
	router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		products.NewHandler(productService), promotions.NewHandler(promotionService), orders.NewHandler(nil),
		auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config))
	for _, tc := range []struct {
		path                 string
		productCalls, promos int
	}{
		{"/admin/products/12", 1, 0},
		{"/admin/products/12/promotion", 0, 1},
	} {
		productService.getCalls, promotionService.getCalls = 0, 0
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, promotionRouterRequest(http.MethodGet, tc.path, "", true, ""))
		if recorder.Code != 200 || productService.getCalls != tc.productCalls || promotionService.getCalls != tc.promos {
			t.Fatalf("précédence incorrecte pour %s", tc.path)
		}
	}
}
