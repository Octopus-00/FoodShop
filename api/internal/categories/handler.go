package categories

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

// CategoryService décrit les opérations métier dont la frontière HTTP a besoin.
type CategoryService interface {
	Create(context.Context, catalogaudience.Audience, string, bool) (Category, error)
	List(context.Context, catalogaudience.Audience) ([]Category, error)
	Update(context.Context, catalogaudience.Audience, int64, string, bool, time.Time) (Category, error)
	Delete(context.Context, catalogaudience.Audience, int64, time.Time) error
	Reorder(context.Context, catalogaudience.Audience, []int64) ([]Category, error)
}
type Handler struct{ service CategoryService }

func NewHandler(service CategoryService) *Handler { return &Handler{service: service} }

// categoryDTO est la représentation JSON Admin. L'identifiant BIGINT est une
// chaîne pour rester exact dans les clients JavaScript ; les timestamps servent
// de versions opaques aux mutations suivantes.
type categoryDTO struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}
type categoryResponse struct {
	Category categoryDTO `json:"category"`
}
type categoriesResponse struct {
	Categories []categoryDTO `json:"categories"`
}
type createCategoryRequest struct {
	Name   *string `json:"name"`
	Active *bool   `json:"active"`
}
type updateCategoryRequest struct {
	Name              *string `json:"name"`
	Active            *bool   `json:"active"`
	ExpectedUpdatedAt *string `json:"expected_updated_at"`
}
type deleteCategoryRequest struct {
	ExpectedUpdatedAt *string `json:"expected_updated_at"`
}
type reorderCategoriesRequest struct {
	IDs *[]string `json:"ids"`
}
type categoryErrorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type categoryErrorResponse struct {
	Error categoryErrorDTO `json:"error"`
}

const maxCategoryBody = 16 * 1024

// List renvoie aussi les catégories inactives : l'Admin consulte la
// configuration complète, contrairement au catalogue client.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	setCategoryJSONHeaders(w)
	audience, ok := categoryAudience(r.URL.RawQuery)
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	values, err := h.service.List(r.Context(), audience)
	if err != nil {
		writeCategoryError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	dtos := make([]categoryDTO, len(values))
	for i, value := range values {
		dtos[i] = toCategoryDTO(value)
	}
	writeCategoryJSON(w, 200, categoriesResponse{Categories: dtos})
}

// Create exige tous les champs du contrat puis retourne la ligne autoritaire
// créée par PostgreSQL, avec ses timestamps.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	setCategoryJSONHeaders(w)
	audience, ok := categoryAudience(r.URL.RawQuery)
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	var input createCategoryRequest
	if !decodeCategoryJSON(w, r, &input) {
		return
	}
	if input.Name == nil || input.Active == nil {
		writeInvalidCategoryRequest(w)
		return
	}
	value, err := h.service.Create(r.Context(), audience, *input.Name, *input.Active)
	if err != nil {
		writeCategoryServiceError(w, err)
		return
	}
	w.Header().Set("Location", "/admin/categories/"+strconv.FormatInt(value.ID, 10))
	writeCategoryJSON(w, 201, categoryResponse{Category: toCategoryDTO(value)})
}

// Update transmet expected_updated_at au Service : le Repository décidera sous
// verrou si la version observée par l'Admin est encore courante.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	setCategoryJSONHeaders(w)
	audience, queryOK := categoryAudience(r.URL.RawQuery)
	if !queryOK {
		writeInvalidCategoryRequest(w)
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	var input updateCategoryRequest
	if !decodeCategoryJSON(w, r, &input) {
		return
	}
	if input.Name == nil || input.Active == nil || input.ExpectedUpdatedAt == nil {
		writeInvalidCategoryRequest(w)
		return
	}
	expected, ok := parseCategoryVersion(*input.ExpectedUpdatedAt)
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	value, err := h.service.Update(r.Context(), audience, id, *input.Name, *input.Active, expected)
	if err != nil {
		writeCategoryServiceError(w, err)
		return
	}
	writeCategoryJSON(w, 200, categoryResponse{Category: toCategoryDTO(value)})
}

