package products

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
)

const maxProductImportBody = 8 * 1024 * 1024
const maxProductImportProducts = 10_000

type productImportValidationService interface {
	ValidateProductImport(context.Context, ProductImportDocument) (ProductImportPlan, error)
}

type productImportMutationService interface {
	ImportProducts(context.Context, ProductImportDocument) (ProductImportPlan, error)
}

type productImportDocumentRequest struct {
	SchemaVersion int                           `json:"schema_version"`
	ExportedAt    string                        `json:"exported_at"`
	ProductCount  int                           `json:"product_count"`
	Products      []productImportProductRequest `json:"products"`
}

type productImportProductRequest struct {
	ID                string                            `json:"id"`
	Reference         string                            `json:"reference"`
	ExpectedUpdatedAt string                            `json:"expected_updated_at"`
	Name              string                            `json:"name"`
	Detail            *string                           `json:"detail"`
	Unit              string                            `json:"unit"`
	UnitQuantity      *string                           `json:"unit_quantity"`
	UnitContentValue  *string                           `json:"unit_content_value"`
	UnitContentUnit   *string                           `json:"unit_content_unit"`
	WeightKg          *string                           `json:"weight_kg"`
	Origin            *string                           `json:"origin"`
	TaxCategoryID     string                            `json:"tax_category_id"`
	MinimumStock      string                            `json:"minimum_stock"`
	Publications      []productImportPublicationRequest `json:"publications"`
}

type productImportPublicationRequest struct {
	CustomerType  string `json:"customer_type"`
	CategoryID    string `json:"category_id"`
	SubcategoryID string `json:"subcategory_id"`
	PriceCents    int32  `json:"price_cents"`
	Active        bool   `json:"active"`
}

var (
	productImportRootKeys    = keySet("schema_version", "exported_at", "product_count", "products")
	productImportProductKeys = keySet("id", "reference", "expected_updated_at", "name", "detail", "unit", "unit_quantity",
		"unit_content_value", "unit_content_unit", "weight_kg", "origin", "tax_category_id", "minimum_stock", "publications")
	productImportPublicationKeys = keySet("customer_type", "category_id", "subcategory_id", "price_cents", "active")
)

func (h *Handler) ValidateImport(w http.ResponseWriter, r *http.Request) {
	h.handleProductImport(w, r, false)
}

func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	h.handleProductImport(w, r, true)
}

func (h *Handler) handleProductImport(w http.ResponseWriter, r *http.Request, apply bool) {
	setProductJSONHeaders(w)
	request, failure := decodeProductImportRequest(r)
	if failure != nil {
		writeProductError(w, failure.status, failure.code, failure.message)
		return
	}
	document, failure := toProductImportDocument(request)
	if failure != nil {
		writeProductError(w, failure.status, failure.code, failure.message)
		return
	}
	var plan ProductImportPlan
	var err error
	if apply {
		service, ok := h.service.(productImportMutationService)
		if !ok {
			writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
			return
		}
		plan, err = service.ImportProducts(r.Context(), document)
	} else {
		service, ok := h.service.(productImportValidationService)
		if !ok {
			writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
			return
		}
		plan, err = service.ValidateProductImport(r.Context(), document)
	}
	if err != nil {
		writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	status := http.StatusOK
	if !plan.Valid {
		status = http.StatusUnprocessableEntity
		if plan.HasStale {
			status = http.StatusConflict
		}
	}
	writeProductJSON(w, status, plan)
}

type productImportRequestFailure struct {
	status        int
	code, message string
}

func decodeProductImportRequest(r *http.Request) (productImportDocumentRequest, *productImportRequestFailure) {
	mediaType, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	charset, hasCharset := parameters["charset"]
	if err != nil || mediaType != "application/json" || (hasCharset && !strings.EqualFold(charset, "utf-8")) {
		return productImportDocumentRequest{}, &productImportRequestFailure{http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis."}
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxProductImportBody+1))
	if err != nil {
		return productImportDocumentRequest{}, invalidProductImportRequest()
	}
	if len(payload) > maxProductImportBody {
		return productImportDocumentRequest{}, &productImportRequestFailure{http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux."}
	}
	trimmed := bytes.TrimSpace(payload)
	if !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		return productImportDocumentRequest{}, invalidProductImportRequest()
	}
	if err = rejectDuplicateProductJSONFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		return productImportDocumentRequest{}, invalidProductImportRequest()
	}
	if err = validateProductImportShape(payload); err != nil {
		return productImportDocumentRequest{}, invalidProductImportRequest()
	}
	var request productImportDocumentRequest
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&request); err != nil {
		return productImportDocumentRequest{}, invalidProductImportRequest()
	}
	var extra any
	if err = decoder.Decode(&extra); err != io.EOF {
		return productImportDocumentRequest{}, invalidProductImportRequest()
	}
	return request, nil
}

