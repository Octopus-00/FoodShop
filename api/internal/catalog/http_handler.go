package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/products"
)

type CatalogProcessor interface {
	ListCategories(context.Context, catalogaudience.Audience, Language) ([]Category, error)
	ListProducts(context.Context, catalogaudience.Audience, ProductFilter) (CatalogProductPage, error)
}

type CatalogImageProcessor interface {
	GetImage(context.Context, catalogaudience.Audience, int64) (products.ProductImage, error)
	GetThumbnail(context.Context, catalogaudience.Audience, int64) (products.ProductImage, error)
}

type CartValidationProcessor interface {
	ValidateCart(context.Context, catalogaudience.Audience, []CartValidationItem) (CartValidationResult, error)
}

type Handler struct {
	service        CatalogProcessor
	images         CatalogImageProcessor
	cartValidation CartValidationProcessor
}

func NewHandler(service CatalogProcessor, images CatalogImageProcessor) *Handler {
	handler := &Handler{service: service, images: images}
	if validator, ok := service.(CartValidationProcessor); ok {
		handler.cartValidation = validator
	}
	return handler
}

type categoryDTO struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	IconKey       string           `json:"icon_key"`
	Subcategories []subcategoryDTO `json:"subcategories"`
}

type subcategoryDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type categoriesEnvelope struct {
	Categories []categoryDTO `json:"categories"`
}

type catalogPriceDTO struct {
	NormalNetCents      int32  `json:"normal_net_cents"`
	EffectiveNetCents   int32  `json:"effective_net_cents"`
	NormalGrossCents    int64  `json:"normal_gross_cents"`
	EffectiveGrossCents int64  `json:"effective_gross_cents"`
	VATRate             string `json:"vat_rate"`
	IsPromotional       bool   `json:"is_promotional"`
}

type catalogPromotionOfferDTO struct {
	MinimumQuantity int32 `json:"minimum_quantity"`
	FinalNetCents   int32 `json:"final_net_cents"`
	FinalGrossCents int64 `json:"final_gross_cents"`
}

type catalogProductDTO struct {
	ID               string                    `json:"id"`
	Reference        string                    `json:"reference"`
	Name             string                    `json:"name"`
	Detail           *string                   `json:"detail"`
	CategoryID       string                    `json:"category_id"`
	SubcategoryID    string                    `json:"subcategory_id"`
	Price            catalogPriceDTO           `json:"price"`
	PromotionOffer   *catalogPromotionOfferDTO `json:"promotion_offer"`
	Unit             string                    `json:"unit"`
	UnitQuantity     *string                   `json:"unit_quantity"`
	UnitContentValue *string                   `json:"unit_content_value"`
	UnitContentUnit  *string                   `json:"unit_content_unit"`
	WeightKg         *string                   `json:"weight_kg"`
	Origin           *string                   `json:"origin"`
	Available        bool                      `json:"available"`
	ImageURL         string                    `json:"image_url"`
	ThumbnailURL     string                    `json:"thumbnail_url"`
	HasImage         bool                      `json:"has_image"`
}

type catalogProductsEnvelope struct {
	Items []catalogProductDTO `json:"items"`
	Page  int                 `json:"page"`
	Limit int                 `json:"limit"`
	Total string              `json:"total"`
}

type catalogErrorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type catalogErrorEnvelope struct {
	Error catalogErrorDTO `json:"error"`
}

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	setCatalogJSONHeaders(w)
	language, ok := parseCatalogCategoriesQuery(r.URL.RawQuery)
	if !ok {
		writeCatalogInvalidRequest(w)
		return
	}
	audience, ok := catalogaudience.FromContext(r.Context())
	if !ok {
		writeCatalogInternalError(w)
		return
	}
	categories, err := h.service.ListCategories(r.Context(), audience, language)
	if err != nil {
		writeCatalogInternalError(w)
		return
	}
	dtos := make([]categoryDTO, len(categories))
	for i, category := range categories {
		subcategories := make([]subcategoryDTO, len(category.Subcategories))
		for j, subcategory := range category.Subcategories {
			subcategories[j] = subcategoryDTO{ID: strconv.FormatInt(subcategory.ID, 10), Name: subcategory.Name}
		}
		dtos[i] = categoryDTO{ID: strconv.FormatInt(category.ID, 10), Name: category.Name, IconKey: category.IconKey, Subcategories: subcategories}
	}
	writeCatalogJSON(w, http.StatusOK, categoriesEnvelope{Categories: dtos})
}