// Delete protège aussi la suppression par version optimiste. Un succès 204 ne
// contient volontairement aucun document JSON.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	setCategoryJSONHeaders(w)
	audience, queryOK := categoryAudience(r.URL.RawQuery)
	if !queryOK {
		writeInvalidCategoryRequest(w)
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	var input deleteCategoryRequest
	if !decodeCategoryJSON(w, r, &input) {
		return
	}
	if input.ExpectedUpdatedAt == nil {
		writeInvalidCategoryRequest(w)
		return
	}
	expected, ok := parseCategoryVersion(*input.ExpectedUpdatedAt)
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	if err := h.service.Delete(r.Context(), audience, id, expected); err != nil {
		writeCategoryServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Reorder(w http.ResponseWriter, r *http.Request) {
	setCategoryJSONHeaders(w)
	audience, ok := categoryAudience(r.URL.RawQuery)
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	var input reorderCategoriesRequest
	if !decodeCategoryJSON(w, r, &input) {
		return
	}
	if input.IDs == nil || len(*input.IDs) == 0 {
		writeInvalidCategoryRequest(w)
		return
	}
	ids := make([]int64, len(*input.IDs))
	for index, rawID := range *input.IDs {
		id, valid := parsePositiveID(rawID)
		if !valid {
			writeInvalidCategoryRequest(w)
			return
		}
		ids[index] = id
	}
	values, err := h.service.Reorder(r.Context(), audience, ids)
	if err != nil {
		writeCategoryServiceError(w, err)
		return
	}
	dtos := make([]categoryDTO, len(values))
	for index, value := range values {
		dtos[index] = toCategoryDTO(value)
	}
	writeCategoryJSON(w, http.StatusOK, categoriesResponse{Categories: dtos})
}

// L'absence conserve temporairement l'Admin existant sur INDIVIDUAL. Un Admin
// peut déjà choisir explicitement COMPANY ; le Shop n'appelle jamais ces routes.
func categoryAudience(rawQuery string) (catalogaudience.Audience, bool) {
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

// decodeCategoryJSON applique une frontière stricte : media type unique, 16 KiB,
// UTF-8, objet racine, clés non dupliquées, champs connus et document unique.
// Lire limite+1 permet de détecter un dépassement même sans Content-Length ; le
// second Decode exige EOF et refuse donc un second document ou un suffixe.
func decodeCategoryJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	if len(r.Header.Values("Content-Type")) != 1 {
		writeCategoryError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	mediaType, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" || !validJSONCharset(parameters) {
		writeCategoryError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxCategoryBody+1))
	if len(payload) > maxCategoryBody {
		writeCategoryError(w, 413, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' || duplicateCategoryJSONKey(payload) {
		writeInvalidCategoryRequest(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeInvalidCategoryRequest(w)
		return false
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		writeInvalidCategoryRequest(w)
		return false
	}
	return true
}
func validJSONCharset(parameters map[string]string) bool {
	return len(parameters) == 0 || (len(parameters) == 1 && strings.EqualFold(parameters["charset"], "utf-8"))
}

// duplicateCategoryJSONKey parcourt récursivement objets et tableaux. Cette
// vérification complète DisallowUnknownFields, qui ne détecte pas les doublons.
func duplicateCategoryJSONKey(payload []byte) bool {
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
	// La conversion aller-retour impose la représentation décimale canonique :
	// "01", "+1" et les valeurs hors plage ne désignent jamais une ressource.
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}
func parseCategoryVersion(value string) (time.Time, bool) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	return parsed, err == nil && value != ""
}
func toCategoryDTO(value Category) categoryDTO {
	return categoryDTO{strconv.FormatInt(value.ID, 10), value.Name, value.Active, value.CreatedAt.UTC().Format(time.RFC3339Nano), value.UpdatedAt.UTC().Format(time.RFC3339Nano)}
}
func setCategoryJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}
func writeInvalidCategoryRequest(w http.ResponseWriter) {
	writeCategoryError(w, 400, "invalid_request", "Requête invalide.")
}
func writeCategoryServiceError(w http.ResponseWriter, err error) {
	// errors.Is reconnaît les sentinels même enveloppées par les couches métier.
	// Entrée invalide, absence et conflit deviennent 400, 404 et 409 ; toute
	// autre cause reste privée derrière une erreur interne neutre.
	switch {
	case errors.Is(err, ErrInvalidCategoryName), errors.Is(err, ErrInvalidCategoryVersion):
		writeInvalidCategoryRequest(w)
	case errors.Is(err, ErrInvalidCategoryOrder):
		writeCategoryError(w, 400, "invalid_category_order", "Ordre des catégories invalide.")
	case errors.Is(err, ErrCategoryOrderConflict):
		writeCategoryError(w, 409, "category_order_conflict", "La séquence des catégories a changé.")
	case errors.Is(err, ErrCategoryNotFound):
		writeCategoryError(w, 404, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrCategoryNameConflict):
		writeCategoryError(w, 409, "category_name_exists", "Une catégorie porte déjà ce nom.")
	case errors.Is(err, ErrCategoryInUse):
		writeCategoryError(w, 409, "category_in_use", "Cette catégorie est utilisée.")
	case errors.Is(err, ErrStaleCategory):
		writeCategoryError(w, 409, "stale_category", "La catégorie a été modifiée entre-temps.")
	default:
		writeCategoryError(w, 500, "internal_error", "Une erreur interne est survenue.")
	}
}
func writeCategoryError(w http.ResponseWriter, status int, code, message string) {
	setCategoryJSONHeaders(w)
	writeCategoryJSON(w, status, categoryErrorResponse{categoryErrorDTO{code, message}})
}
func writeCategoryJSON(w http.ResponseWriter, status int, value any) {
	// Le statut doit précéder Encode : les headers partent dès la première
	// écriture et ne peuvent ensuite être remplacés par une autre réponse.
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
