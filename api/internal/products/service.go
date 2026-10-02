package products

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/productimage"
	"foodshop/api/internal/storage"
	"foodshop/api/internal/subcategories"
)

var (
	ErrValidation                  = errors.New("product validation failed")
	ErrCategoryNotFound            = errors.New("category not found")
	ErrSubcategoryNotFound         = errors.New("subcategory not found")
	ErrCategorySubcategoryMismatch = errors.New("category and subcategory mismatch")
	ErrTaxCategoryInactive         = errors.New("tax category inactive")
)

// ValidationError conserve le champ fautif sans figer un format de réponse HTTP.
type ValidationError struct{ Field, Reason string }

func (e ValidationError) Error() string { return e.Field + ": " + e.Reason }
func (e ValidationError) Unwrap() error { return ErrValidation }

type ProductRepository interface {
	Create(context.Context, CreateParams) (AdminProduct, error)
	GetByID(context.Context, int64) (AdminProduct, error)
	List(context.Context, ListParams) (ListResult, error)
	Update(context.Context, int64, UpdateParams) (AdminProduct, error)
	Delete(context.Context, int64) error
	GetTaxCategoryByID(context.Context, int64) (TaxCategory, error)
}
type CategoryReader interface {
	List(context.Context, catalogaudience.Audience) ([]categories.Category, error)
}
type SubcategoryReader interface {
	List(context.Context, catalogaudience.Audience) ([]subcategories.Subcategory, error)
}

type ProductImageRepository interface {
	ReplaceImage(context.Context, int64, string) (AdminProduct, error)
	RemoveImage(context.Context, int64) error
}

type Service struct {
	repository      ProductRepository
	categories      CategoryReader
	subcategories   SubcategoryReader
	images          ProductImageRepository
	imageStore      storage.ImageStore
	imageFamilies   storage.ProductImageFamilyStore
	renderThumbnail func([]byte) (productimage.Thumbnail, error)
}

// imageStore reste optionnel tant que le wiring HTTP image n'existe pas. Le
// repository concret satisfait ProductImageRepository ; les anciens doubles de
// tests CRUD n'ont pas besoin d'implémenter des méthodes qu'ils n'utilisent pas.
func NewProductService(repository ProductRepository, categories CategoryReader, subcategories SubcategoryReader, imageStore ...storage.ImageStore) *Service {
	service := &Service{repository: repository, categories: categories, subcategories: subcategories,
		renderThumbnail: productimage.RenderThumbnail}
	service.images, _ = repository.(ProductImageRepository)
	if len(imageStore) > 0 {
		service.imageStore = imageStore[0]
		service.imageFamilies, _ = imageStore[0].(storage.ProductImageFamilyStore)
	}
	return service
}

type CreateInput struct {
	Reference, Name                                                   string
	Detail                                                            *string
	CategoryID, SubcategoryID                                         int64
	PriceCents                                                        int32
	Unit                                                              string
	UnitQuantity, UnitContentValue, UnitContentUnit, WeightKg, Origin *string
	TaxCategoryID                                                     int64
	MinimumStock                                                      string
	Active                                                            bool
	InitialStock                                                      string
	CreatedBy                                                         *int64
}

type UpdateInput struct {
	Name                                                              string
	Detail                                                            *string
	CategoryID, SubcategoryID                                         int64
	PriceCents                                                        int32
	Unit                                                              string
	UnitQuantity, UnitContentValue, UnitContentUnit, WeightKg, Origin *string
	TaxCategoryID                                                     int64
	MinimumStock                                                      string
	Active                                                            bool
}

type ListInput struct {
	Search      string
	Page, Limit int
}

// ProductImage ne contient ni storage_key ni chemin local. Content est seekable
// pour http.ServeContent ; Close libère le fichier custom ou ne fait rien pour
// le petit asset embarqué.
type ProductImage struct {
	ContentType string
	Content     io.ReadSeeker
	Size        int64
	ETag        string
	Close       func() error
}

func (s *Service) Create(ctx context.Context, input CreateInput) (AdminProduct, error) {
	p, err := validateCreate(input)
	if err != nil {
		return AdminProduct{}, err
	}
	if err = s.validateCategoryPair(ctx, p.CategoryID, p.SubcategoryID); err != nil {
		return AdminProduct{}, err
	}
	tax, err := s.repository.GetTaxCategoryByID(ctx, p.TaxCategoryID)
	if err != nil {
		return AdminProduct{}, mapServiceError("create tax category", err)
	}
	if !tax.Active {
		return AdminProduct{}, ErrTaxCategoryInactive
	}
	result, err := s.repository.Create(ctx, p)
	if err != nil {
		return AdminProduct{}, mapServiceError("create", err)
	}
	return result, nil
}

