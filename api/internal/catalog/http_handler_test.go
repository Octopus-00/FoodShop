package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
)

type catalogHTTPServiceDouble struct {
	categories []Category
	page       CatalogProductPage
	err        error
	ctx        context.Context
	filter     ProductFilter
	audience   catalogaudience.Audience
	language   Language
	calls      int
}

func (s *catalogHTTPServiceDouble) ListCategories(ctx context.Context, audience catalogaudience.Audience, language Language) ([]Category, error) {
	s.ctx, s.audience, s.language, s.calls = ctx, audience, language, s.calls+1
	return s.categories, s.err
}

func (s *catalogHTTPServiceDouble) ListProducts(ctx context.Context, audience catalogaudience.Audience, filter ProductFilter) (CatalogProductPage, error) {
	s.ctx, s.audience, s.filter, s.calls = ctx, audience, filter, s.calls+1
	return s.page, s.err
}

type catalogHTTPImageDouble struct {
	image, thumbnail      products.ProductImage
	err, thumbnailErr     error
	ctx                   context.Context
	id                    int64
	audience              catalogaudience.Audience
	calls, thumbnailCalls int
}

func (s *catalogHTTPImageDouble) GetThumbnail(ctx context.Context, audience catalogaudience.Audience, id int64) (products.ProductImage, error) {
	s.ctx, s.audience, s.id, s.thumbnailCalls = ctx, audience, id, s.thumbnailCalls+1
	return s.thumbnail, s.thumbnailErr
}

func (s *catalogHTTPImageDouble) GetImage(ctx context.Context, audience catalogaudience.Audience, id int64) (products.ProductImage, error) {
	s.ctx, s.audience, s.id, s.calls = ctx, audience, id, s.calls+1
	return s.image, s.err
}

func catalogTestRequest(method, target string, body io.Reader) *http.Request {
	request := httptest.NewRequest(method, target, body)
	return request.WithContext(catalogaudience.WithContext(request.Context(), catalogaudience.Individual))
}

func TestCatalogCategoriesHandler(t *testing.T) {
	service := &catalogHTTPServiceDouble{categories: []Category{{ID: 9007199254740993, Name: "Légumes <frais>", IconKey: "produce", Subcategories: []Subcategory{{ID: math.MaxInt64, Name: "Tomates\nrouges"}}}}}
	ctx := catalogaudience.WithContext(context.WithValue(context.Background(), struct{}{}, "value"), catalogaudience.Individual)
	request := catalogTestRequest(http.MethodGet, "/catalog/categories", nil).WithContext(ctx)
	response := httptest.NewRecorder()
	NewHandler(service, nil).ListCategories(response, request)
	if response.Code != 200 || response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" || service.ctx != ctx {
		t.Fatal("categories response metadata incorrect")
	}
	var body struct {
		Categories []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			IconKey       string `json:"icon_key"`
			Subcategories []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"subcategories"`
		} `json:"categories"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || len(body.Categories) != 1 ||
		body.Categories[0].ID != "9007199254740993" || body.Categories[0].Subcategories[0].ID != "9223372036854775807" ||
		body.Categories[0].Name != "Légumes <frais>" || body.Categories[0].IconKey != "produce" ||
		body.Categories[0].Subcategories[0].Name != "Tomates\nrouges" || service.language != LanguageFR {
		t.Fatalf("categories body=%s error=%v", response.Body.String(), err)
	}
}

