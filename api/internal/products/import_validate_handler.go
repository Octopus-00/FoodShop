package products

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/auth"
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

type productImportV2MutationService interface {
	ImportProductsV2(context.Context, ProductImportV2Command) (ProductImportPlan, error)
}

type productImportDocumentRequest struct {
	SchemaVersion int                           `json:"schema_version"`
	ExportedAt    string                        `json:"exported_at"`
	ProductCount  int                           `json:"product_count"`
	Products      []productImportProductRequest `json:"products"`
}

type productImportDocumentRequestV2 struct {
	SchemaVersion int                             `json:"schema_version"`
	ProductCount  int                             `json:"product_count"`
	Products      []productImportProductRequestV2 `json:"products"`
}

type productImportProductRequestV2 struct {
	Operation         string                            `json:"operation"`
	ImportID          json.RawMessage                   `json:"import_id"`
	ID                json.RawMessage                   `json:"id"`
	Reference         json.RawMessage                   `json:"reference"`
	ExpectedUpdatedAt json.RawMessage                   `json:"expected_updated_at"`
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
	productImportV2RootKeys      = keySet("schema_version", "product_count", "products")
	productImportV2ProductKeys   = keySet("operation", "import_id", "id", "reference", "expected_updated_at", "name", "detail", "unit",
		"unit_quantity", "unit_content_value", "unit_content_unit", "weight_kg", "origin", "tax_category_id", "minimum_stock", "publications")
	productImportV2RequiredProductKeys = keySet("name", "detail", "unit", "unit_quantity", "unit_content_value", "unit_content_unit",
		"weight_kg", "origin", "tax_category_id", "minimum_stock", "publications")
)

func (h *Handler) ValidateImport(w http.ResponseWriter, r *http.Request) {
	h.handleProductImport(w, r, false)
}

func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	h.handleProductImport(w, r, true)
}