func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (AdminProduct, error) {
	if id <= 0 {
		return AdminProduct{}, invalid("id", "must be greater than zero")
	}
	p, err := validateUpdate(input)
	if err != nil {
		return AdminProduct{}, err
	}
	current, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return AdminProduct{}, mapServiceError("update get", err)
	}
	if err = s.validateCategoryPair(ctx, p.CategoryID, p.SubcategoryID); err != nil {
		return AdminProduct{}, err
	}
	// Une catégorie fiscale devenue inactive reste valable tant que l'UPDATE ne la
	// remplace pas. Seule une nouvelle sélection déclenche le contrôle active.
	if p.TaxCategoryID != current.TaxCategoryID {
		tax, lookupErr := s.repository.GetTaxCategoryByID(ctx, p.TaxCategoryID)
		if lookupErr != nil {
			return AdminProduct{}, mapServiceError("update tax category", lookupErr)
		}
		if !tax.Active {
			return AdminProduct{}, ErrTaxCategoryInactive
		}
	}
	result, err := s.repository.Update(ctx, id, p)
	if err != nil {
		return AdminProduct{}, mapServiceError("update", err)
	}
	return result, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (AdminProduct, error) {
	if id <= 0 {
		return AdminProduct{}, invalid("id", "must be greater than zero")
	}
	p, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return AdminProduct{}, mapServiceError("get", err)
	}
	return p, nil
}

func (s *Service) List(ctx context.Context, input ListInput) (ListResult, error) {
	if input.Page < 0 {
		return ListResult{}, invalid("page", "must not be negative")
	}
	if input.Limit < 0 {
		return ListResult{}, invalid("limit", "must not be negative")
	}
	if input.Limit > 100 {
		return ListResult{}, invalid("limit", "must not exceed 100")
	}
	if input.Page == 0 {
		input.Page = 1
	}
	if input.Limit == 0 {
		input.Limit = 80
	}
	input.Search = strings.Trim(input.Search, " ")
	if !utf8.ValidString(input.Search) {
		return ListResult{}, invalid("search", "must be valid UTF-8")
	}
	result, err := s.repository.List(ctx, ListParams{Search: input.Search, Page: input.Page, Limit: input.Limit})
	if err != nil {
		return ListResult{}, serviceError("list", err)
	}
	return result, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return invalid("id", "must be greater than zero")
	}
	if err := s.repository.Delete(ctx, id); err != nil {
		return mapServiceError("delete", err)
	}
	return nil
}

const (
	maxImageBytes = storage.MaxImageBytes
)

// ReplaceImage copie d'abord un flux borné. Chaque étape reçoit ensuite un
// bytes.Reader neuf : la validation ne peut donc pas consommer les octets qui
// doivent être écrits. L'extension vient exclusivement du format décodé.
func (s *Service) ReplaceImage(ctx context.Context, productID int64, source io.Reader) (AdminProduct, error) {
	if productID <= 0 {
		return AdminProduct{}, invalid("id", "must be greater than zero")
	}
	if source == nil {
		return AdminProduct{}, invalid("file", "must not be empty")
	}
	data, err := io.ReadAll(io.LimitReader(source, maxImageBytes+1))
	if err != nil {
		return AdminProduct{}, serviceError("read image", err)
	}
	if len(data) == 0 {
		return AdminProduct{}, invalid("file", "must not be empty")
	}
	if len(data) > maxImageBytes {
		return AdminProduct{}, invalid("file", "must not exceed 5 MiB")
	}
	extension, err := validateImage(data)
	if err != nil {
		return AdminProduct{}, err
	}
	if s.imageFamilies == nil || s.images == nil || s.renderThumbnail == nil {
		return AdminProduct{}, serviceError("replace image dependencies", errors.New("image dependencies unavailable"))
	}
	thumbnail, err := s.renderThumbnail(data)
	if err != nil {
		return AdminProduct{}, serviceError("render image thumbnail", err)
	}
	newKey, err := s.imageFamilies.Save(ctx, productID, extension, bytes.NewReader(data))
	if err != nil {
		return AdminProduct{}, serviceError("save image", err)
	}
	if _, err = s.imageFamilies.SaveProductThumbnail(ctx, newKey, bytes.NewReader(thumbnail.Data)); err != nil {
		return AdminProduct{}, s.compensateImageFamily(ctx, newKey, "save image thumbnail", err)
	}
	product, repositoryErr := s.images.ReplaceImage(ctx, productID, newKey)
	if repositoryErr == nil {
		return product, nil
	}
	// Le nouveau fichier n'est référencé par aucun commit si PostgreSQL échoue.
	// Sa suppression est donc une compensation, sans toucher à l'ancienne image.
	if compensationErr := s.imageFamilies.RemoveProductImageFamily(context.WithoutCancel(ctx), newKey); compensationErr != nil {
		return AdminProduct{}, serviceError("replace image compensation", imageCompensationCause{primary: repositoryErr, compensation: compensationErr})
	}
	return AdminProduct{}, mapServiceError("replace image", repositoryErr)
}

