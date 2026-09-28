package promotions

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

	"foodshop/api/internal/catalogaudience"
)

type promotionServiceDouble struct {
	getState    PromotionState
	getErr      error
	upsertState PromotionState
	upsertErr   error
	deleteErr   error
	getCalls    int
	upsertCalls int
	deleteCalls int
	ctx         context.Context
	productID   int64
	input       UpsertInput
}

type adminPromotionServiceDouble struct {
	createCalls  int
	updateCalls  int
	createInput  AdminCreateInput
	updateInput  AdminUpdateInput
	createResult AdminPromotion
	updateResult AdminPromotion
	createErr    error
	updateErr    error
	listResult   AdminListResult
	listCalls    int
	listInput    AdminListInput
}

func (s *adminPromotionServiceDouble) List(_ context.Context, input AdminListInput) (AdminListResult, error) {
	s.listCalls++
	s.listInput = input
	return s.listResult, nil
}

func (s *adminPromotionServiceDouble) Create(_ context.Context, input AdminCreateInput) (AdminPromotion, error) {
	s.createCalls++
	s.createInput = input
	return s.createResult, s.createErr
}

func (s *adminPromotionServiceDouble) Update(_ context.Context, _ int64, input AdminUpdateInput) (AdminPromotion, error) {
	s.updateCalls++
	s.updateInput = input
	return s.updateResult, s.updateErr
}

func (*adminPromotionServiceDouble) Disable(context.Context, int64) error { return nil }

// Les tables de transport couvrent les deux contrats Admin et legacy, notamment JSON strict et
// seuil optionnel, sans confondre absence de Promotion et Promotion inactive.
func TestAdminPromotionListIncludesPublicationWithoutPromotion(t *testing.T) {
	service := &adminPromotionServiceDouble{listResult: AdminListResult{Items: []AdminPromotionListItem{{
		ProductID: 9007199254740993, ProductReference: "REF", ProductName: "Produit",
		CategoryName: "Catégorie", SubcategoryName: "Sous-catégorie", NormalPriceCents: 500,
		Status: PromotionStatusNone,
	}}, Total: 1}}
	recorder := httptest.NewRecorder()
	NewHandler(&promotionServiceDouble{}).WithAdminService(service).ListAdmin(recorder,
		httptest.NewRequest(http.MethodGet, "/admin/promotions?page=1&limit=40&q=REF", nil))
	if recorder.Code != http.StatusOK || service.listCalls != 1 || service.listInput.Search != "REF" {
		t.Fatalf("liste Admin incorrecte: status=%d calls=%d body=%s", recorder.Code, service.listCalls, recorder.Body.String())
	}
	var response adminPromotionPageDTO
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || len(response.Items) != 1 {
		t.Fatalf("réponse liste invalide: %v body=%s", err, recorder.Body.String())
	}
	item := response.Items[0]
	if item.ProductID != "9007199254740993" || item.PromotionID != nil || item.PromotionalPriceCents != nil ||
		item.Active != nil || item.Status != PromotionStatusNone || item.CategoryName != "Catégorie" || item.SubcategoryName != "Sous-catégorie" {
		t.Fatalf("publication sans promotion mal projetée: %+v", item)
	}
}

func TestAdminPromotionDTOsExposeStandardAndThresholdMinimums(t *testing.T) {
	minimum := int32(3)
	standard := toAdminPromotionDTO(AdminPromotion{Promotion: Promotion{ID: 1, ProductID: 2, PromotionalPriceCents: 800}})
	threshold := toAdminPromotionDTO(AdminPromotion{Promotion: Promotion{ID: 3, ProductID: 4, PromotionalPriceCents: 700, MinimumQuantity: &minimum}})
	if standard.MinimumQuantity != nil || threshold.MinimumQuantity == nil || *threshold.MinimumQuantity != 3 {
		t.Fatalf("detail minimums standard=%v threshold=%v", standard.MinimumQuantity, threshold.MinimumQuantity)
	}
	list := toAdminPromotionListItemDTO(AdminPromotionListItem{ProductID: 4, Promotion: &Promotion{ID: 3, ProductID: 4, MinimumQuantity: &minimum}})
	if list.MinimumQuantity == nil || *list.MinimumQuantity != 3 {
		t.Fatalf("list threshold=%+v", list)
	}
}

