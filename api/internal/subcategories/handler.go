package subcategories

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
)

// SubcategoryService sépare le protocole HTTP de la logique métier et SQL.
type SubcategoryService interface {
	Create(context.Context, catalogaudience.Audience, int64, string, bool) (Subcategory, error)
	List(context.Context, catalogaudience.Audience) ([]Subcategory, error)
	Update(context.Context, catalogaudience.Audience, int64, int64, string, bool, time.Time) (Subcategory, error)
	Delete(context.Context, catalogaudience.Audience, int64, time.Time) error
	Reorder(context.Context, catalogaudience.Audience, int64, []int64) ([]Subcategory, error)
}
type Handler struct{ service SubcategoryService }

func NewHandler(service SubcategoryService) *Handler { return &Handler{service} }

// Les deux BIGINT deviennent des chaînes JSON exactes. updated_at est la version
// opaque que l'Admin doit renvoyer lors d'un PUT ou DELETE.
type subcategoryResponse struct {
	ID         string `json:"id"`
	CategoryID string `json:"category_id"`
	Name       string `json:"name"`
	Active     bool   `json:"active"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}
type subcategoryEnvelope struct {
	Subcategory subcategoryResponse `json:"subcategory"`
}
type subcategoriesEnvelope struct {
	Subcategories []subcategoryResponse `json:"subcategories"`
}
type createSubcategoryRequest struct {
	CategoryID *string `json:"category_id"`
	Name       *string `json:"name"`
	Active     *bool   `json:"active"`
}
type updateSubcategoryRequest struct {
	CategoryID        *string `json:"category_id"`
	Name              *string `json:"name"`
	Active            *bool   `json:"active"`
	ExpectedUpdatedAt *string `json:"expected_updated_at"`
}
type deleteSubcategoryRequest struct {
	ExpectedUpdatedAt *string `json:"expected_updated_at"`
}
type reorderSubcategoriesRequest struct {
	CategoryID *string   `json:"category_id"`
	IDs        *[]string `json:"ids"`
}
type subcategoryErrorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type subcategoryErrorEnvelope struct {
	Error subcategoryErrorDTO `json:"error"`
}

const maxSubcategoryBody = 16 * 1024

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	setSubcategoryJSONHeaders(w)
	audience, ok := subcategoryAudience(r.URL.RawQuery)
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	items, err := h.service.List(r.Context(), audience)
	if err != nil {
		writeSubcategoryError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	out := make([]subcategoryResponse, len(items))
	for i, item := range items {
		out[i] = toSubcategoryResponse(item)
	}
	writeSubcategoryJSON(w, 200, subcategoriesEnvelope{out})
}
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	setSubcategoryJSONHeaders(w)
	audience, ok := subcategoryAudience(r.URL.RawQuery)
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	var input createSubcategoryRequest
	if !decodeSubcategoryJSON(w, r, &input) {
		return
	}
	if input.CategoryID == nil || input.Name == nil || input.Active == nil {
		writeInvalidSubcategoryRequest(w)
		return
	}
	categoryID, ok := parsePositiveID(*input.CategoryID)
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	item, err := h.service.Create(r.Context(), audience, categoryID, *input.Name, *input.Active)
	if err != nil {
		writeSubcategoryServiceError(w, err)
		return
	}
	w.Header().Set("Location", "/admin/subcategories/"+strconv.FormatInt(item.ID, 10))
	writeSubcategoryJSON(w, 201, subcategoryEnvelope{toSubcategoryResponse(item)})
}

// Update accepte category_id : le déplacement est ensuite arbitré sous
// transaction et par la clé étrangère composite des Products.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	setSubcategoryJSONHeaders(w)
	audience, queryOK := subcategoryAudience(r.URL.RawQuery)
	if !queryOK {
		writeInvalidSubcategoryRequest(w)
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	var input updateSubcategoryRequest
	if !decodeSubcategoryJSON(w, r, &input) {
		return
	}
	if input.CategoryID == nil || input.Name == nil || input.Active == nil || input.ExpectedUpdatedAt == nil {
		writeInvalidSubcategoryRequest(w)
		return
	}
	categoryID, ok := parsePositiveID(*input.CategoryID)
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	expected, ok := parseSubcategoryVersion(*input.ExpectedUpdatedAt)
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	item, err := h.service.Update(r.Context(), audience, id, categoryID, *input.Name, *input.Active, expected)
	if err != nil {
		writeSubcategoryServiceError(w, err)
		return
	}
	writeSubcategoryJSON(w, 200, subcategoryEnvelope{toSubcategoryResponse(item)})
}
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	setSubcategoryJSONHeaders(w)
	audience, queryOK := subcategoryAudience(r.URL.RawQuery)
	if !queryOK {
		writeInvalidSubcategoryRequest(w)
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	var input deleteSubcategoryRequest
	if !decodeSubcategoryJSON(w, r, &input) {
		return
	}
	if input.ExpectedUpdatedAt == nil {
		writeInvalidSubcategoryRequest(w)
		return
	}
	expected, ok := parseSubcategoryVersion(*input.ExpectedUpdatedAt)
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	if err := h.service.Delete(r.Context(), audience, id, expected); err != nil {
		writeSubcategoryServiceError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) Reorder(w http.ResponseWriter, r *http.Request) {
	setSubcategoryJSONHeaders(w)
	audience, ok := subcategoryAudience(r.URL.RawQuery)
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	var input reorderSubcategoriesRequest
	if !decodeSubcategoryJSON(w, r, &input) {
		return
	}
	if input.CategoryID == nil || input.IDs == nil || len(*input.IDs) == 0 {
		writeInvalidSubcategoryRequest(w)
		return
	}
	categoryID, ok := parsePositiveID(*input.CategoryID)
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	ids := make([]int64, len(*input.IDs))
	for index, rawID := range *input.IDs {
		id, valid := parsePositiveID(rawID)
		if !valid {
			writeInvalidSubcategoryRequest(w)
			return
		}
		ids[index] = id
	}
	values, err := h.service.Reorder(r.Context(), audience, categoryID, ids)
	if err != nil {
		writeSubcategoryServiceError(w, err)
		return
	}
	out := make([]subcategoryResponse, len(values))
	for index, value := range values {
		out[index] = toSubcategoryResponse(value)
	}
	writeSubcategoryJSON(w, http.StatusOK, subcategoriesEnvelope{Subcategories: out})
}

func subcategoryAudience(rawQuery string) (catalogaudience.Audience, bool) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil || len(query) > 1 {
		return "", false
	}
	values, present := query["customer_type"]
	if !present {
		return catalogaudience.Individual, len(query) == 0
	}
	if len(values) != 1 {
		return "", false
	}
	audience := catalogaudience.Audience(values[0])
	return audience, catalogaudience.Valid(audience)
}

// decodeSubcategoryJSON applique la même frontière stricte que Categories.
func decodeSubcategoryJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	if len(r.Header.Values("Content-Type")) != 1 {
		writeSubcategoryError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	mediaType, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" || !validJSONCharset(parameters) {
		writeSubcategoryError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxSubcategoryBody+1))
	if len(payload) > maxSubcategoryBody {
		writeSubcategoryError(w, 413, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' || duplicateSubcategoryJSONKey(payload) {
		writeInvalidSubcategoryRequest(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeInvalidSubcategoryRequest(w)
		return false
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		writeInvalidSubcategoryRequest(w)
		return false
	}
	return true
}
func validJSONCharset(parameters map[string]string) bool {
	return len(parameters) == 0 || (len(parameters) == 1 && strings.EqualFold(parameters["charset"], "utf-8"))
}

// Le parcours récursif refuse aussi un doublon qui apparaîtrait demain dans un
// objet ou un tableau imbriqué.
func duplicateSubcategoryJSONKey(payload []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	var value func() bool
	value = func() bool {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return false
		}
		switch delimiter {
		case '{':
			seen := map[string]struct{}{}
			for decoder.More() {
				token, err := decoder.Token()
				if err != nil {
					return false
				}
				key, ok := token.(string)
				if !ok {
					return false
				}
				if _, found := seen[key]; found {
					return true
				}
				seen[key] = struct{}{}
				if value() {
					return true
				}
			}
			_, err = decoder.Token()
			return err != nil
		case '[':
			for decoder.More() {
				if value() {
					return true
				}
			}
			_, err = decoder.Token()
			return err != nil
		}
		return false
	}
	return value()
}
func parsePositiveID(value string) (int64, bool) {
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}
func parseSubcategoryVersion(value string) (time.Time, bool) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	return parsed, err == nil && value != ""
}
func toSubcategoryResponse(value Subcategory) subcategoryResponse {
	return subcategoryResponse{strconv.FormatInt(value.ID, 10), strconv.FormatInt(value.CategoryID, 10), value.Name, value.Active, value.CreatedAt.UTC().Format(time.RFC3339Nano), value.UpdatedAt.UTC().Format(time.RFC3339Nano)}
}
func setSubcategoryJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}
func writeInvalidSubcategoryRequest(w http.ResponseWriter) {
	writeSubcategoryError(w, 400, "invalid_request", "Requête invalide.")
}
func writeSubcategoryServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidSubcategoryName), errors.Is(err, ErrInvalidSubcategoryVersion):
		writeInvalidSubcategoryRequest(w)
	case errors.Is(err, ErrInvalidSubcategoryOrder):
		writeSubcategoryError(w, 400, "invalid_subcategory_order", "Ordre des sous-catégories invalide.")
	case errors.Is(err, ErrSubcategoryOrderConflict):
		writeSubcategoryError(w, 409, "subcategory_order_conflict", "La séquence des sous-catégories a changé.")
	case errors.Is(err, ErrSubcategoryNotFound), errors.Is(err, ErrParentCategoryNotFound):
		writeSubcategoryError(w, 404, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrSubcategoryNameConflict):
		writeSubcategoryError(w, 409, "subcategory_name_exists", "Une sous-catégorie porte déjà ce nom dans cette catégorie.")
	case errors.Is(err, ErrSubcategoryInUse):
		writeSubcategoryError(w, 409, "subcategory_in_use", "Cette sous-catégorie est utilisée.")
	case errors.Is(err, ErrParentCategoryInactive):
		writeSubcategoryError(w, 409, "parent_category_inactive", "La catégorie parente est inactive.")
	case errors.Is(err, ErrStaleSubcategory):
		writeSubcategoryError(w, 409, "stale_subcategory", "La sous-catégorie a été modifiée entre-temps.")
	default:
		writeSubcategoryError(w, 500, "internal_error", "Une erreur interne est survenue.")
	}
}
func writeSubcategoryError(w http.ResponseWriter, status int, code, message string) {
	setSubcategoryJSONHeaders(w)
	writeSubcategoryJSON(w, status, subcategoryErrorEnvelope{subcategoryErrorDTO{code, message}})
}
func writeSubcategoryJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