func (s *Service) compensateImageFamily(ctx context.Context, key, operation string, primary error) error {
	if compensationErr := s.imageFamilies.RemoveProductImageFamily(context.WithoutCancel(ctx), key); compensationErr != nil {
		return serviceError(operation+" compensation", imageCompensationCause{primary: primary, compensation: compensationErr})
	}
	return serviceError(operation, primary)
}

// RemoveImage ne supprime pas le fichier physique : le Repository met la clé
// courante dans l'Outbox, que le worker filedeletion traite après le commit.
func (s *Service) RemoveImage(ctx context.Context, productID int64) error {
	if productID <= 0 {
		return invalid("id", "must be greater than zero")
	}
	if s.images == nil {
		return serviceError("remove image dependencies", errors.New("image repository unavailable"))
	}
	if err := s.images.RemoveImage(ctx, productID); err != nil {
		return mapServiceError("remove image", err)
	}
	return nil
}

// GetImage choisit le placeholder uniquement quand image_path est NULL. Si la
// DB référence une image custom absente, l'erreur reste technique : un fallback
// silencieux masquerait une incohérence du stockage.
func (s *Service) GetImage(ctx context.Context, productID int64) (ProductImage, error) {
	if productID <= 0 {
		return ProductImage{}, invalid("id", "must be greater than zero")
	}
	product, err := s.repository.GetByID(ctx, productID)
	if err != nil {
		return ProductImage{}, mapServiceError("get image product", err)
	}
	image, err := OpenProductImage(ctx, s.imageStore, product.ImagePath)
	if err != nil {
		return ProductImage{}, serviceError("open product image", err)
	}
	return image, nil
}

// OpenProductImage partage la lecture sûre entre les frontières Admin et
// Catalogue. Le caller doit avoir vérifié au préalable la visibilité du Product.
func OpenProductImage(ctx context.Context, imageStore storage.ImageStore, imagePath *string) (ProductImage, error) {
	if imagePath == nil {
		reader := bytes.NewReader(defaultProductImage)
		return ProductImage{ContentType: "image/png", Content: reader, Size: int64(len(defaultProductImage)),
			ETag: imageETag("default", string(defaultProductImage)), Close: func() error { return nil }}, nil
	}
	if imageStore == nil {
		return ProductImage{}, errors.New("image store unavailable")
	}
	opened, err := imageStore.Open(ctx, *imagePath)
	if err != nil {
		return ProductImage{}, err
	}
	return productImageFromOpened(opened, "custom", *imagePath)
}

// OpenProductThumbnail ouvre uniquement la variante 320 déjà publiée. Son ETag
// possède un namespace distinct de l'original même lorsque les octets encodés
// auraient fortuitement le même hash ou la même taille.
func OpenProductThumbnail(ctx context.Context, imageStore storage.ProductImageFamilyStore, originalPath string) (ProductImage, error) {
	if imageStore == nil {
		return ProductImage{}, errors.New("product image family store unavailable")
	}
	opened, err := imageStore.OpenProductThumbnail(ctx, originalPath)
	if err != nil {
		return ProductImage{}, err
	}
	return productImageFromOpened(opened, "thumbnail", originalPath)
}

// OpenProductThumbnailFallback sert temporairement l'original sous l'identité
// cache de la ressource thumbnail. Le contenu peut être identique, mais son
// ETag reste distinct de celui de l'endpoint original.
func OpenProductThumbnailFallback(ctx context.Context, imageStore storage.ImageStore, originalPath string) (ProductImage, error) {
	if imageStore == nil {
		return ProductImage{}, errors.New("image store unavailable")
	}
	opened, err := imageStore.Open(ctx, originalPath)
	if err != nil {
		return ProductImage{}, err
	}
	return productImageFromOpened(opened, "thumbnail-fallback", originalPath)
}