func TestAdminPromotionCreateAndPatchMinimumQuantity(t *testing.T) {
	minimum := int32(3)
	result := AdminPromotion{Promotion: Promotion{ID: 7, ProductID: 12, PromotionalPriceCents: 700, MinimumQuantity: &minimum}}
	for _, test := range []struct {
		name        string
		method      string
		body        string
		wantPresent bool
		wantMinimum *int32
	}{
		{"create_standard", http.MethodPost, `{"product_id":"12","promotional_price_net_cents":700,"minimum_quantity":null,"active":true,"starts_at":null,"ends_at":null}`, true, nil},
		{"create_threshold", http.MethodPost, `{"product_id":"12","promotional_price_net_cents":700,"minimum_quantity":3,"active":true,"starts_at":null,"ends_at":null}`, true, &minimum},
		{"patch_preserve", http.MethodPatch, `{"promotional_price_net_cents":700,"active":true,"starts_at":null,"ends_at":null}`, false, nil},
		{"patch_clear", http.MethodPatch, `{"promotional_price_net_cents":700,"minimum_quantity":null,"active":true,"starts_at":null,"ends_at":null}`, true, nil},
		{"patch_threshold", http.MethodPatch, `{"promotional_price_net_cents":700,"minimum_quantity":3,"active":true,"starts_at":null,"ends_at":null}`, true, &minimum},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &adminPromotionServiceDouble{createResult: result, updateResult: result}
			handler := NewHandler(&promotionServiceDouble{}).WithAdminService(service)
			request := httptest.NewRequest(test.method, "/admin/promotions/7", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			request.SetPathValue("id", "7")
			recorder := httptest.NewRecorder()
			if test.method == http.MethodPost {
				handler.CreateAdmin(recorder, request)
				if service.createCalls != 1 || !sameInt32Pointer(service.createInput.MinimumQuantity, test.wantMinimum) {
					t.Fatalf("create input=%+v", service.createInput)
				}
			} else {
				handler.UpdateAdmin(recorder, request)
				if service.updateCalls != 1 || service.updateInput.MinimumQuantityPresent != test.wantPresent || !sameInt32Pointer(service.updateInput.MinimumQuantity, test.wantMinimum) {
					t.Fatalf("update input=%+v", service.updateInput)
				}
			}
			if recorder.Code != map[bool]int{true: http.StatusCreated, false: http.StatusOK}[test.method == http.MethodPost] {
				t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestAdminPromotionMinimumQuantityRejectsMalformedJSONValues(t *testing.T) {
	for _, value := range []string{`1.5`, `"3"`, `2147483648`} {
		service := &adminPromotionServiceDouble{}
		body := `{"product_id":"12","promotional_price_net_cents":700,"minimum_quantity":` + value + `,"active":true,"starts_at":null,"ends_at":null}`
		request := httptest.NewRequest(http.MethodPost, "/admin/promotions", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		NewHandler(&promotionServiceDouble{}).WithAdminService(service).CreateAdmin(recorder, request)
		if recorder.Code != http.StatusBadRequest || service.createCalls != 0 {
			t.Fatalf("minimum %s accepted: status=%d", value, recorder.Code)
		}
	}
}

func TestAdminPromotionMinimumQuantityValidationIsPublicBadRequest(t *testing.T) {
	for _, value := range []string{`0`, `-1`} {
		service := &adminPromotionServiceDouble{createErr: ErrInvalidPromotion}
		body := `{"product_id":"12","promotional_price_net_cents":700,"minimum_quantity":` + value + `,"active":true,"starts_at":null,"ends_at":null}`
		request := httptest.NewRequest(http.MethodPost, "/admin/promotions", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		NewHandler(&promotionServiceDouble{}).WithAdminService(service).CreateAdmin(recorder, request)
		if recorder.Code != http.StatusBadRequest || service.createCalls != 1 || !strings.Contains(recorder.Body.String(), `"code":"invalid_request"`) {
			t.Fatalf("minimum %s mapping: status=%d body=%s", value, recorder.Code, recorder.Body.String())
		}
	}
}

func TestAdminPromotionAudienceDefaultAndValidation(t *testing.T) {
	for _, test := range []struct {
		url      string
		want     catalogaudience.Audience
		accepted bool
	}{
		{"/admin/promotions", catalogaudience.Individual, true},
		{"/admin/promotions?customer_type=INDIVIDUAL", catalogaudience.Individual, true},
		{"/admin/promotions?customer_type=COMPANY", catalogaudience.Company, true},
		{"/admin/promotions?customer_type=UNKNOWN", catalogaudience.Audience("UNKNOWN"), false},
		{"/admin/promotions?customer_type=UNION%20SELECT", catalogaudience.Audience("UNION SELECT"), false},
	} {
		got, accepted := parseAdminPromotionAudience(httptest.NewRequest(http.MethodGet, test.url, nil))
		if got != test.want || accepted != test.accepted {
			t.Fatalf("audience %s: got=%q/%t want=%q/%t", test.url, got, accepted, test.want, test.accepted)
		}
	}
}

func (s *promotionServiceDouble) GetByProductID(ctx context.Context, productID int64) (PromotionState, error) {
	s.ctx, s.productID, s.getCalls = ctx, productID, s.getCalls+1
	return s.getState, s.getErr
}

func (s *promotionServiceDouble) Upsert(ctx context.Context, input UpsertInput) (PromotionState, error) {
	s.ctx, s.input, s.upsertCalls = ctx, input, s.upsertCalls+1
	return s.upsertState, s.upsertErr
}

func (s *promotionServiceDouble) DeleteByProductID(ctx context.Context, productID int64) error {
	s.ctx, s.productID, s.deleteCalls = ctx, productID, s.deleteCalls+1
	return s.deleteErr
}

var _ PromotionService = (*Service)(nil)

func promotionRequest(method, id, body, contentType string) *http.Request {
	request := httptest.NewRequest(method, "/admin/products/12/promotion", strings.NewReader(body))
	request.SetPathValue("id", id)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	return request
}

func validPromotionState() PromotionState {
	location := time.FixedZone("CEST", 2*60*60)
	start := time.Date(2026, 9, 10, 8, 0, 0, 123456000, location)
	created := time.Date(2026, 9, 5, 7, 1, 2, 3, time.UTC)
	return PromotionState{Promotion: Promotion{
		ID: math.MaxInt64, ProductID: 456, PromotionalPriceCents: 800, Active: true,
		StartsAt: &start, EndsAt: nil, CreatedAt: created, UpdatedAt: created.Add(time.Minute),
	}, Effective: true}
}

func decodePromotionResponse(t *testing.T, recorder *httptest.ResponseRecorder) promotionEnvelope {
	t.Helper()
	var response promotionEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("réponse JSON invalide: %v", err)
	}
	return response
}

func decodePromotionError(t *testing.T, recorder *httptest.ResponseRecorder) promotionErrorEnvelope {
	t.Helper()
	var response promotionErrorEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("erreur JSON invalide: %v", err)
	}
	return response
}

func assertPromotionHTTP(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status=%d, want %d; body=%s", recorder.Code, status, recorder.Body.String())
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("Cache-Control no-store absent")
	}
	if status != http.StatusNoContent && recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatal("Content-Type JSON absent")
	}
	if code != "" && decodePromotionError(t, recorder).Error.Code != code {
		t.Fatalf("code public incorrect: %s", recorder.Body.String())
	}
}

func TestHandlerGetByProductIDSuccess(t *testing.T) {
	state := validPromotionState()
	service := &promotionServiceDouble{getState: state}
	handler := NewHandler(service)
	ctx := context.WithValue(context.Background(), struct{}{}, "get")
	request := promotionRequest(http.MethodGet, "456", "", "").WithContext(ctx)
	recorder := httptest.NewRecorder()

	handler.GetByProductID(recorder, request)

	assertPromotionHTTP(t, recorder, http.StatusOK, "")
	got := decodePromotionResponse(t, recorder).Promotion
	start := "2026-09-10T06:00:00.123456Z"
	want := promotionDTO{ID: "9223372036854775807", ProductID: "456", PriceCents: 800,
		Active: true, StartsAt: &start, EndsAt: nil, Effective: true,
		CreatedAt: "2026-09-05T07:01:02.000000003Z", UpdatedAt: "2026-09-05T07:02:02.000000003Z"}
	if !reflect.DeepEqual(got, want) || service.getCalls != 1 || service.productID != 456 || service.ctx != ctx {
		t.Fatalf("réponse ou appel Get incorrect: got=%+v", got)
	}
}

func TestHandlerGetByProductIDMappings(t *testing.T) {
	private := errors.New("PRIVATE_GET_SQL")
	for _, tc := range []struct {
		name string
		err  error
		code int
		api  string
	}{
		{"promotion_absent", ErrPromotionNotFound, 404, "not_found"},
		{"product_absent", ErrProductNotFound, 404, "not_found"},
		{"technical", private, 500, "internal_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &promotionServiceDouble{getErr: tc.err}
			recorder := httptest.NewRecorder()
			NewHandler(service).GetByProductID(recorder, promotionRequest(http.MethodGet, "12", "", ""))
			assertPromotionHTTP(t, recorder, tc.code, tc.api)
			if strings.Contains(recorder.Body.String(), "PRIVATE_GET_SQL") {
				t.Fatal("détail technique exposé")
			}
		})
	}
}

func TestPromotionDTOInactiveWithEndOnly(t *testing.T) {
	location := time.FixedZone("EST", -5*60*60)
	end := time.Date(2026, 9, 10, 1, 0, 0, 0, location)
	dto := toPromotionDTO(PromotionState{Promotion: Promotion{ID: 1, ProductID: 2, EndsAt: &end}})
	if dto.Active || dto.Effective || dto.StartsAt != nil || dto.EndsAt == nil || *dto.EndsAt != "2026-09-10T06:00:00Z" {
		t.Fatalf("DTO dates null/value ou états false incorrects: %+v", dto)
	}
}

func TestHandlerUpsertSuccess(t *testing.T) {
	state := validPromotionState()
	for _, tc := range []struct {
		name        string
		contentType string
		body        string
		active      bool
		start       *time.Time
	}{
		{"offset", "application/json", `{"price_cents":800,"active":true,"starts_at":"2026-09-10T08:00:00+02:00","ends_at":null}`, true, timeTestPointer(t, "2026-09-10T06:00:00Z")},
		{"charset_and_false", "application/json; charset=utf-8", `{"price_cents":800,"active":false,"starts_at":null,"ends_at":null}`, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &promotionServiceDouble{upsertState: state}
			ctx := context.WithValue(context.Background(), struct{}{}, tc.name)
			recorder := httptest.NewRecorder()
			NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "456", tc.body, tc.contentType).WithContext(ctx))
			assertPromotionHTTP(t, recorder, http.StatusOK, "")
			if service.upsertCalls != 1 || service.ctx != ctx || service.input.ProductID != 456 ||
				service.input.PromotionalPriceCents != 800 || service.input.Active != tc.active ||
				!equalTimes(service.input.StartsAt, tc.start) || service.input.EndsAt != nil {
				t.Fatalf("UpsertInput incorrect: %+v", service.input)
			}
			if decodePromotionResponse(t, recorder).Promotion.Effective != state.Effective {
				t.Fatal("Effective du Service non sérialisé")
			}
		})
	}
}