func validateProductImportShape(payload []byte) error {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(payload, &root); err != nil || !sameKeys(root, productImportRootKeys) {
		return errors.New("invalid import root")
	}
	var products []json.RawMessage
	if err := json.Unmarshal(root["products"], &products); err != nil || products == nil {
		return errors.New("invalid import products")
	}
	for _, rawProduct := range products {
		var product map[string]json.RawMessage
		if err := json.Unmarshal(rawProduct, &product); err != nil || !sameKeys(product, productImportProductKeys) {
			return errors.New("invalid import product")
		}
		var publications []json.RawMessage
		if err := json.Unmarshal(product["publications"], &publications); err != nil || publications == nil {
			return errors.New("invalid import publications")
		}
		for _, rawPublication := range publications {
			var publication map[string]json.RawMessage
			if err := json.Unmarshal(rawPublication, &publication); err != nil || !sameKeys(publication, productImportPublicationKeys) {
				return errors.New("invalid import publication")
			}
		}
	}
	return nil
}

func toProductImportDocument(request productImportDocumentRequest) (ProductImportDocument, *productImportRequestFailure) {
	if request.SchemaVersion != productExportSchemaVersion {
		return ProductImportDocument{}, &productImportRequestFailure{http.StatusBadRequest, "unsupported_schema_version", "Version du schéma d'import non supportée."}
	}
	exportedAt, err := time.Parse(time.RFC3339Nano, request.ExportedAt)
	if err != nil || request.ProductCount != len(request.Products) || len(request.Products) > maxProductImportProducts {
		return ProductImportDocument{}, invalidProductImportRequest()
	}
	document := ProductImportDocument{SchemaVersion: request.SchemaVersion, ExportedAt: exportedAt, ProductCount: request.ProductCount, Products: make([]ProductImportProduct, len(request.Products))}
	for index, raw := range request.Products {
		id, idOK := parseProductID(raw.ID)
		taxID, taxOK := parseProductID(raw.TaxCategoryID)
		expected, timeErr := time.Parse(time.RFC3339Nano, raw.ExpectedUpdatedAt)
		if !idOK || !taxOK || timeErr != nil || expected.IsZero() {
			return ProductImportDocument{}, invalidProductImportRequest()
		}
		product := ProductImportProduct{ID: id, Reference: raw.Reference, ExpectedUpdatedAt: expected, Name: raw.Name, Detail: raw.Detail,
			Unit: raw.Unit, UnitQuantity: raw.UnitQuantity, UnitContentValue: raw.UnitContentValue, UnitContentUnit: raw.UnitContentUnit,
			WeightKg: raw.WeightKg, Origin: raw.Origin, TaxCategoryID: taxID, MinimumStock: raw.MinimumStock,
			Publications: make([]ProductImportPublication, len(raw.Publications))}
		for publicationIndex, rawPublication := range raw.Publications {
			categoryID, categoryOK := parseProductID(rawPublication.CategoryID)
			subcategoryID, subcategoryOK := parseProductID(rawPublication.SubcategoryID)
			if !categoryOK || !subcategoryOK {
				return ProductImportDocument{}, invalidProductImportRequest()
			}
			product.Publications[publicationIndex] = ProductImportPublication{Audience: catalogaudience.Audience(rawPublication.CustomerType), CategoryID: categoryID,
				SubcategoryID: subcategoryID, PriceCents: rawPublication.PriceCents, Active: rawPublication.Active}
		}
		document.Products[index] = product
	}
	return document, nil
}

func invalidProductImportRequest() *productImportRequestFailure {
	return &productImportRequestFailure{http.StatusBadRequest, "invalid_request", "Requête invalide."}
}

func keySet(keys ...string) map[string]struct{} {
	result := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		result[key] = struct{}{}
	}
	return result
}

func sameKeys(object map[string]json.RawMessage, expected map[string]struct{}) bool {
	if len(object) != len(expected) {
		return false
	}
	for key := range object {
		if _, ok := expected[key]; !ok {
			return false
		}
	}
	return true
}