func productImageFromOpened(opened storage.OpenedImage, etagNamespace, identity string) (ProductImage, error) {
	contentType, err := detectStoredImageType(opened.Content)
	if err != nil {
		_ = opened.Content.Close()
		return ProductImage{}, err
	}
	return ProductImage{ContentType: contentType, Content: opened.Content, Size: opened.Size,
		ETag: imageETag(etagNamespace, identity), Close: opened.Content.Close}, nil
}

func detectStoredImageType(content io.ReadSeeker) (string, error) {
	header := make([]byte, 512)
	n, err := content.Read(header)
	if err != nil && err != io.EOF {
		return "", err
	}
	if _, err = content.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	typeName := http.DetectContentType(header[:n])
	if typeName != "image/jpeg" && typeName != "image/png" {
		return "", errors.New("stored image has invalid type")
	}
	return typeName, nil
}

func imageETag(namespace, value string) string {
	sum := sha256.Sum256([]byte(namespace + "\x00" + value))
	return fmt.Sprintf("\"%x\"", sum)
}

func validateImage(data []byte) (string, error) {
	extension, err := storage.ValidateImage(data)
	if err != nil {
		return "", invalid("file", err.Error())
	}
	return extension, nil
}

type imageCompensationCause struct{ primary, compensation error }

func (imageCompensationCause) Error() string     { return "image compensation failed" }
func (e imageCompensationCause) Unwrap() []error { return []error{e.primary, e.compensation} }

func (s *Service) validateCategoryPair(ctx context.Context, categoryID, subcategoryID int64) error {
	if categoryID <= 0 {
		return invalid("category_id", "must be greater than zero")
	}
	if subcategoryID <= 0 {
		return invalid("subcategory_id", "must be greater than zero")
	}
	categoriesList, err := s.categories.List(ctx, catalogaudience.Individual)
	if err != nil {
		return serviceError("list categories", err)
	}
	foundCategory := false
	for _, category := range categoriesList {
		if category.ID == categoryID {
			foundCategory = true
			break
		}
	}
	if !foundCategory {
		return ErrCategoryNotFound
	}
	subcategoriesList, err := s.subcategories.List(ctx, catalogaudience.Individual)
	if err != nil {
		return serviceError("list subcategories", err)
	}
	for _, subcategory := range subcategoriesList {
		if subcategory.ID == subcategoryID {
			if subcategory.CategoryID != categoryID {
				return ErrCategorySubcategoryMismatch
			}
			return nil
		}
	}
	return ErrSubcategoryNotFound
}

func validateCreate(in CreateInput) (CreateParams, error) {
	reference, err := requiredText("reference", in.Reference, 50)
	if err != nil {
		return CreateParams{}, err
	}
	common, err := normalizeProductMutation(productMutationFromFields(catalogaudience.Individual, in.Name, in.Detail, in.CategoryID, in.SubcategoryID, in.PriceCents,
		in.Unit, in.UnitQuantity, in.UnitContentValue, in.UnitContentUnit, in.WeightKg,
		in.Origin, in.TaxCategoryID, in.MinimumStock, in.Active))
	if err != nil {
		return CreateParams{}, err
	}
	initial, err := decimal("initial_stock", in.InitialStock, true, false)
	if err != nil {
		return CreateParams{}, err
	}
	return CreateParams{Reference: reference, Name: common.Name, Detail: common.Detail,
		CategoryID: common.CategoryID, SubcategoryID: common.SubcategoryID, PriceCents: common.PriceCents,
		Unit: common.Unit, UnitQuantity: common.UnitQuantity, UnitContentValue: common.UnitContentValue,
		UnitContentUnit: common.UnitContentUnit, WeightKg: common.WeightKg, Origin: common.Origin,
		TaxCategoryID: common.TaxCategoryID, MinimumStock: common.MinimumStock, Active: common.Active,
		InitialStock: initial, CreatedBy: in.CreatedBy}, nil
}

func validateUpdate(in UpdateInput) (UpdateParams, error) {
	return normalizeProductMutation(productMutationFromFields(catalogaudience.Individual, in.Name, in.Detail, in.CategoryID, in.SubcategoryID, in.PriceCents,
		in.Unit, in.UnitQuantity, in.UnitContentValue, in.UnitContentUnit, in.WeightKg,
		in.Origin, in.TaxCategoryID, in.MinimumStock, in.Active))
}