// Le serveur lit et parse lui-même le document JSON avant de choisir le moteur
// de schéma. Validate construit seulement un plan ; Import confie ce même plan
// à une frontière transactionnelle qui applique les mutations autorisées.
func (h *Handler) handleProductImport(w http.ResponseWriter, r *http.Request, apply bool) {
	setProductJSONHeaders(w)
	payload, failure := decodeProductImportRequest(r)
	if failure != nil {
		writeProductError(w, failure.status, failure.code, failure.message)
		return
	}
	document, failure := toProductImportDocument(payload, true)
	if failure != nil {
		writeProductError(w, failure.status, failure.code, failure.message)
		return
	}
	var plan ProductImportPlan
	var err error
	if apply {
		if document.SchemaVersion == 2 {
			plan, err = h.importProductsV2(r, payload, document)
		} else {
			service, ok := h.service.(productImportMutationService)
			if !ok {
				writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
				return
			}
			plan, err = service.ImportProducts(r.Context(), document)
		}
	} else {
		service, ok := h.service.(productImportValidationService)
		if !ok {
			writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
			return
		}
		plan, err = service.ValidateProductImport(r.Context(), document)
	}
	var requestError productImportHTTPError
	// errors.As récupère les données structurées d'une erreur HTTP même si une
	// couche l'a enveloppée. Les autres erreurs ne quittent pas le serveur : seule
	// l'enveloppe internal_error neutre est exposée au client.
	if errors.As(err, &requestError) {
		writeProductError(w, requestError.status, requestError.code, requestError.message)
		return
	}
	if errors.Is(err, ErrProductImportIdempotencyConflict) {
		writeProductError(w, http.StatusConflict, "idempotency_conflict", "Cette clé d'idempotence est déjà associée à un autre document.")
		return
	}
	if err != nil {
		writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	plan.SchemaVersion = document.SchemaVersion
	status := http.StatusOK
	if !plan.Valid {
		status = http.StatusUnprocessableEntity
		if plan.HasStale {
			status = http.StatusConflict
		}
	}
	writeProductJSON(w, status, plan)
}

func (h *Handler) importProductsV2(r *http.Request, payload []byte, document ProductImportDocument) (ProductImportPlan, error) {
	// L'identité logique d'une exécution V2 combine l'Admin, sa clé et l'empreinte
	// exacte du body reçu. La même clé rejoue ce body mais refuse un body différent.
	values := r.Header.Values("Idempotency-Key")
	if len(values) == 0 || values[0] == "" {
		return ProductImportPlan{}, productImportHTTPError{status: http.StatusBadRequest, code: "missing_idempotency_key", message: "Header Idempotency-Key requis."}
	}
	if len(values) != 1 || validateProductImportExecutionIdentity(1, values[0]) != nil {
		return ProductImportPlan{}, productImportHTTPError{status: http.StatusBadRequest, code: "invalid_idempotency_key", message: "Header Idempotency-Key invalide."}
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || identity.UserID <= 0 {
		return ProductImportPlan{}, errors.New("authenticated Admin identity unavailable")
	}
	service, ok := h.service.(productImportV2MutationService)
	if !ok {
		return ProductImportPlan{}, errors.New("product import V2 mutation service unavailable")
	}
	return service.ImportProductsV2(r.Context(), ProductImportV2Command{
		Document: document, AdminUserID: identity.UserID, IdempotencyKey: values[0], RequestSHA256: sha256.Sum256(payload),
	})
}

type productImportHTTPError struct {
	status        int
	code, message string
}

func (e productImportHTTPError) Error() string { return e.code }

type productImportRequestFailure struct {
	status        int
	code, message string
}

func decodeProductImportRequest(r *http.Request) ([]byte, *productImportRequestFailure) {
	mediaType, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	charset, hasCharset := parameters["charset"]
	if err != nil || mediaType != "application/json" || (hasCharset && !strings.EqualFold(charset, "utf-8")) {
		return nil, &productImportRequestFailure{http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis."}
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxProductImportBody+1))
	if err != nil {
		return nil, invalidProductImportRequest()
	}
	if len(payload) > maxProductImportBody {
		return nil, &productImportRequestFailure{http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux."}
	}
	trimmed := bytes.TrimSpace(payload)
	if !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, invalidProductImportRequest()
	}
	if err = rejectDuplicateProductJSONFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		return nil, invalidProductImportRequest()
	}
	return payload, nil
}

func validateProductImportShapeV1(payload []byte) error {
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

func toProductImportDocument(payload []byte, allowV2 bool) (ProductImportDocument, *productImportRequestFailure) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(payload, &root); err != nil {
		return ProductImportDocument{}, invalidProductImportRequest()
	}
	var schemaVersion int
	if raw, exists := root["schema_version"]; !exists || json.Unmarshal(raw, &schemaVersion) != nil {
		return ProductImportDocument{}, invalidProductImportRequest()
	}
	switch schemaVersion {
	case productExportSchemaVersion:
		if err := validateProductImportShapeV1(payload); err != nil {
			return ProductImportDocument{}, invalidProductImportRequest()
		}
		var request productImportDocumentRequest
		if err := decodeStrictProductImportJSON(payload, &request); err != nil {
			return ProductImportDocument{}, invalidProductImportRequest()
		}
		return toProductImportDocumentV1(request)
	case 2:
		if !allowV2 {
			return ProductImportDocument{}, unsupportedProductImportSchema()
		}
		return toProductImportDocumentV2(payload)
	default:
		return ProductImportDocument{}, unsupportedProductImportSchema()
	}
}

func toProductImportDocumentV1(request productImportDocumentRequest) (ProductImportDocument, *productImportRequestFailure) {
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

func toProductImportDocumentV2(payload []byte) (ProductImportDocument, *productImportRequestFailure) {
	if err := validateProductImportShapeV2(payload); err != nil {
		return ProductImportDocument{}, invalidProductImportRequest()
	}
	var request productImportDocumentRequestV2
	if err := decodeStrictProductImportJSON(payload, &request); err != nil {
		return ProductImportDocument{}, invalidProductImportRequest()
	}
	if request.SchemaVersion != 2 || request.ProductCount != len(request.Products) || len(request.Products) > maxProductImportProducts {
		return ProductImportDocument{}, invalidProductImportRequest()
	}
	var rawRoot map[string]json.RawMessage
	_ = json.Unmarshal(payload, &rawRoot)
	var rawProducts []json.RawMessage
	_ = json.Unmarshal(rawRoot["products"], &rawProducts)
	document := ProductImportDocument{SchemaVersion: 2, ProductCount: request.ProductCount, Products: make([]ProductImportProduct, len(request.Products))}
	for index, raw := range request.Products {
		taxID, taxOK := parseProductID(raw.TaxCategoryID)
		if !taxOK {
			return ProductImportDocument{}, invalidProductImportRequest()
		}
		product := ProductImportProduct{
			Operation: raw.Operation, Name: raw.Name, Detail: raw.Detail, Unit: raw.Unit, UnitQuantity: raw.UnitQuantity,
			UnitContentValue: raw.UnitContentValue, UnitContentUnit: raw.UnitContentUnit, WeightKg: raw.WeightKg,
			Origin: raw.Origin, TaxCategoryID: taxID, MinimumStock: raw.MinimumStock,
			Publications: make([]ProductImportPublication, len(raw.Publications)),
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(rawProducts[index], &fields)
		readProductImportV2Identity(fields, &product)
		for publicationIndex, rawPublication := range raw.Publications {
			categoryID, categoryOK := parseProductID(rawPublication.CategoryID)
			subcategoryID, subcategoryOK := parseProductID(rawPublication.SubcategoryID)
			if !categoryOK || !subcategoryOK {
				return ProductImportDocument{}, invalidProductImportRequest()
			}
			product.Publications[publicationIndex] = ProductImportPublication{
				Audience: catalogaudience.Audience(rawPublication.CustomerType), CategoryID: categoryID,
				SubcategoryID: subcategoryID, PriceCents: rawPublication.PriceCents, Active: rawPublication.Active,
			}
		}
		document.Products[index] = product
	}
	return document, nil
}

func validateProductImportShapeV2(payload []byte) error {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(payload, &root); err != nil || !sameKeys(root, productImportV2RootKeys) {
		return errors.New("invalid import V2 root")
	}
	var products []json.RawMessage
	if err := json.Unmarshal(root["products"], &products); err != nil || products == nil {
		return errors.New("invalid import V2 products")
	}
	for _, rawProduct := range products {
		var product map[string]json.RawMessage
		if err := json.Unmarshal(rawProduct, &product); err != nil || !onlyKeys(product, productImportV2ProductKeys) || !containsKeys(product, productImportV2RequiredProductKeys) {
			return errors.New("invalid import V2 product")
		}
		var publications []json.RawMessage
		if err := json.Unmarshal(product["publications"], &publications); err != nil || publications == nil {
			return errors.New("invalid import V2 publications")
		}
		for _, rawPublication := range publications {
			var publication map[string]json.RawMessage
			if err := json.Unmarshal(rawPublication, &publication); err != nil || !sameKeys(publication, productImportPublicationKeys) {
				return errors.New("invalid import V2 publication")
			}
		}
	}
	return nil
}

func readProductImportV2Identity(fields map[string]json.RawMessage, product *ProductImportProduct) {
	if raw, exists := fields["import_id"]; exists {
		product.identity.ImportID = true
		_ = json.Unmarshal(raw, &product.ImportID)
	}
	if raw, exists := fields["id"]; exists {
		product.identity.ID = true
		var value string
		if json.Unmarshal(raw, &value) == nil {
			product.ID, product.identity.IDValid = parseProductID(value)
		}
	}
	if raw, exists := fields["reference"]; exists {
		product.identity.Reference = true
		_ = json.Unmarshal(raw, &product.Reference)
	}
	if raw, exists := fields["expected_updated_at"]; exists {
		product.identity.ExpectedUpdatedAt = true
		var value string
		if json.Unmarshal(raw, &value) == nil {
			product.ExpectedUpdatedAt, _ = time.Parse(time.RFC3339Nano, value)
			product.identity.ExpectedUpdatedAtValid = !product.ExpectedUpdatedAt.IsZero()
		}
	}
}

func decodeStrictProductImportJSON(payload []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("trailing import JSON")
	}
	return nil
}

func unsupportedProductImportSchema() *productImportRequestFailure {
	return &productImportRequestFailure{http.StatusBadRequest, "unsupported_schema_version", "Version du schéma d'import non supportée."}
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

func onlyKeys(object map[string]json.RawMessage, allowed map[string]struct{}) bool {
	for key := range object {
		if _, ok := allowed[key]; !ok {
			return false
		}
	}
	return true
}

func containsKeys(object map[string]json.RawMessage, required map[string]struct{}) bool {
	for key := range required {
		if _, ok := object[key]; !ok {
			return false
		}
	}
	return true
}