func TestLegacyHandlerTransportsMinimumQuantity(t *testing.T) {
	minimum := int32(3)
	for _, test := range []struct {
		name        string
		jsonValue   string
		wantMinimum *int32
	}{
		{"standard", "null", nil},
		{"minimum_one", "1", int32Pointer(1)},
		{"threshold", "3", &minimum},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := validPromotionState()
			state.Promotion.MinimumQuantity = test.wantMinimum
			service := &promotionServiceDouble{upsertState: state}
			body := `{"price_cents":800,"minimum_quantity":` + test.jsonValue + `,"active":true,"starts_at":null,"ends_at":null}`
			recorder := httptest.NewRecorder()
			NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "456", body, "application/json"))
			assertPromotionHTTP(t, recorder, http.StatusOK, "")
			response := decodePromotionResponse(t, recorder)
			if !sameInt32Pointer(service.input.MinimumQuantity, test.wantMinimum) || !sameInt32Pointer(response.Promotion.MinimumQuantity, test.wantMinimum) {
				t.Fatalf("legacy minimum input=%v response=%v", service.input.MinimumQuantity, response.Promotion.MinimumQuantity)
			}
		})
	}
}

func TestLegacyHandlerRejectsMalformedMinimumQuantity(t *testing.T) {
	for _, value := range []string{`1.5`, `"3"`, `2147483648`} {
		service := &promotionServiceDouble{}
		body := `{"price_cents":800,"minimum_quantity":` + value + `,"active":true,"starts_at":null,"ends_at":null}`
		recorder := httptest.NewRecorder()
		NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
		assertPromotionHTTP(t, recorder, http.StatusBadRequest, "invalid_request")
		if service.upsertCalls != 0 {
			t.Fatalf("legacy minimum %s reached service", value)
		}
	}
}