func requiredText(field, value string, max int) (string, error) {
	value = strings.Trim(value, " ") // TrimSpace retirerait aussi tabulations et NBSP.
	if !utf8.ValidString(value) {
		return "", invalid(field, "must be valid UTF-8")
	}
	if value == "" {
		return "", invalid(field, "must not be empty")
	}
	if utf8.RuneCountInString(value) > max {
		return "", invalid(field, fmt.Sprintf("must contain at most %d characters", max))
	}
	return value, nil
}

func optionalText(field string, value *string, max int) (*string, error) {
	if value == nil {
		return nil, nil
	}
	normalized := strings.Trim(*value, " ")
	if normalized == "" {
		return nil, nil
	}
	result, err := requiredText(field, normalized, max)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func validProductUnit(value string) bool {
	switch value {
	case "PIECE", "COLIS", "BOUTEILLE", "KG":
		return true
	}
	return false
}

// Les unités de contenu décrivent un conditionnement (par exemple 1 L ou
// 500 G). Elles restent distinctes de l'unité principale vendable.
func validContentUnit(value string) bool {
	switch value {
	case "PIECE", "COLIS", "BOUTEILLE", "KG", "G", "L", "ML":
		return true
	}
	return false
}

func optionalUnit(field string, value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	normalized := strings.Trim(*value, " ")
	if normalized == "" {
		return nil, nil
	}
	if !utf8.ValidString(normalized) || !validContentUnit(normalized) {
		return nil, invalid(field, "is not supported")
	}
	return &normalized, nil
}

// decimal accepte uniquement une écriture décimale ordinaire, au plus neuf
// chiffres avant le point et trois après. NaN, Inf et notation scientifique sont refusés.
func decimal(field, value string, allowZero, strictlyPositive bool) (string, error) {
	value = strings.Trim(value, " ")
	if value == "" {
		return "", invalid(field, "must be a decimal")
	}
	unsigned := value
	if strings.HasPrefix(unsigned, "-") {
		unsigned = unsigned[1:]
	}
	parts := strings.Split(unsigned, ".")
	if len(parts) > 2 || parts[0] == "" || len(parts[0]) > 9 || (len(parts) == 2 && (parts[1] == "" || len(parts[1]) > 3)) {
		return "", invalid(field, "must fit NUMERIC(12,3)")
	}
	for _, part := range parts {
		for _, ch := range part {
			if ch < '0' || ch > '9' {
				return "", invalid(field, "must be a decimal")
			}
		}
	}
	number, ok := new(big.Rat).SetString(value)
	if !ok {
		return "", invalid(field, "must be a decimal")
	}
	sign := number.Sign()
	if sign < 0 || (sign == 0 && (strictlyPositive || !allowZero)) {
		return "", invalid(field, "must be positive")
	}
	return value, nil
}
func optionalDecimal(field string, value *string, positive bool) (*string, error) {
	if value == nil {
		return nil, nil
	}
	normalized, err := decimal(field, *value, !positive, positive)
	if err != nil {
		return nil, err
	}
	return &normalized, nil
}

func invalid(field, reason string) error { return ValidationError{Field: field, Reason: reason} }

func mapServiceError(operation string, err error) error {
	switch {
	case errors.Is(err, ErrProductNotFound):
		return ErrProductNotFound
	case errors.Is(err, ErrProductReferenceConflict):
		return ErrProductReferenceConflict
	case errors.Is(err, ErrPublicationExists):
		return ErrPublicationExists
	case errors.Is(err, ErrProductPricePromotionConflict):
		return ErrProductPricePromotionConflict
	case errors.Is(err, ErrProductVersionConflict):
		return ErrProductVersionConflict
	case errors.Is(err, ErrProductStateConflict):
		return ErrProductStateConflict
	case errors.Is(err, ErrProductCategorySubcategoryMismatch):
		return ErrCategorySubcategoryMismatch
	case errors.Is(err, ErrTaxCategoryNotFound):
		return ErrTaxCategoryNotFound
	default:
		return serviceError(operation, err)
	}
}

type serviceCause struct{ cause error }

func (e serviceCause) Error() string { return "internal failure" }
func (e serviceCause) Unwrap() error { return e.cause }
func serviceError(operation string, cause error) error {
	return fmt.Errorf("product service: %s: %w", operation, serviceCause{cause: cause})
}