func TestCatalogCategoriesLanguageQuery(t *testing.T) {
	for _, test := range []struct {
		name, target string
		language     Language
		status       int
	}{
		{"default", "/catalog/categories", LanguageFR, 200},
		{"fr", "/catalog/categories?lang=fr", LanguageFR, 200},
		{"de", "/catalog/categories?lang=de", LanguageDE, 200},
		{"it", "/catalog/categories?lang=it", LanguageIT, 200},
		{"en", "/catalog/categories?lang=en", LanguageEN, 200},
		{"company before language", "/catalog/categories?company_id=42&lang=de", LanguageDE, 200},
		{"language before company", "/catalog/categories?lang=it&company_id=42", LanguageIT, 200},
		{"empty", "/catalog/categories?lang=", "", 400},
		{"unknown", "/catalog/categories?lang=es", "", 400},
		{"regional", "/catalog/categories?lang=de-CH", "", 400},
		{"repeated", "/catalog/categories?lang=de&lang=en", "", 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &catalogHTTPServiceDouble{categories: []Category{}}
			response := httptest.NewRecorder()
			NewHandler(service, nil).ListCategories(response, catalogTestRequest(http.MethodGet, test.target, nil))
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if test.status == http.StatusOK {
				if service.calls != 1 || service.language != test.language {
					t.Fatalf("calls=%d language=%q", service.calls, service.language)
				}
			} else if service.calls != 0 || !strings.Contains(response.Body.String(), `"code":"invalid_request"`) {
				t.Fatalf("calls=%d body=%s", service.calls, response.Body.String())
			}
		})
	}
}

func TestCatalogCategoriesEmptyInvalidAndFailure(t *testing.T) {
	for _, test := range []struct {
		name, target  string
		service       *catalogHTTPServiceDouble
		status, calls int
		code          string
	}{
		{"empty", "/catalog/categories", &catalogHTTPServiceDouble{categories: []Category{}}, 200, 1, ""},
		{"unknown", "/catalog/categories?foo=bar", &catalogHTTPServiceDouble{}, 400, 0, "invalid_request"},
		{"duplicate", "/catalog/categories?foo=1&foo=2", &catalogHTTPServiceDouble{}, 400, 0, "invalid_request"},
		{"invalid_escape", "/catalog/categories", &catalogHTTPServiceDouble{}, 400, 0, "invalid_request"},
		{"failure", "/catalog/categories", &catalogHTTPServiceDouble{err: errors.New("SECRET SQL")}, 500, 1, "internal_error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := catalogTestRequest(http.MethodGet, test.target, nil)
			if test.name == "invalid_escape" {
				request.URL.RawQuery = "q=%ZZ"
			}
			response := httptest.NewRecorder()
			NewHandler(test.service, nil).ListCategories(response, request)
			if response.Code != test.status || test.service.calls != test.calls || response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), "SECRET SQL") {
				t.Fatalf("response=%d calls=%d body=%s", response.Code, test.service.calls, response.Body.String())
			}
			if test.name == "empty" && !strings.Contains(response.Body.String(), `"categories":[]`) {
				t.Fatal("empty categories encoded as null")
			}
			if test.code != "" && !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) {
				t.Fatal("error code missing")
			}
		})
	}
}

func TestParseCatalogProductQuery(t *testing.T) {
	hundred := strings.Repeat("é", 100)
	tests := []struct {
		name, query string
		ok          bool
		check       func(ProductFilter) bool
	}{
		{"defaults", "", true, func(f ProductFilter) bool { return f.Page == 1 && f.Limit == 40 && f.Query == "" }},
		{"all", "category_id=7&subcategory_id=9&q=++tomate+&page=2&limit=100", true, func(f ProductFilter) bool {
			return value(f.CategoryID) == 7 && value(f.SubcategoryID) == 9 && f.Query == "tomate" && f.Page == 2 && f.Limit == 100
		}},
		{"subcategory alone", "subcategory_id=9", true, func(f ProductFilter) bool { return f.CategoryID == nil && value(f.SubcategoryID) == 9 }},
		{"empty q", "q=+++", true, func(f ProductFilter) bool { return f.Query == "" }},
		{"unicode 100", "q=" + url.QueryEscape(hundred), true, func(f ProductFilter) bool { return utf8RuneCount(f.Query) == 100 }},
		{"unicode 101", "q=" + url.QueryEscape(hundred+"é"), false, nil},
		{"unknown", "sort=name", false, nil},
		{"duplicate", "q=a&q=b", false, nil},
		{"bad escape", "q=%ZZ", false, nil},
		{"id zero", "category_id=0", false, nil},
		{"id negative", "category_id=-1", false, nil},
		{"id plus", "category_id=%2B1", false, nil},
		{"id leading zero", "category_id=01", false, nil},
		{"id decimal", "category_id=1.0", false, nil},
		{"id spaces", "category_id=+1+", false, nil},
		{"id overflow", "category_id=9223372036854775808", false, nil},
		{"id sql boolean", "category_id=1%20OR%201%3D1", false, nil},
		{"id sql statement", "category_id=1%3BSELECT", false, nil},
		{"page zero", "page=0", false, nil},
		{"page leading zero", "page=01", false, nil},
		{"page overflow", "page=9223372036854775808", false, nil},
		{"page text", "page=text", false, nil},
		{"page sql", "page=1%20OR%201%3D1", false, nil},
		{"limit zero", "limit=0", false, nil},
		{"limit 101", "limit=101", false, nil},
		{"limit negative", "limit=-1", false, nil},
		{"limit overflow", "limit=9223372036854775808", false, nil},
		{"limit sql", "limit=1%3BSELECT", false, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filter, ok := parseCatalogProductQuery(test.query)
			if ok != test.ok || (ok && !test.check(filter)) {
				t.Fatalf("filter=%+v ok=%v", filter, ok)
			}
		})
	}
}