func TestHandlerUpsertRequiredFields(t *testing.T) {
	for _, body := range []string{
		`{"active":true,"starts_at":null,"ends_at":null}`,
		`{"price_cents":800,"starts_at":null,"ends_at":null}`,
		`{"price_cents":800,"active":true,"ends_at":null}`,
		`{"price_cents":800,"active":true,"starts_at":null}`,
		`{"price_cents":null,"active":true,"starts_at":null,"ends_at":null}`,
		`{"price_cents":800,"active":null,"starts_at":null,"ends_at":null}`,
	} {
		service := &promotionServiceDouble{}
		recorder := httptest.NewRecorder()
		NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
		assertPromotionHTTP(t, recorder, 400, "invalid_request")
		if service.upsertCalls != 0 {
			t.Fatal("Service appelé avec propriété absente ou null interdite")
		}
	}
}

func TestHandlerUpsertUnknownFields(t *testing.T) {
	for _, field := range []string{"product_id", "effective", "created_at", "updated_at", "foo"} {
		body := `{"price_cents":800,"active":true,"starts_at":null,"ends_at":null,"` + field + `":null}`
		service := &promotionServiceDouble{}
		recorder := httptest.NewRecorder()
		NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
		assertPromotionHTTP(t, recorder, 400, "invalid_request")
		if service.upsertCalls != 0 {
			t.Fatal("Service appelé avec champ inconnu")
		}
	}
}

