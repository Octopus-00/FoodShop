package categories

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

// CategoryService isole le protocole HTTP de l'implémentation métier concrète.
type CategoryService interface {
	Create(context.Context, string) (Category, error)
	List(context.Context) ([]Category, error)
	Update(context.Context, int64, string, bool) (Category, error)
	Delete(context.Context, int64) error
}

type Handler struct{ service CategoryService }

func NewHandler(service CategoryService) *Handler { return &Handler{service: service} }

// Les DTO privés fixent le contrat JSON sans ajouter de tags au modèle interne.
// L'ID BIGINT devient une string afin de rester exact dans les clients JavaScript.
type categoryDTO struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type categoryResponse struct {
	Category categoryDTO `json:"category"`
}

type categoriesResponse struct {
	Categories []categoryDTO `json:"categories"`
}

type createCategoryRequest struct {
	Name string `json:"name"`
}

// Les pointeurs distinguent un champ absent de false ou d'une chaîne vide.
type updateCategoryRequest struct {
	Name   *string `json:"name"`
	Active *bool   `json:"active"`
}

type categoryErrorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type categoryErrorResponse struct {
	Error categoryErrorDTO `json:"error"`
}

const maxCategoryBody = 16 * 1024

// List ne lit aucun body et conserve l'ordre fourni par le service.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	setCategoryJSONHeaders(w)
	categories, err := h.service.List(r.Context())
	if err != nil {
		writeCategoryError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	dtos := make([]categoryDTO, len(categories))
	for i, category := range categories {
		dtos[i] = toCategoryDTO(category)
	}
	writeCategoryJSON(w, http.StatusOK, categoriesResponse{Categories: dtos})
}

// Create transmet le nom reçu au service, seul responsable de sa normalisation.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	setCategoryJSONHeaders(w)
	var input createCategoryRequest
	if !decodeCategoryJSON(w, r, &input) {
		return
	}
	if input.Name == "" {
		writeInvalidCategoryRequest(w)
		return
	}
	category, err := h.service.Create(r.Context(), input.Name)
	if err != nil {
		writeCategoryServiceError(w, err)
		return
	}
	id := strconv.FormatInt(category.ID, 10)
	w.Header().Set("Location", "/admin/categories/"+id)
	writeCategoryJSON(w, http.StatusCreated, categoryResponse{Category: toCategoryDTO(category)})
}

// Update valide d'abord l'identifiant canonique, puis le JSON. Les deux champs
// sont obligatoires ; le service reçoit toujours le nom brut et le booléen exact.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	setCategoryJSONHeaders(w)
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	var input updateCategoryRequest
	if !decodeCategoryJSON(w, r, &input) {
		return
	}
	if input.Name == nil || input.Active == nil {
		writeInvalidCategoryRequest(w)
		return
	}
	category, err := h.service.Update(r.Context(), id, *input.Name, *input.Active)
	if err != nil {
		writeCategoryServiceError(w, err)
		return
	}
	writeCategoryJSON(w, http.StatusOK, categoryResponse{Category: toCategoryDTO(category)})
}

// Delete ignore volontairement le body et son Content-Type. Seul l'identifiant
// du chemin est analysé ; un succès 204 n'encode aucun JSON.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeInvalidCategoryRequest(w)
		return
	}
	if err := h.service.Delete(r.Context(), id); err != nil {
		writeCategoryServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// decodeCategoryJSON applique la même politique stricte que Login : media type,
// limite avec octet sentinelle, UTF-8 avant encoding/json, champs inconnus et EOF.
func decodeCategoryJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeCategoryError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxCategoryBody+1))
	if len(payload) > maxCategoryBody {
		writeCategoryError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeInvalidCategoryRequest(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeInvalidCategoryRequest(w)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeInvalidCategoryRequest(w)
		return false
	}
	return true
}

// parsePositiveID n'accepte que la représentation décimale ASCII canonique.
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

func toCategoryDTO(category Category) categoryDTO {
	return categoryDTO{ID: strconv.FormatInt(category.ID, 10), Name: category.Name, Active: category.Active}
}

func setCategoryJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}

func writeInvalidCategoryRequest(w http.ResponseWriter) {
	writeCategoryError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
}

// Le mapping reconnaît les erreurs métier sans publier leur texte ni leur cause.
func writeCategoryServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidCategoryName):
		writeInvalidCategoryRequest(w)
	case errors.Is(err, ErrCategoryNotFound):
		writeCategoryError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrCategoryNameConflict), errors.Is(err, ErrCategoryInUse):
		writeCategoryError(w, http.StatusConflict, "conflict", "Conflit avec l'état actuel de la ressource.")
	default:
		writeCategoryError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}

func writeCategoryError(w http.ResponseWriter, status int, code, message string) {
	setCategoryJSONHeaders(w)
	writeCategoryJSON(w, status, categoryErrorResponse{Error: categoryErrorDTO{Code: code, Message: message}})
}

func writeCategoryJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