func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	setCatalogJSONHeaders(w)
	filter, ok := parseCatalogProductQuery(r.URL.RawQuery)
	if !ok {
		writeCatalogInvalidRequest(w)
		return
	}
	// L'audience autoritative vient du contexte authentifié. Le company_id de
	// la query sert au routage client et aux URL retournées, jamais à choisir
	// les prix ou les produits visibles.
	audience, ok := catalogaudience.FromContext(r.Context())
	if !ok {
		writeCatalogInternalError(w)
		return
	}
	page, err := h.service.ListProducts(r.Context(), audience, filter)
	if err != nil {
		writeCatalogInternalError(w)
		return
	}
	items := make([]catalogProductDTO, len(page.Items))
	for i, product := range page.Items {
		item, err := toCatalogProductDTO(product, queryCompanyID(r.URL.Query()))
		if err != nil {
			writeCatalogInternalError(w)
			return
		}
		items[i] = item
	}
	writeCatalogJSON(w, http.StatusOK, catalogProductsEnvelope{Items: items, Page: page.Page,
		Limit: page.Limit, Total: strconv.FormatInt(page.Total, 10)})
}

func (h *Handler) GetProductImage(w http.ResponseWriter, r *http.Request) {
	h.serveProductImage(w, r, false)
}

func (h *Handler) GetProductThumbnail(w http.ResponseWriter, r *http.Request) {
	h.serveProductImage(w, r, true)
}

func (h *Handler) serveProductImage(w http.ResponseWriter, r *http.Request, thumbnail bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !validCatalogImageQuery(query) {
		writeCatalogInvalidRequest(w)
		return
	}
	id, ok := parseCatalogID(r.PathValue("id"))
	if !ok {
		writeCatalogInvalidRequest(w)
		return
	}
	audience, ok := catalogaudience.FromContext(r.Context())
	if !ok {
		writeCatalogInternalError(w)
		return
	}
	// GetImage réapplique la visibilité Catalogue avant d'ouvrir le fichier :
	// connaître un ID ou une ancienne URL ne contourne pas l'audience courante.
	var image products.ProductImage
	if thumbnail {
		image, err = h.images.GetThumbnail(r.Context(), audience, id)
	} else {
		image, err = h.images.GetImage(r.Context(), audience, id)
	}
	if errors.Is(err, ErrVisibleProductNotFound) {
		writeCatalogError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
		return
	}
	if err != nil {
		writeCatalogInternalError(w)
		return
	}
	defer image.Close()
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", image.ETag)
	w.Header().Set("Content-Type", image.ContentType)
	if products.ETagMatches(r.Header.Get("If-None-Match"), image.ETag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	http.ServeContent(w, r, "", time.Time{}, image.Content)
}

func validCatalogImageQuery(query url.Values) bool {
	for key, values := range query {
		if (key != "company_id" && key != "v") || len(values) != 1 {
			return false
		}
		if key == "company_id" {
			if _, ok := parseCatalogID(values[0]); !ok {
				return false
			}
		}
		// v est un indice de cache, jamais une preuve d'accès. Une ancienne
		// révision canonique reste donc acceptée et sert l'image actuellement
		// visible après les contrôles Auth/audience habituels.
		if key == "v" && !validImageRevision(values[0]) {
			return false
		}
	}
	return true
}

func parseCatalogProductQuery(rawQuery string) (ProductFilter, bool) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return ProductFilter{}, false
	}
	for key, values := range query {
		if (key != "category_id" && key != "subcategory_id" && key != "q" && key != "page" && key != "limit" && key != "company_id") || len(values) != 1 {
			return ProductFilter{}, false
		}
	}
	filter := ProductFilter{Page: 1, Limit: 40}
	if values, present := query["company_id"]; present {
		if _, ok := parseCatalogID(values[0]); !ok {
			return ProductFilter{}, false
		}
	}
	if values, present := query["category_id"]; present {
		id, ok := parseCatalogID(values[0])
		if !ok {
			return ProductFilter{}, false
		}
		filter.CategoryID = &id
	}
	if values, present := query["subcategory_id"]; present {
		id, ok := parseCatalogID(values[0])
		if !ok {
			return ProductFilter{}, false
		}
		filter.SubcategoryID = &id
	}
	if values, present := query["q"]; present {
		filter.Query = strings.TrimSpace(values[0])
		if !utf8.ValidString(filter.Query) || utf8.RuneCountInString(filter.Query) > 100 {
			return ProductFilter{}, false
		}
	}
	if values, present := query["page"]; present {
		page, ok := parseCatalogPositiveInt(values[0], int64(^uint(0)>>1))
		if !ok {
			return ProductFilter{}, false
		}
		filter.Page = int(page)
	}
	if values, present := query["limit"]; present {
		limit, ok := parseCatalogPositiveInt(values[0], 100)
		if !ok {
			return ProductFilter{}, false
		}
		filter.Limit = int(limit)
	}
	return filter, true
}