func TestHandlerUpsertRFC3339Accepted(t *testing.T) {
	for _, value := range []string{
		"2026-09-10T06:00:00Z",
		"2026-09-10T08:00:00+02:00",
		"2026-09-10T01:00:00-05:00",
		"2026-09-10T08:00:00.123456789+02:00",
	} {
		service := &promotionServiceDouble{upsertState: validPromotionState()}
		body := `{"price_cents":800,"active":true,"starts_at":"` + value + `","ends_at":null}`
		recorder := httptest.NewRecorder()
		NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
		assertPromotionHTTP(t, recorder, 200, "")
		if service.upsertCalls != 1 || service.input.StartsAt == nil {
			t.Fatalf("timestamp valide refusé: %s", value)
		}
	}
}

func TestHandlerUpsertRFC3339Refused(t *testing.T) {
	for _, value := range []string{
		"2026-09-10T08:00:00",
		"2026-09-10",
		"2026-09-10 08:00:00",
		"invalid",
		"2026-09-10T08:00:00+0200",
		"2026-09-10T08:00:00+24:00",
		"2026-09-10T08:00:00,123Z",
		"2026-02-30T08:00:00Z",
	} {
		service := &promotionServiceDouble{}
		body := `{"price_cents":800,"active":true,"starts_at":"` + value + `","ends_at":null}`
		recorder := httptest.NewRecorder()
		NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
		assertPromotionHTTP(t, recorder, 400, "invalid_request")
		if service.upsertCalls != 0 {
			t.Fatalf("timestamp invalide accepté: %s", value)
		}
	}
}