func TestCatalogProductsTotalsAreExactStrings(t *testing.T) {
	for _, total := range []int64{0, 357, 9007199254740993, math.MaxInt64} {
		service := &catalogHTTPServiceDouble{page: CatalogProductPage{Items: []CatalogProduct{}, Page: 1, Limit: 40, Total: total}}
		response := httptest.NewRecorder()
		NewHandler(service, nil).ListProducts(response, catalogTestRequest(http.MethodGet, "/catalog/products", nil))
		var body struct {
			Items []json.RawMessage `json:"items"`
			Page  int               `json:"page"`
			Limit int               `json:"limit"`
			Total string            `json:"total"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Total != strconv.FormatInt(total, 10) || body.Items == nil || body.Page != 1 || body.Limit != 40 {
			t.Fatalf("total %d body=%s error=%v", total, response.Body.String(), err)
		}
	}
}

func TestCatalogProductsExactDTOAndEscaping(t *testing.T) {
	product := catalogHTTPProduct(t, 9007199254740993)
	name, detail := `Crème "spéciale" </script>`, "ligne\nsuivante"
	product.Name, product.Detail = name, &detail
	revision := "AAAAAAAAAAAAAAAA"
	product.ImageRevision = &revision
	service := &catalogHTTPServiceDouble{page: CatalogProductPage{Items: []CatalogProduct{product}, Page: 10, Limit: 2, Total: math.MaxInt64}}
	response := httptest.NewRecorder()
	NewHandler(service, nil).ListProducts(response, catalogTestRequest(http.MethodGet, "/catalog/products?page=10&limit=2", nil))
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || service.filter.Page != 10 || service.filter.Limit != 2 {
		t.Fatalf("metadata/filter incorrect: %d %+v", response.Code, service.filter)
	}
	var body struct {
		Items []struct {
			ID               string  `json:"id"`
			Reference        string  `json:"reference"`
			Name             string  `json:"name"`
			ImageURL         string  `json:"image_url"`
			ThumbnailURL     string  `json:"thumbnail_url"`
			HasImage         bool    `json:"has_image"`
			Detail           *string `json:"detail"`
			UnitQuantity     *string `json:"unit_quantity"`
			UnitContentValue *string `json:"unit_content_value"`
			UnitContentUnit  *string `json:"unit_content_unit"`
			WeightKg         *string `json:"weight_kg"`
			Origin           *string `json:"origin"`
			CategoryID       string  `json:"category_id"`
			SubcategoryID    string  `json:"subcategory_id"`
			Price            struct {
				NormalNet      int32  `json:"normal_net_cents"`
				EffectiveNet   int32  `json:"effective_net_cents"`
				NormalGross    int64  `json:"normal_gross_cents"`
				EffectiveGross int64  `json:"effective_gross_cents"`
				VATRate        string `json:"vat_rate"`
				Promotional    bool   `json:"is_promotional"`
			} `json:"price"`
			PromotionOffer *struct {
				MinimumQuantity int32 `json:"minimum_quantity"`
				FinalNet        int32 `json:"final_net_cents"`
				FinalGross      int64 `json:"final_gross_cents"`
			} `json:"promotion_offer"`
			Unit      string `json:"unit"`
			Available bool   `json:"available"`
		} `json:"items"`
		Total string `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || len(body.Items) != 1 {
		t.Fatalf("body=%s error=%v", response.Body.String(), err)
	}
	item := body.Items[0]
	if item.ID != "9007199254740993" || item.CategoryID != "9223372036854775806" || item.SubcategoryID != "9223372036854775807" ||
		item.Name != name || value(item.Detail) != detail || item.UnitQuantity != nil || item.UnitContentValue != nil || item.UnitContentUnit != nil || item.WeightKg != nil || item.Origin != nil ||
		item.Price.NormalNet != 450 || item.Price.EffectiveNet != 400 || item.Price.NormalGross != 462 || item.Price.EffectiveGross != 410 || item.Price.VATRate != "2.60" || !item.Price.Promotional ||
		item.PromotionOffer != nil || item.Unit != "KG" || !item.Available || !item.HasImage ||
		item.ImageURL != "/catalog/products/9007199254740993/image?v=AAAAAAAAAAAAAAAA" ||
		item.ThumbnailURL != "/catalog/products/9007199254740993/image/320?v=AAAAAAAAAAAAAAAA" || body.Total != "9223372036854775807" {
		t.Fatalf("decoded DTO=%+v body=%s", item, response.Body.String())
	}
}

func TestCatalogProductDTOImageURLsVersioningAndFallbackContract(t *testing.T) {
	pathA := "products/42/0123456789abcdef0123456789abcdef.png"
	pathB := "products/42/fedcba9876543210fedcba9876543210.jpg"
	revisionA, revisionB := imageRevision(&pathA), imageRevision(&pathB)
	if revisionA == nil || revisionB == nil || *revisionA == *revisionB {
		t.Fatal("fixture revisions invalid")
	}
	product := catalogHTTPProduct(t, 42)
	product.ImageRevision = revisionA
	dto, err := toCatalogProductDTO(product, "9")
	if err != nil || dto.ImageURL != "/catalog/products/42/image?v="+*revisionA+"&company_id=9" ||
		dto.ThumbnailURL != "/catalog/products/42/image/320?v="+*revisionA+"&company_id=9" {
		t.Fatalf("dto=%+v err=%v", dto, err)
	}
	if strings.Contains(dto.ImageURL+dto.ThumbnailURL, "0123456789abcdef") || strings.Contains(dto.ImageURL+dto.ThumbnailURL, ".png") {
		t.Fatal("storage key leaked in DTO URLs")
	}
	product.ImageRevision = revisionB
	replaced, _ := toCatalogProductDTO(product, "")
	if replaced.ImageURL == dto.ImageURL || replaced.ThumbnailURL == dto.ThumbnailURL {
		t.Fatal("image replacement did not change versioned URLs")
	}

	product.HasImage, product.ImageRevision = false, nil
	withoutImage, err := toCatalogProductDTO(product, "")
	if err != nil || withoutImage.HasImage || withoutImage.ImageURL != "/catalog/products/42/image" || withoutImage.ThumbnailURL != "/catalog/products/42/image/320" {
		t.Fatalf("no-image DTO=%+v err=%v", withoutImage, err)
	}
}

func TestCatalogProductsExposeThresholdOfferSeparatelyFromEffectivePrice(t *testing.T) {
	product := catalogHTTPProduct(t, 1)
	finalNet, _ := orders.NewUnitPriceCents(3150)
	finalGross, _ := orders.ParseCents("3405")
	product.Price.NormalNet, product.Price.EffectiveNet = 3500, 3500
	product.Price.IsPromotional = false
	product.PromotionOffer = &CatalogPromotionOffer{MinimumQuantity: 3, FinalNet: finalNet, FinalGross: finalGross}
	service := &catalogHTTPServiceDouble{page: CatalogProductPage{Items: []CatalogProduct{product}, Page: 1, Limit: 40, Total: 1}}
	response := httptest.NewRecorder()
	NewHandler(service, nil).ListProducts(response, catalogTestRequest(http.MethodGet, "/catalog/products", nil))
	var body struct {
		Items []struct {
			Price catalogPriceDTO           `json:"price"`
			Offer *catalogPromotionOfferDTO `json:"promotion_offer"`
		} `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || len(body.Items) != 1 {
		t.Fatalf("body=%s error=%v", response.Body.String(), err)
	}
	item := body.Items[0]
	if item.Price.EffectiveNetCents != 3500 || item.Price.IsPromotional || item.Offer == nil ||
		item.Offer.MinimumQuantity != 3 || item.Offer.FinalNetCents != 3150 || item.Offer.FinalGrossCents != 3405 {
		t.Fatalf("item=%+v body=%s", item, response.Body.String())
	}
}

func TestCatalogProductsPreserveNumericStringsAndBeyondPage(t *testing.T) {
	unitQuantity, contentValue, contentUnit, weight, origin := "1.250", "0.330", "ML", "2.125", "Suisse"
	product := catalogHTTPProduct(t, 1)
	product.UnitQuantity, product.UnitContentValue = &unitQuantity, &contentValue
	product.UnitContentUnit, product.WeightKg, product.Origin = &contentUnit, &weight, &origin
	service := &catalogHTTPServiceDouble{page: CatalogProductPage{Items: []CatalogProduct{product}, Page: 1, Limit: 40, Total: 1}}
	response := httptest.NewRecorder()
	NewHandler(service, nil).ListProducts(response, catalogTestRequest(http.MethodGet, "/catalog/products", nil))
	var complete struct {
		Items []struct {
			UnitQuantity     *string `json:"unit_quantity"`
			UnitContentValue *string `json:"unit_content_value"`
			UnitContentUnit  *string `json:"unit_content_unit"`
			WeightKg         *string `json:"weight_kg"`
			Origin           *string `json:"origin"`
		} `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &complete); err != nil || len(complete.Items) != 1 ||
		value(complete.Items[0].UnitQuantity) != "1.250" || value(complete.Items[0].UnitContentValue) != "0.330" ||
		value(complete.Items[0].UnitContentUnit) != "ML" || value(complete.Items[0].WeightKg) != "2.125" || value(complete.Items[0].Origin) != "Suisse" {
		t.Fatalf("numeric strings body=%s error=%v", response.Body.String(), err)
	}

	service.page = CatalogProductPage{Items: []CatalogProduct{}, Page: 10, Limit: 40, Total: 357}
	response = httptest.NewRecorder()
	NewHandler(service, nil).ListProducts(response, catalogTestRequest(http.MethodGet, "/catalog/products?page=10", nil))
	var beyond struct {
		Items []json.RawMessage `json:"items"`
		Page  int               `json:"page"`
		Total string            `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &beyond); err != nil || beyond.Items == nil || len(beyond.Items) != 0 || beyond.Page != 10 || beyond.Total != "357" {
		t.Fatalf("beyond body=%s error=%v", response.Body.String(), err)
	}
}

func TestCatalogProductsInvalidAndServiceError(t *testing.T) {
	for _, test := range []struct {
		name, target  string
		err           error
		status, calls int
	}{
		{"invalid", "/catalog/products?limit=101", nil, 400, 0},
		{"unknown", "/catalog/products?x=1", nil, 400, 0},
		{"service", "/catalog/products", errors.New("SECRET SQL"), 500, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &catalogHTTPServiceDouble{err: test.err}
			response := httptest.NewRecorder()
			NewHandler(service, nil).ListProducts(response, catalogTestRequest(http.MethodGet, test.target, nil))
			if response.Code != test.status || service.calls != test.calls || response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), "SECRET SQL") {
				t.Fatalf("response=%d calls=%d body=%s", response.Code, service.calls, response.Body.String())
			}
		})
	}
}

func TestCatalogImageHandler(t *testing.T) {
	content := []byte("image-content")
	closed := 0
	images := &catalogHTTPImageDouble{image: products.ProductImage{ContentType: "image/png", Content: bytes.NewReader(content), Size: int64(len(content)), ETag: `"etag"`, Close: func() error { closed++; return nil }}}
	request := catalogTestRequest(http.MethodGet, "/?v=AAAAAAAAAAAAAAAA", nil)
	request.SetPathValue("id", "9007199254740993")
	response := httptest.NewRecorder()
	NewHandler(nil, images).GetProductImage(response, request)
	if response.Code != 200 || images.id != 9007199254740993 || response.Header().Get("Cache-Control") != "private, no-cache" || response.Header().Get("ETag") != `"etag"` || response.Header().Get("Content-Length") != strconv.Itoa(len(content)) || !bytes.Equal(response.Body.Bytes(), content) || closed != 1 {
		t.Fatal("image 200 contract incorrect")
	}

	closed = 0
	images.image = products.ProductImage{ContentType: "image/png", Content: bytes.NewReader(content), Size: int64(len(content)), ETag: `"etag"`, Close: func() error { closed++; return nil }}
	request = catalogTestRequest(http.MethodGet, "/", nil)
	request.SetPathValue("id", "1")
	request.Header.Set("If-None-Match", `"etag"`)
	response = httptest.NewRecorder()
	NewHandler(nil, images).GetProductImage(response, request)
	if response.Code != 304 || response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "private, no-cache" || closed != 1 {
		t.Fatal("image 304 contract incorrect")
	}
}

func TestCatalogThumbnailHandlerErrorsAreNeutral(t *testing.T) {
	for _, test := range []struct {
		name, id      string
		err           error
		status, calls int
		code          string
	}{
		{"invalid", "01", nil, 400, 0, "invalid_request"},
		{"not found", "1", ErrVisibleProductNotFound, 404, 1, "not_found"},
		{"storage", "1", errors.New("SECRET STORAGE PATH"), 500, 1, "internal_error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			images := &catalogHTTPImageDouble{thumbnailErr: test.err}
			request := catalogTestRequest(http.MethodGet, "/", nil)
			request.SetPathValue("id", test.id)
			response := httptest.NewRecorder()
			NewHandler(nil, images).GetProductThumbnail(response, request)
			if response.Code != test.status || images.thumbnailCalls != test.calls || images.calls != 0 ||
				response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) ||
				strings.Contains(response.Body.String(), "SECRET STORAGE PATH") {
				t.Fatalf("response=%d calls=%d body=%s", response.Code, images.thumbnailCalls, response.Body.String())
			}
		})
	}
}

func TestCatalogThumbnailHandlerQueryCacheAndRanges(t *testing.T) {
	content := []byte("0123456789")
	newImages := func() *catalogHTTPImageDouble {
		return &catalogHTTPImageDouble{thumbnail: products.ProductImage{ContentType: "image/jpeg", Content: bytes.NewReader(content), Size: int64(len(content)), ETag: `"thumb-etag"`, Close: func() error { return nil }}}
	}
	for _, test := range []struct {
		name, query string
		status      int
		calls       int
	}{
		{"absent", "", 200, 1},
		{"correct-shaped", "?v=AAAAAAAAAAAAAAAA", 200, 1},
		{"stale-shaped", "?v=AQIDBAUGBwgJCgsM", 200, 1},
		{"company-and-version", "?company_id=9&v=AAAAAAAAAAAAAAAA", 200, 1},
		{"empty", "?v=", 400, 0},
		{"malformed", "?v=not-a-revision", 400, 0},
		{"padded", "?v=AAAAAAAAAAAAAAAA%3D", 400, 0},
		{"repeated", "?v=AAAAAAAAAAAAAAAA&v=AQIDBAUGBwgJCgsM", 400, 0},
		{"unknown", "?size=320", 400, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			images := newImages()
			request := catalogTestRequest(http.MethodGet, "/"+test.query, nil)
			request.SetPathValue("id", "42")
			response := httptest.NewRecorder()
			NewHandler(nil, images).GetProductThumbnail(response, request)
			if response.Code != test.status || images.thumbnailCalls != test.calls || images.calls != 0 {
				t.Fatalf("status=%d thumbnailCalls=%d imageCalls=%d body=%s", response.Code, images.thumbnailCalls, images.calls, response.Body.String())
			}
			if test.status == 200 && (response.Header().Get("Content-Type") != "image/jpeg" || response.Header().Get("Cache-Control") != "private, no-cache" || response.Header().Get("ETag") != `"thumb-etag"`) {
				t.Fatalf("headers=%v", response.Header())
			}
		})
	}

	images := newImages()
	request := catalogTestRequest(http.MethodGet, "/?v=AAAAAAAAAAAAAAAA", nil)
	request.SetPathValue("id", "42")
	request.Header.Set("If-None-Match", `"thumb-etag"`)
	response := httptest.NewRecorder()
	NewHandler(nil, images).GetProductThumbnail(response, request)
	if response.Code != http.StatusNotModified || response.Body.Len() != 0 {
		t.Fatalf("304 status=%d body=%q", response.Code, response.Body.String())
	}

	images = newImages()
	request = catalogTestRequest(http.MethodGet, "/?v=AAAAAAAAAAAAAAAA", nil)
	request.SetPathValue("id", "42")
	request.Header.Set("Range", "bytes=2-5")
	response = httptest.NewRecorder()
	NewHandler(nil, images).GetProductThumbnail(response, request)
	if response.Code != http.StatusPartialContent || response.Body.String() != "2345" || response.Header().Get("Content-Range") != "bytes 2-5/10" {
		t.Fatalf("range status=%d headers=%v body=%q", response.Code, response.Header(), response.Body.String())
	}

	images = newImages()
	request = catalogTestRequest(http.MethodGet, "/", nil)
	request.SetPathValue("id", "42")
	request.Header.Set("Range", "bytes=20-30")
	response = httptest.NewRecorder()
	NewHandler(nil, images).GetProductThumbnail(response, request)
	if response.Code != http.StatusRequestedRangeNotSatisfiable || response.Header().Get("Content-Range") != "bytes */10" {
		t.Fatalf("invalid range status=%d headers=%v", response.Code, response.Header())
	}
}

func TestCatalogImageHandlerErrors(t *testing.T) {
	for _, test := range []struct {
		name, id      string
		err           error
		status, calls int
		code          string
	}{
		{"invalid", "01", nil, 400, 0, "invalid_request"},
		{"not found", "1", ErrVisibleProductNotFound, 404, 1, "not_found"},
		{"storage", "1", errors.New("SECRET PATH"), 500, 1, "internal_error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			images := &catalogHTTPImageDouble{err: test.err}
			request := catalogTestRequest(http.MethodGet, "/", nil)
			request.SetPathValue("id", test.id)
			response := httptest.NewRecorder()
			NewHandler(nil, images).GetProductImage(response, request)
			if response.Code != test.status || images.calls != test.calls || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) || strings.Contains(response.Body.String(), "SECRET PATH") {
				t.Fatalf("response=%d calls=%d body=%s", response.Code, images.calls, response.Body.String())
			}
		})
	}
}

func catalogHTTPProduct(t *testing.T, id int64) CatalogProduct {
	t.Helper()
	rate, _ := orders.ParseVATRate("2.60")
	normalNet, _ := orders.NewUnitPriceCents(450)
	effectiveNet, _ := orders.NewUnitPriceCents(400)
	normalGross, _ := grossUnitPrice(normalNet, rate)
	effectiveGross, _ := grossUnitPrice(effectiveNet, rate)
	return CatalogProduct{ID: id, Reference: "REF", Name: "Produit", CategoryID: math.MaxInt64 - 1,
		SubcategoryID: math.MaxInt64, Price: CatalogPrice{NormalNet: normalNet, EffectiveNet: effectiveNet,
			NormalGross: normalGross, EffectiveGross: effectiveGross, VATRate: rate, IsPromotional: true},
		Unit: "KG", Available: true, HasImage: true}
}

func utf8RuneCount(value string) int { return len([]rune(value)) }
