package products

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalogaudience"
)

// ProductService décrit uniquement les opérations métier nécessaires au
// protocole HTTP. Le Handler ne connaît ni SQL, ni transaction, ni fichier.
type ProductService interface {
	Create(context.Context, CreateInput) (AdminProduct, error)
	GetByID(context.Context, int64) (AdminProduct, error)
	List(context.Context, ListInput) (ListResult, error)
	Update(context.Context, int64, UpdateInput) (AdminProduct, error)
	Delete(context.Context, int64) error
	ReplaceImage(context.Context, int64, io.Reader) (AdminProduct, error)
	RemoveImage(context.Context, int64) error
	GetImage(context.Context, int64) (ProductImage, error)
}

type Handler struct{ service ProductService }

func NewHandler(service ProductService) *Handler { return &Handler{service: service} }

// Les identifiants BIGINT et les NUMERIC sont exposés comme chaînes : les
// clients JavaScript conservent ainsi leur valeur exacte. ImagePath est absent
// afin de ne jamais publier le chemin interne de stockage.
type productDTO struct {
	ID               string  `json:"id"`
	Reference        string  `json:"reference"`
	Name             string  `json:"name"`
	Detail           *string `json:"detail"`
	CategoryID       string  `json:"category_id"`
	CategoryName     string  `json:"category_name"`
	SubcategoryID    string  `json:"subcategory_id"`
	SubcategoryName  string  `json:"subcategory_name"`
	PriceCents       int32   `json:"price_cents"`
	Unit             string  `json:"unit"`
	UnitQuantity     *string `json:"unit_quantity"`
	UnitContentValue *string `json:"unit_content_value"`
	UnitContentUnit  *string `json:"unit_content_unit"`
	WeightKg         *string `json:"weight_kg"`
	Origin           *string `json:"origin"`
	TaxCategoryID    string  `json:"tax_category_id"`
	TaxCategoryName  string  `json:"tax_category_name"`
	TaxRate          string  `json:"tax_rate"`
	MinimumStock     string  `json:"minimum_stock"`
	Active           bool    `json:"active"`
	CurrentStock     string  `json:"current_stock"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
	ImageURL         string  `json:"image_url"`
	HasCustomImage   bool    `json:"has_custom_image"`
}

type productEnvelope struct {
	Product productDTO `json:"product"`
}
type productsEnvelope struct {
	Items []productDTO `json:"items"`
	Page  int          `json:"page"`
	Limit int          `json:"limit"`
	Total int64        `json:"total"`
}

type createProductRequest struct {
	Reference        string  `json:"reference"`
	Name             string  `json:"name"`
	Detail           *string `json:"detail"`
	CategoryID       string  `json:"category_id"`
	SubcategoryID    string  `json:"subcategory_id"`
	PriceCents       int32   `json:"price_cents"`
	Unit             string  `json:"unit"`
	UnitQuantity     *string `json:"unit_quantity"`
	UnitContentValue *string `json:"unit_content_value"`
	UnitContentUnit  *string `json:"unit_content_unit"`
	WeightKg         *string `json:"weight_kg"`
	Origin           *string `json:"origin"`
	TaxCategoryID    string  `json:"tax_category_id"`
	MinimumStock     string  `json:"minimum_stock"`
	// Le pointeur distingue false, valeur valable, d'un champ absent.
	Active       *bool  `json:"active"`
	InitialStock string `json:"initial_stock"`
}

type updateProductRequest struct {
	Name             string  `json:"name"`
	Detail           *string `json:"detail"`
	CategoryID       string  `json:"category_id"`
	SubcategoryID    string  `json:"subcategory_id"`
	PriceCents       int32   `json:"price_cents"`
	Unit             string  `json:"unit"`
	UnitQuantity     *string `json:"unit_quantity"`
	UnitContentValue *string `json:"unit_content_value"`
	UnitContentUnit  *string `json:"unit_content_unit"`
	WeightKg         *string `json:"weight_kg"`
	Origin           *string `json:"origin"`
	TaxCategoryID    string  `json:"tax_category_id"`
	MinimumStock     string  `json:"minimum_stock"`
	Active           *bool   `json:"active"`
}

type productErrorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type productErrorEnvelope struct {
	Error productErrorDTO `json:"error"`
}

const maxProductBody = 16 * 1024
const maxProductImageRequest = 5*1024*1024 + 64*1024

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	var request createProductRequest
	if !decodeProductJSON(w, r, &request) {
		return
	}
	if request.Active == nil {
		writeInvalidProductRequest(w)
		return
	}
	categoryID, categoryOK := parseProductID(request.CategoryID)
	subcategoryID, subcategoryOK := parseProductID(request.SubcategoryID)
	taxCategoryID, taxOK := parseProductID(request.TaxCategoryID)
	identity, identityOK := auth.IdentityFromContext(r.Context())
	if !categoryOK || !subcategoryOK || !taxOK || !identityOK || identity.UserID <= 0 {
		if !identityOK || identity.UserID <= 0 {
			writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		} else {
			writeInvalidProductRequest(w)
		}
		return
	}
	createdBy := identity.UserID
	// created_by vient exclusivement du middleware d'authentification ; il ne
	// figure pas dans le DTO et DisallowUnknownFields refuse toute injection JSON.
	product, err := h.service.Create(r.Context(), CreateInput{Reference: request.Reference, Name: request.Name,
		Detail: request.Detail, CategoryID: categoryID, SubcategoryID: subcategoryID, PriceCents: request.PriceCents,
		Unit: request.Unit, UnitQuantity: request.UnitQuantity, UnitContentValue: request.UnitContentValue,
		UnitContentUnit: request.UnitContentUnit, WeightKg: request.WeightKg, Origin: request.Origin,
		TaxCategoryID: taxCategoryID, MinimumStock: request.MinimumStock, Active: *request.Active,
		InitialStock: request.InitialStock, CreatedBy: &createdBy})
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	w.Header().Set("Location", "/admin/products/"+strconv.FormatInt(product.ID, 10))
	writeProductJSON(w, http.StatusCreated, productEnvelope{Product: toProductDTO(product)})
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	audience, audienceOK := parseAdminAudienceOnly(r)
	if !audienceOK {
		writeInvalidProductRequest(w)
		return
	}
	id, ok := parseProductID(r.PathValue("id"))
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	var product AdminProduct
	var err error
	if audienceService, supported := h.service.(interface {
		GetAdminProductForAudience(context.Context, catalogaudience.Audience, int64) (AdminProduct, error)
	}); supported {
		product, err = audienceService.GetAdminProductForAudience(r.Context(), audience, id)
	} else {
		product, err = h.service.GetByID(r.Context(), id)
	}
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	writeProductJSON(w, http.StatusOK, productEnvelope{Product: toProductDTO(product)})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	input, ok := parseProductQuery(r)
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	result, err := h.service.List(r.Context(), input)
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	page, limit := input.Page, input.Limit
	if page == 0 {
		page = 1
	}
	if limit == 0 {
		limit = 80
	}
	items := make([]productDTO, len(result.Items))
	for i, product := range result.Items {
		items[i] = toProductDTO(product)
	}
	writeProductJSON(w, http.StatusOK, productsEnvelope{Items: items, Page: page, Limit: limit, Total: result.Total})
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	id, ok := parseProductID(r.PathValue("id"))
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	var request updateProductRequest
	if !decodeProductJSON(w, r, &request) {
		return
	}
	if request.Active == nil {
		writeInvalidProductRequest(w)
		return
	}
	categoryID, categoryOK := parseProductID(request.CategoryID)
	subcategoryID, subcategoryOK := parseProductID(request.SubcategoryID)
	taxCategoryID, taxOK := parseProductID(request.TaxCategoryID)
	if !categoryOK || !subcategoryOK || !taxOK {
		writeInvalidProductRequest(w)
		return
	}
	product, err := h.service.Update(r.Context(), id, UpdateInput{Name: request.Name, Detail: request.Detail,
		CategoryID: categoryID, SubcategoryID: subcategoryID, PriceCents: request.PriceCents, Unit: request.Unit,
		UnitQuantity: request.UnitQuantity, UnitContentValue: request.UnitContentValue, UnitContentUnit: request.UnitContentUnit,
		WeightKg: request.WeightKg, Origin: request.Origin, TaxCategoryID: taxCategoryID,
		MinimumStock: request.MinimumStock, Active: *request.Active})
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	writeProductJSON(w, http.StatusOK, productEnvelope{Product: toProductDTO(product)})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parseProductID(r.PathValue("id"))
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	if err := h.service.Delete(r.Context(), id); err != nil {
		writeProductServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ReplaceImage borne toute la requête, puis vérifie la structure multipart en
// entier avant l'appel Service. Le buffer est volontaire : il interdit qu'une
// seconde partie soit découverte après un effet de bord. Le Service conserve sa
// propre limite de 5 MiB et détecte le format réel, sans croire le MIME client.
func (h *Handler) ReplaceImage(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	id, ok := parseProductID(r.PathValue("id"))
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	mediaType, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || parameters["boundary"] == "" {
		writeProductError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type multipart/form-data requis.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxProductImageRequest)
	reader, err := r.MultipartReader()
	if err != nil {
		writeProductError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type multipart/form-data requis.")
		return
	}
	part, err := reader.NextPart()
	if err != nil {
		if isProductRequestTooLarge(err) {
			writeProductTooLarge(w)
		} else {
			writeInvalidProductRequest(w)
		}
		return
	}
	if part.FormName() != "file" || part.FileName() == "" {
		_ = part.Close()
		writeInvalidProductRequest(w)
		return
	}
	data, readErr := io.ReadAll(part)
	closeErr := part.Close()
	if readErr != nil || closeErr != nil {
		if isProductRequestTooLarge(readErr) {
			writeProductTooLarge(w)
		} else {
			writeInvalidProductRequest(w)
		}
		return
	}
	extra, nextErr := reader.NextPart()
	if extra != nil {
		_ = extra.Close()
		writeInvalidProductRequest(w)
		return
	}
	if nextErr != io.EOF {
		if isProductRequestTooLarge(nextErr) {
			writeProductTooLarge(w)
		} else {
			writeInvalidProductRequest(w)
		}
		return
	}
	product, err := h.service.ReplaceImage(r.Context(), id, bytes.NewReader(data))
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	writeProductJSON(w, http.StatusOK, productEnvelope{Product: toProductDTO(product)})
}

// RemoveImage suit la convention DELETE existante : aucun Content-Type requis,
// aucun body lu et un succès idempotent sans représentation JSON.
func (h *Handler) RemoveImage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parseProductID(r.PathValue("id"))
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	if err := h.service.RemoveImage(r.Context(), id); err != nil {
		writeProductServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetImage ouvre entièrement la ressource avant d'écrire des headers image.
// no-cache autorise le stockage privé mais impose une revalidation par ETag sur
// cette URL stable après chaque remplacement. ServeContent fournit notamment
// HEAD et Range sans charger le fichier custom en mémoire.
func (h *Handler) GetImage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseProductID(r.PathValue("id"))
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	image, err := h.service.GetImage(r.Context(), id)
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	defer image.Close()
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", image.ETag)
	w.Header().Set("Content-Type", image.ContentType)
	if ETagMatches(r.Header.Get("If-None-Match"), image.ETag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	// ModTime zéro évite un Last-Modified incohérent entre fichier et embed.
	http.ServeContent(w, r, "", time.Time{}, image.Content)
}

// ETagMatches partage la comparaison conditionnelle des images Admin et Catalogue.
func ETagMatches(header, current string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == current || candidate == "*" {
			return true
		}
	}
	return false
}

func isProductRequestTooLarge(err error) bool {
	var maximum *http.MaxBytesError
	return errors.As(err, &maximum)
}

func writeProductTooLarge(w http.ResponseWriter) {
	writeProductError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
}

// Le décodage strict refuse un media type différent, les corps trop grands,
// UTF-8 invalide, les champs inconnus et toute seconde valeur JSON.
func decodeProductJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeProductError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxProductBody+1))
	if len(payload) > maxProductBody {
		writeProductError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeInvalidProductRequest(w)
		return false
	}
	if err := rejectDuplicateProductJSONFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		writeInvalidProductRequest(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeInvalidProductRequest(w)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeInvalidProductRequest(w)
		return false
	}
	return true
}

// encoding/json conserve normalement la dernière occurrence d'une propriété.
// Refuser les doublons garantit une interprétation unique des mutations Products.
func rejectDuplicateProductJSONFields(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, composite := token.(json.Delim)
	if !composite {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("invalid product JSON object key")
			}
			if _, exists := seen[key]; exists {
				return errors.New("duplicate product JSON field")
			}
			seen[key] = struct{}{}
			if err := rejectDuplicateProductJSONFields(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := rejectDuplicateProductJSONFields(decoder); err != nil {
				return err
			}
		}
	default:
		return errors.New("invalid product JSON delimiter")
	}
	_, err = decoder.Token()
	return err
}

func parseProductID(value string) (int64, bool) {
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

func parseProductQuery(r *http.Request) (ListInput, bool) {
	query := r.URL.Query()
	// Chaque paramètre est singleton. Refuser aussi les clés inconnues rend les
	// fautes de frappe visibles au lieu de modifier silencieusement la recherche.
	for key, values := range query {
		if (key != "page" && key != "limit" && key != "q") || len(values) != 1 {
			return ListInput{}, false
		}
	}
	input := ListInput{}
	var err error
	if values, ok := query["page"]; ok {
		input.Page, err = strconv.Atoi(values[0])
		if err != nil {
			return ListInput{}, false
		}
	}
	if values, ok := query["limit"]; ok {
		input.Limit, err = strconv.Atoi(values[0])
		if err != nil {
			return ListInput{}, false
		}
	}
	if values, ok := query["q"]; ok {
		input.Search = values[0]
	}
	return input, true
}

func toProductDTO(product AdminProduct) productDTO {
	return productDTO{ID: strconv.FormatInt(product.ID, 10), Reference: product.Reference, Name: product.Name,
		Detail: product.Detail, CategoryID: strconv.FormatInt(product.CategoryID, 10), CategoryName: product.CategoryName,
		SubcategoryID: strconv.FormatInt(product.SubcategoryID, 10), SubcategoryName: product.SubcategoryName,
		PriceCents: product.PriceCents, Unit: product.Unit, UnitQuantity: product.UnitQuantity,
		UnitContentValue: product.UnitContentValue, UnitContentUnit: product.UnitContentUnit, WeightKg: product.WeightKg,
		Origin: product.Origin, TaxCategoryID: strconv.FormatInt(product.TaxCategoryID, 10), TaxCategoryName: product.TaxCategoryName,
		TaxRate: product.TaxRate, MinimumStock: product.MinimumStock, Active: product.Active, CurrentStock: product.CurrentStock,
		CreatedAt: product.CreatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"), UpdatedAt: product.UpdatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		ImageURL: "/admin/products/" + strconv.FormatInt(product.ID, 10) + "/image", HasCustomImage: product.ImagePath != nil}
}

func writeProductServiceError(w http.ResponseWriter, err error) {
	// Seules les catégories d'erreur publiques sont traduites. Le texte d'une
	// erreur technique, notamment PostgreSQL, n'est jamais envoyé au client.
	switch {
	case errors.Is(err, ErrValidation), errors.Is(err, ErrCategoryNotFound), errors.Is(err, ErrSubcategoryNotFound),
		errors.Is(err, ErrCategorySubcategoryMismatch), errors.Is(err, ErrTaxCategoryNotFound), errors.Is(err, ErrTaxCategoryInactive):
		writeInvalidProductRequest(w)
	case errors.Is(err, ErrProductNotFound):
		writeProductError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrProductReferenceConflict), errors.Is(err, ErrProductPricePromotionConflict), errors.Is(err, ErrProductVersionConflict):
		writeProductError(w, http.StatusConflict, "conflict", "Conflit avec l'état actuel de la ressource.")
	default:
		writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}

func setProductJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}
func writeInvalidProductRequest(w http.ResponseWriter) {
	writeProductError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
}
func writeProductError(w http.ResponseWriter, status int, code, message string) {
	setProductJSONHeaders(w)
	writeProductJSON(w, status, productErrorEnvelope{Error: productErrorDTO{Code: code, Message: message}})
}
func writeProductJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