func TestHandlerUpsertContentType(t *testing.T) {
	validBody := `{"price_cents":800,"active":true,"starts_at":null,"ends_at":null}`
	for _, contentType := range []string{"", "text/plain", "application/xml", "application/json; charset"} {
		service := &promotionServiceDouble{}
		recorder := httptest.NewRecorder()
		NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", validBody, contentType))
		assertPromotionHTTP(t, recorder, 415, "unsupported_media_type")
		if service.upsertCalls != 0 {
			t.Fatal("Service appelé avec media type invalide")
		}
	}
}

func TestHandlerUpsertStrictJSON(t *testing.T) {
	for _, body := range []string{
		"", "{", `[]`, `true`, `1`, `"value"`,
		`{"price_cents":800,"active":true,"starts_at":null,"ends_at":null}{}`,
		`{"price_cents":800,"active":true,"starts_at":null,"ends_at":null} trailing`,
		`{"price_cents":800,"active":true,"starts_at":42,"ends_at":null}`,
	} {
		service := &promotionServiceDouble{}
		recorder := httptest.NewRecorder()
		NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
		assertPromotionHTTP(t, recorder, 400, "invalid_request")
		if service.upsertCalls != 0 {
			t.Fatal("Service appelé avec JSON invalide")
		}
	}
}

func TestHandlerUpsertRejectsDuplicateFields(t *testing.T) {
	service := &promotionServiceDouble{}
	body := `{"price_cents":700,"price_cents":800,"active":true,"active":false,"starts_at":null,"ends_at":null}`
	recorder := httptest.NewRecorder()
	NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
	assertPromotionHTTP(t, recorder, 400, "invalid_request")
	if service.upsertCalls != 0 {
		t.Fatal("Service appelé avec des propriétés JSON dupliquées")
	}
}

func TestAdminPromotionMutationsRejectDuplicateFields(t *testing.T) {
	service := &adminPromotionServiceDouble{}
	handler := NewHandler(&promotionServiceDouble{}).WithAdminService(service)

	create := httptest.NewRequest(http.MethodPost, "/admin/promotions", strings.NewReader(
		`{"product_id":"12","product_id":"13","promotional_price_net_cents":700,"active":true,"starts_at":null,"ends_at":null}`))
	create.Header.Set("Content-Type", "application/json")
	createRecorder := httptest.NewRecorder()
	handler.CreateAdmin(createRecorder, create)

	update := httptest.NewRequest(http.MethodPatch, "/admin/promotions/7", strings.NewReader(
		`{"promotional_price_net_cents":700,"active":true,"active":false,"starts_at":null,"ends_at":null}`))
	update.SetPathValue("id", "7")
	update.Header.Set("Content-Type", "application/json")
	updateRecorder := httptest.NewRecorder()
	handler.UpdateAdmin(updateRecorder, update)

	if createRecorder.Code != http.StatusBadRequest || updateRecorder.Code != http.StatusBadRequest ||
		service.createCalls != 0 || service.updateCalls != 0 {
		t.Fatalf("doublons Admin acceptés: create=%d/%d update=%d/%d",
			createRecorder.Code, service.createCalls, updateRecorder.Code, service.updateCalls)
	}
}

func TestHandlerUpsertBodyLimit(t *testing.T) {
	service := &promotionServiceDouble{}
	body := `{"price_cents":800,"active":true,"starts_at":null,"ends_at":null,"x":"` + strings.Repeat("a", maxPromotionBody) + `"}`
	recorder := httptest.NewRecorder()
	NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
	assertPromotionHTTP(t, recorder, 413, "payload_too_large")
	if service.upsertCalls != 0 {
		t.Fatal("Service appelé avec body trop grand")
	}
}