func onlyOptionalCompanyContext(query url.Values) bool {
	for key, values := range query {
		if key != "company_id" || len(values) != 1 {
			return false
		}
		if _, ok := parseCatalogID(values[0]); !ok {
			return false
		}
	}
	return true
}

func parseCatalogCategoriesQuery(rawQuery string) (Language, bool) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", false
	}
	for key, values := range query {
		if (key != "company_id" && key != "lang") || len(values) != 1 {
			return "", false
		}
	}
	if values, present := query["company_id"]; present {
		if _, ok := parseCatalogID(values[0]); !ok {
			return "", false
		}
	}
	if values, present := query["lang"]; present {
		return ParseLanguage(values[0])
	}
	return LanguageFR, true
}

func parseCatalogID(value string) (int64, bool) {
	return parseCatalogPositiveInt(value, int64(^uint64(0)>>1))
}

func parseCatalogPositiveInt(value string, maximum int64) (int64, bool) {
	if value == "" || value == "0" || (len(value) > 1 && value[0] == '0') {
		return 0, false
	}
	for i := range value {
		if value[i] < '0' || value[i] > '9' {
			return 0, false
		}
	}
	number, err := strconv.ParseInt(value, 10, 64)
	return number, err == nil && number > 0 && number <= maximum
}

func toCatalogProductDTO(product CatalogProduct, companyID string) (catalogProductDTO, error) {
	normalGross, err := strconv.ParseInt(product.Price.NormalGross.PostgreSQLString(), 10, 64)
	if err != nil {
		return catalogProductDTO{}, err
	}
	effectiveGross, err := strconv.ParseInt(product.Price.EffectiveGross.PostgreSQLString(), 10, 64)
	if err != nil {
		return catalogProductDTO{}, err
	}
	var offer *catalogPromotionOfferDTO
	if product.PromotionOffer != nil {
		finalGross, err := strconv.ParseInt(product.PromotionOffer.FinalGross.PostgreSQLString(), 10, 64)
		if err != nil {
			return catalogProductDTO{}, err
		}
		offer = &catalogPromotionOfferDTO{MinimumQuantity: product.PromotionOffer.MinimumQuantity,
			FinalNetCents: int32(product.PromotionOffer.FinalNet), FinalGrossCents: finalGross}
	}
	id := strconv.FormatInt(product.ID, 10)
	return catalogProductDTO{
		ID: id, Reference: product.Reference, Name: product.Name, Detail: product.Detail,
		CategoryID: strconv.FormatInt(product.CategoryID, 10), SubcategoryID: strconv.FormatInt(product.SubcategoryID, 10),
		Price: catalogPriceDTO{NormalNetCents: int32(product.Price.NormalNet), EffectiveNetCents: int32(product.Price.EffectiveNet),
			NormalGrossCents: normalGross, EffectiveGrossCents: effectiveGross,
			VATRate: product.Price.VATRate.PostgreSQLString(), IsPromotional: product.Price.IsPromotional},
		PromotionOffer: offer,
		Unit:           product.Unit, UnitQuantity: product.UnitQuantity, UnitContentValue: product.UnitContentValue,
		UnitContentUnit: product.UnitContentUnit, WeightKg: product.WeightKg, Origin: product.Origin,
		Available:    product.Available,
		ImageURL:     catalogImageURL(id, "image", product.ImageRevision, companyID),
		ThumbnailURL: catalogImageURL(id, "image/320", product.ImageRevision, companyID),
		HasImage:     product.HasImage,
	}, nil
}

func queryCompanyID(query url.Values) string {
	values := query["company_id"]
	if len(values) == 1 {
		return values[0]
	}
	return ""
}

func catalogImageURL(productID, suffix string, revision *string, companyID string) string {
	path := "/catalog/products/" + productID + "/" + suffix
	query := make([]string, 0, 2)
	if revision != nil {
		query = append(query, "v="+url.QueryEscape(*revision))
	}
	if companyID != "" {
		query = append(query, "company_id="+url.QueryEscape(companyID))
	}
	if len(query) == 0 {
		return path
	}
	return path + "?" + strings.Join(query, "&")
}

func setCatalogJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}

func writeCatalogInvalidRequest(w http.ResponseWriter) {
	writeCatalogError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
}

func writeCatalogInternalError(w http.ResponseWriter) {
	writeCatalogError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
}

func writeCatalogError(w http.ResponseWriter, status int, code, message string) {
	setCatalogJSONHeaders(w)
	writeCatalogJSON(w, status, catalogErrorEnvelope{Error: catalogErrorDTO{Code: code, Message: message}})
}

func writeCatalogJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
