package subcategories

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"unicode/utf8"
)

// SubcategoryService sépare le protocole HTTP des règles métier concrètes.
type SubcategoryService interface {
	Create(context.Context, int64, string) (Subcategory, error)
	List(context.Context) ([]Subcategory, error)
	Update(context.Context, int64, string, bool) (Subcategory, error)
	Delete(context.Context, int64) error
}

type Handler struct{ service SubcategoryService }

func NewHandler(service SubcategoryService) *Handler { return &Handler{service: service} }

// Les BIGINT deviennent des strings afin de rester exacts dans les clients
// JavaScript. Les timestamps internes ne font pas partie du contrat HTTP.
type subcategoryResponse struct {
	ID         string `json:"id"`
	CategoryID string `json:"category_id"`
	Name       string `json:"name"`
	Active     bool   `json:"active"`
}

type subcategoryEnvelope struct {
	Subcategory subcategoryResponse `json:"subcategory"`
}

type subcategoriesEnvelope struct {
	Subcategories []subcategoryResponse `json:"subcategories"`
}

// category_id arrive comme string pour préserver tout BIGINT avant parsing.
// active est absent : PostgreSQL fournit true à la création.
type createSubcategoryRequest struct {
	CategoryID string `json:"category_id"`
	Name       string `json:"name"`
}

// category_id est volontairement absent : PUT ne peut pas déplacer le parent.
type updateSubcategoryRequest struct {
	Name   *string `json:"name"`
	Active *bool   `json:"active"`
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
	items, err := h.service.List(r.Context())
	if err != nil {
		writeSubcategoryError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	responses := make([]subcategoryResponse, len(items))
	for i, item := range items {
		responses[i] = toSubcategoryResponse(item)
	}
	writeSubcategoryJSON(w, http.StatusOK, subcategoriesEnvelope{Subcategories: responses})
}

// Create valide category_id mais transmet le nom brut : sa normalisation reste
// la responsabilité du Service.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	setSubcategoryJSONHeaders(w)
	var input createSubcategoryRequest
	if !decodeSubcategoryJSON(w, r, &input) {
		return
	}
	categoryID, ok := parsePositiveID(input.CategoryID)
	if !ok || input.Name == "" {
		writeInvalidSubcategoryRequest(w)
		return
	}
	item, err := h.service.Create(r.Context(), categoryID, input.Name)
	if err != nil {
		writeSubcategoryServiceError(w, err)
		return
	}
	w.Header().Set("Location", "/admin/subcategories/"+strconv.FormatInt(item.ID, 10))
	writeSubcategoryJSON(w, http.StatusCreated, subcategoryEnvelope{Subcategory: toSubcategoryResponse(item)})
}

// Update valide l'id du chemin avant toute lecture du body. Une erreur d'id a
// ainsi priorité, et le parent ne peut pas être changé par le JSON.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	setSubcategoryJSONHeaders(w)
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	var input updateSubcategoryRequest
	if !decodeSubcategoryJSON(w, r, &input) {
		return
	}
	if input.Name == nil || input.Active == nil {
		writeInvalidSubcategoryRequest(w)
		return
	}
	item, err := h.service.Update(r.Context(), id, *input.Name, *input.Active)
	if err != nil {
		writeSubcategoryServiceError(w, err)
		return
	}
	writeSubcategoryJSON(w, http.StatusOK, subcategoryEnvelope{Subcategory: toSubcategoryResponse(item)})
}

// Delete ignore le body et son Content-Type. Il ne valide que l'id du chemin,
// puis délègue une seule suppression au Service.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeInvalidSubcategoryRequest(w)
		return
	}
	if err := h.service.Delete(r.Context(), id); err != nil {
		writeSubcategoryServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeSubcategoryJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeSubcategoryError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxSubcategoryBody+1))
	if len(payload) > maxSubcategoryBody {
		writeSubcategoryError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeInvalidSubcategoryRequest(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeInvalidSubcategoryRequest(w)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeInvalidSubcategoryRequest(w)
		return false
	}
	return true
}

// parsePositiveID accepte uniquement un entier ASCII positif, décimal et
// canonique, puis vérifie qu'il tient dans int64.
func parsePositiveID(value string) (int64, bool) {
	if value == "" || value == "0" || (len(value) > 1 && value[0] == '0') {
		return 0, false
	}
	for i := range value {
		if value[i] < '0' || value[i] > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func toSubcategoryResponse(item Subcategory) subcategoryResponse {
	return subcategoryResponse{
		ID:         strconv.FormatInt(item.ID, 10),
		CategoryID: strconv.FormatInt(item.CategoryID, 10),
		Name:       item.Name,
		Active:     item.Active,
	}
}

func writeInvalidSubcategoryRequest(w http.ResponseWriter) {
	writeSubcategoryError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
}

func writeSubcategoryServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidSubcategoryName):
		writeInvalidSubcategoryRequest(w)
	case errors.Is(err, ErrSubcategoryNotFound), errors.Is(err, ErrParentCategoryNotFound):
		writeSubcategoryError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrSubcategoryNameConflict), errors.Is(err, ErrSubcategoryInUse):
		writeSubcategoryError(w, http.StatusConflict, "conflict", "Conflit avec l'état actuel de la ressource.")
	default:
		writeSubcategoryError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}

func setSubcategoryJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}

func writeSubcategoryError(w http.ResponseWriter, status int, code, message string) {
	setSubcategoryJSONHeaders(w)
	writeSubcategoryJSON(w, status, subcategoryErrorEnvelope{Error: subcategoryErrorDTO{Code: code, Message: message}})
}

func writeSubcategoryJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