func TestHandlerUpsertMappings(t *testing.T) {
	private := errors.New("PRIVATE_UPSERT_SQL")
	for _, tc := range []struct {
		name string
		err  error
		code int
		api  string
	}{
		{"invalid", ValidationError{Field: "ends_at", Reason: "invalid"}, 400, "invalid_request"},
		{"conflict", ErrPromotionPriceConflict, 409, "conflict"},
		{"product_absent", ErrProductNotFound, 404, "not_found"},
		{"technical", private, 500, "internal_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &promotionServiceDouble{upsertErr: tc.err}
			recorder := httptest.NewRecorder()
			body := `{"price_cents":800,"active":true,"starts_at":null,"ends_at":null}`
			NewHandler(service).Upsert(recorder, promotionRequest(http.MethodPut, "12", body, "application/json"))
			assertPromotionHTTP(t, recorder, tc.code, tc.api)
			if strings.Contains(recorder.Body.String(), "PRIVATE_UPSERT_SQL") {
				t.Fatal("détail technique exposé")
			}
		})
	}
}

type trackingBody struct{ read bool }

func (b *trackingBody) Read([]byte) (int, error) { b.read = true; return 0, io.EOF }
func (b *trackingBody) Close() error             { return nil }

func TestHandlerUpsertInvalidPathDoesNotReadBody(t *testing.T) {
	service := &promotionServiceDouble{}
	body := &trackingBody{}
	request := httptest.NewRequest(http.MethodPut, "/admin/products/0/promotion", nil)
	request.SetPathValue("id", "0")
	request.Body = body
	recorder := httptest.NewRecorder()
	NewHandler(service).Upsert(recorder, request)
	assertPromotionHTTP(t, recorder, 400, "invalid_request")
	if body.read || service.upsertCalls != 0 {
		t.Fatal("body lu ou Service appelé avant rejet du path")
	}
}

func TestHandlerCanonicalPathIDs(t *testing.T) {
	invalid := []string{"", "0", "-1", "+1", "01", " 1", "1 ", "1.0", "abc", "9223372036854775808", "1 OR 1=1", "1;SELECT"}
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		for _, id := range invalid {
			service := &promotionServiceDouble{}
			handler := NewHandler(service)
			recorder := httptest.NewRecorder()
			request := promotionRequest(method, id, `{}`, "application/json")
			switch method {
			case http.MethodGet:
				handler.GetByProductID(recorder, request)
			case http.MethodPut:
				handler.Upsert(recorder, request)
			case http.MethodDelete:
				handler.DeleteByProductID(recorder, request)
			}
			assertPromotionHTTP(t, recorder, 400, "invalid_request")
			if service.getCalls+service.upsertCalls+service.deleteCalls != 0 {
				t.Fatalf("Service appelé pour %s %q", method, id)
			}
		}
	}
	for _, id := range []string{"1", "12", "9223372036854775807"} {
		service := &promotionServiceDouble{getState: validPromotionState()}
		recorder := httptest.NewRecorder()
		NewHandler(service).GetByProductID(recorder, promotionRequest(http.MethodGet, id, "", ""))
		assertPromotionHTTP(t, recorder, 200, "")
	}
}

func TestHandlerDeleteByProductID(t *testing.T) {
	private := errors.New("PRIVATE_DELETE_SQL")
	for _, tc := range []struct {
		name string
		err  error
		code int
		api  string
	}{
		{"success", nil, 204, ""},
		{"product_absent", ErrProductNotFound, 404, "not_found"},
		{"technical", private, 500, "internal_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &promotionServiceDouble{deleteErr: tc.err}
			ctx := context.WithValue(context.Background(), struct{}{}, tc.name)
			request := promotionRequest(http.MethodDelete, "12", "not-json", "text/plain").WithContext(ctx)
			recorder := httptest.NewRecorder()
			NewHandler(service).DeleteByProductID(recorder, request)
			assertPromotionHTTP(t, recorder, tc.code, tc.api)
			if service.deleteCalls != 1 || service.productID != 12 || service.ctx != ctx {
				t.Fatal("délégation Delete incorrecte")
			}
			if tc.code == 204 && recorder.Body.Len() != 0 {
				t.Fatal("204 contient un body")
			}
			if strings.Contains(recorder.Body.String(), "PRIVATE_DELETE_SQL") {
				t.Fatal("détail technique exposé")
			}
		})
	}
}

func timeTestPointer(t *testing.T, value string) *time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatal(err)
	}
	return &parsed
}

func equalTimes(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Equal(*right)
}

func sameInt32Pointer(left, right *int32) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
