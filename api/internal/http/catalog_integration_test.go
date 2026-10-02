package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/storage"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/testdb"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type catalogE2EFixture struct {
	pool                                                           *pgxpool.Pool
	router                                                         *http.ServeMux
	marker                                                         string
	users                                                          map[string]int64
	sessions                                                       map[string]sessions.CreatedSession
	category, otherCategory                                        int64
	subcategory, otherSubcategory                                  int64
	companyCategory, companySubcategory                            int64
	visible, zero, absent, promoted, future, literal               int64
	hiddenProduct, hiddenCategoryProduct, hiddenSubcategoryProduct int64
	customImage, customImageProduct                                string
}

type catalogE2EProducts struct {
	Items []struct {
		ID            string  `json:"id"`
		Reference     string  `json:"reference"`
		Name          string  `json:"name"`
		Detail        *string `json:"detail"`
		CategoryID    string  `json:"category_id"`
		SubcategoryID string  `json:"subcategory_id"`
		Price         struct {
			NormalNet      int64  `json:"normal_net_cents"`
			EffectiveNet   int64  `json:"effective_net_cents"`
			NormalGross    int64  `json:"normal_gross_cents"`
			EffectiveGross int64  `json:"effective_gross_cents"`
			VATRate        string `json:"vat_rate"`
			IsPromotional  bool   `json:"is_promotional"`
		} `json:"price"`
		Unit             string  `json:"unit"`
		UnitQuantity     *string `json:"unit_quantity"`
		UnitContentValue *string `json:"unit_content_value"`
		UnitContentUnit  *string `json:"unit_content_unit"`
		WeightKg         *string `json:"weight_kg"`
		Origin           *string `json:"origin"`
		Available        bool    `json:"available"`
		ImageURL         string  `json:"image_url"`
		ThumbnailURL     string  `json:"thumbnail_url"`
		HasImage         bool    `json:"has_image"`
	} `json:"items"`
	Page  int    `json:"page"`
	Limit int    `json:"limit"`
	Total string `json:"total"`
}

// Le scénario traverse le routeur authentifié et la base réelle pour prouver l'isolation des
// audiences Catalogue, y compris la visibilité des images et promotions.
func TestCatalogHTTPE2E(t *testing.T) {
	f := newCatalogE2EFixture(t)
	t.Run("categories profiles and visibility", func(t *testing.T) {
		response := f.get("individual", "/catalog/categories", "")
		if response.Code != 200 || response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status/headers=%d %v", response.Code, response.Header())
		}
		var body struct {
			Categories []struct {
				ID, Name      string
				IconKey       string `json:"icon_key"`
				Subcategories []struct{ ID, Name string }
			} `json:"categories"`
		}
		decodeCatalogE2E(t, response, &body)
		encoded := response.Body.String()
		if !strings.Contains(encoded, strconv.FormatInt(f.category, 10)) || strings.Contains(encoded, f.marker+" hidden") || body.Categories == nil ||
			body.Categories[0].IconKey == "" {
			t.Fatalf("visibility/categories=%s", encoded)
		}
		localized := f.get("individual", "/catalog/categories?lang=de", "")
		if localized.Code != 200 || !strings.Contains(localized.Body.String(), `"name":"DE `+f.marker+`"`) ||
			!strings.Contains(localized.Body.String(), `"name":"DE sub `+f.marker+`"`) {
			t.Fatalf("localized categories=%d %s", localized.Code, localized.Body.String())
		}
		for _, target := range []string{"/catalog/categories?lang=", "/catalog/categories?lang=es", "/catalog/categories?lang=de-CH", "/catalog/categories?lang=de&lang=en"} {
			invalid := f.get("individual", target, "")
			if invalid.Code != 400 || !strings.Contains(invalid.Body.String(), `"code":"invalid_request"`) {
				t.Fatalf("target=%s status=%d body=%s", target, invalid.Code, invalid.Body.String())
			}
		}
		for profile, status := range map[string]int{"company": 200, "employee": 403, "admin": 403, "anonymous": 401} {
			if got := f.get(profile, "/catalog/categories", ""); got.Code != status {
				t.Fatalf("profile=%s status=%d body=%s", profile, got.Code, got.Body.String())
			}
		}
	})

	t.Run("products exact prices stock promotion and visibility", func(t *testing.T) {
		response := f.get("individual", "/catalog/products?category_id="+idCatalogE2E(f.category)+"&limit=100", "")
		var body catalogE2EProducts
		decodeCatalogE2E(t, response, &body)
		if response.Code != 200 || body.Total != "6" || body.Page != 1 || body.Limit != 100 || body.Items == nil {
			t.Fatalf("page=%+v body=%s", body, response.Body.String())
		}
		byID := make(map[string]struct {
			available, promoted bool
			normal, effective   int64
		})
		for _, item := range body.Items {
			byID[item.ID] = struct {
				available, promoted bool
				normal, effective   int64
			}{item.Available, item.Price.IsPromotional, item.Price.NormalNet, item.Price.EffectiveNet}
			if item.CategoryID == "" || item.SubcategoryID == "" || item.Price.VATRate != "8.10" {
				t.Fatalf("DTO incorrect: %+v", item)
			}
			if item.ID == idCatalogE2E(f.literal) {
				originalURL, originalErr := url.Parse(item.ImageURL)
				thumbnailURL, thumbnailErr := url.Parse(item.ThumbnailURL)
				if originalErr != nil || thumbnailErr != nil || originalURL.Path != "/catalog/products/"+item.ID+"/image" ||
					thumbnailURL.Path != "/catalog/products/"+item.ID+"/image/320" || len(originalURL.Query().Get("v")) != 16 ||
					originalURL.Query().Get("v") != thumbnailURL.Query().Get("v") || strings.Contains(item.ImageURL+item.ThumbnailURL, f.customImage) {
					t.Fatalf("versioned image URLs incorrect: %+v", item)
				}
			} else if item.ImageURL != "/catalog/products/"+item.ID+"/image" || item.ThumbnailURL != "/catalog/products/"+item.ID+"/image/320" {
				t.Fatalf("default image URLs incorrect: %+v", item)
			}
		}
		if got := byID[idCatalogE2E(f.visible)]; !got.available || got.normal != 1200 || got.effective != 1200 || got.promoted {
			t.Fatalf("normal=%+v", got)
		}
		first := body.Items[0]
		for _, item := range body.Items {
			if item.ID == idCatalogE2E(f.visible) {
				first = item
			}
		}
		if first.Detail == nil || *first.Detail != "Unicode éclat et détail" || first.UnitQuantity == nil || *first.UnitQuantity != "1.250" ||
			first.UnitContentValue == nil || *first.UnitContentValue != "0.375" || first.UnitContentUnit == nil || *first.UnitContentUnit != "KG" ||
			first.WeightKg == nil || *first.WeightKg != "2.125" || first.Origin == nil || *first.Origin != "Suisse" ||
			first.Price.NormalGross != 1297 || first.Price.EffectiveGross != 1297 {
			t.Fatalf("projection exacte incorrecte: %+v", first)
		}
		for _, item := range body.Items {
			if item.ID == idCatalogE2E(f.zero) && (item.Detail != nil || item.Origin != nil) {
				t.Fatalf("nullabilité incorrecte: %+v", item)
			}
		}
		if got := byID[idCatalogE2E(f.promoted)]; !got.promoted || got.effective != 900 {
			t.Fatalf("promotion=%+v", got)
		}
		for _, item := range body.Items {
			wantHasImage := item.ID == idCatalogE2E(f.literal)
			if item.HasImage != wantHasImage {
				t.Fatalf("product %s has_image=%v, want %v", item.ID, item.HasImage, wantHasImage)
			}
		}
		if byID[idCatalogE2E(f.zero)].available || byID[idCatalogE2E(f.absent)].available || byID[idCatalogE2E(f.future)].promoted {
			t.Fatal("stock ou promotion non effective incorrect")
		}
		for _, hidden := range []int64{f.hiddenProduct, f.hiddenCategoryProduct, f.hiddenSubcategoryProduct} {
			if _, ok := byID[idCatalogE2E(hidden)]; ok {
				t.Fatalf("produit invisible exposé: %d", hidden)
			}
		}
		company := f.get("company", "/catalog/products?category_id="+idCatalogE2E(f.companyCategory)+"&limit=1", "")
		if company.Code != 200 || !strings.Contains(company.Body.String(), `"vat_rate":"8.10"`) {
			t.Fatal("contrat Company incorrect")
		}
	})

	t.Run("search filters pagination and validation", func(t *testing.T) {
		fixtureCategory := "?category_id=" + idCatalogE2E(f.category)
		checks := []struct{ target, total string }{
			{fixtureCategory + "&q=" + url.QueryEscape(f.marker+"-A"), "1"}, {fixtureCategory + "&q=" + url.QueryEscape(f.marker+" Bravo"), "1"},
			{fixtureCategory + "&q=Unicode+éclat", "1"}, {fixtureCategory + "&q=Suisse", "1"}, {fixtureCategory + "&q=" + url.QueryEscape(f.marker+"-LIT%_\\"), "1"},
			{"?category_id=" + idCatalogE2E(f.category), "6"}, {"?subcategory_id=" + idCatalogE2E(f.subcategory), "6"},
			{"?category_id=" + idCatalogE2E(f.category) + "&subcategory_id=" + idCatalogE2E(f.otherSubcategory), "0"},
		}
		for _, check := range checks {
			var body catalogE2EProducts
			response := f.get("individual", "/catalog/products"+check.target, "")
			decodeCatalogE2E(t, response, &body)
			if response.Code != 200 || body.Total != check.total {
				t.Fatalf("target=%s status/total=%d/%s", check.target, response.Code, body.Total)
			}
		}
		category := "category_id=" + idCatalogE2E(f.category)
		first, second := f.get("individual", "/catalog/products?"+category+"&page=1&limit=2", ""), f.get("individual", "/catalog/products?"+category+"&page=2&limit=2", "")
		var p1, p2 catalogE2EProducts
		decodeCatalogE2E(t, first, &p1)
		decodeCatalogE2E(t, second, &p2)
		if p1.Total != "6" || p2.Total != "6" || len(p1.Items) != 2 || len(p2.Items) != 2 || p1.Items[0].ID == p2.Items[0].ID {
			t.Fatal("pagination instable")
		}
		var beyond catalogE2EProducts
		decodeCatalogE2E(t, f.get("individual", "/catalog/products?"+category+"&page=99&limit=2", ""), &beyond)
		if beyond.Total != "6" || beyond.Items == nil || len(beyond.Items) != 0 {
			t.Fatal("page au-delà incorrecte")
		}
		for _, query := range []string{"?unknown=1", "?page=1&page=2", "?category_id=9223372036854775808", "?limit=101", "?q=" + strings.Repeat("é", 101)} {
			if got := f.get("individual", "/catalog/products"+query, ""); got.Code != 400 {
				t.Fatalf("query=%s status=%d", query, got.Code)
			}
		}
		request := catalogE2ERequest(http.MethodPost, "/catalog/products", f.sessions["individual"])
		response := httptest.NewRecorder()
		f.router.ServeHTTP(response, request)
		if response.Code != 405 {
			t.Fatalf("POST status=%d", response.Code)
		}
	})

	t.Run("images fallback custom etag authorization visibility", func(t *testing.T) {
		path := "/catalog/products/" + idCatalogE2E(f.visible) + "/image"
		first := f.get("individual", path, "")
		if first.Code != 200 || first.Header().Get("Content-Type") != "image/png" || first.Header().Get("ETag") == "" || first.Header().Get("Cache-Control") != "private, no-cache" {
			t.Fatal("fallback incorrect")
		}
		cached := f.get("individual", path, first.Header().Get("ETag"))
		if cached.Code != 304 || cached.Body.Len() != 0 || cached.Header().Get("Cache-Control") != "private, no-cache" {
			t.Fatal("304 incorrect")
		}
		custom := f.get("individual", f.customImageProduct, "")
		if custom.Code != 200 || custom.Header().Get("Content-Type") != "image/png" || !bytes.Equal(custom.Body.Bytes(), []byte("\x89PNG\r\n\x1a\nG7F")) {
			t.Fatal("custom image incorrect")
		}
		thumbnail := f.get("individual", f.customImageProduct+"/320?v=AAAAAAAAAAAAAAAA", "")
		if thumbnail.Code != 200 || thumbnail.Header().Get("Content-Type") != "image/png" ||
			!bytes.Equal(thumbnail.Body.Bytes(), custom.Body.Bytes()) || thumbnail.Header().Get("ETag") == custom.Header().Get("ETag") {
			t.Fatalf("pre-backfill thumbnail fallback incorrect: status=%d headers=%v", thumbnail.Code, thumbnail.Header())
		}
		for _, id := range []int64{f.hiddenProduct, f.hiddenCategoryProduct, f.hiddenSubcategoryProduct} {
			if got := f.get("individual", "/catalog/products/"+idCatalogE2E(id)+"/image", ""); got.Code != 404 {
				t.Fatalf("invisible=%d status=%d", id, got.Code)
			}
			if got := f.get("individual", "/catalog/products/"+idCatalogE2E(id)+"/image/320", ""); got.Code != 404 {
				t.Fatalf("invisible thumbnail=%d status=%d", id, got.Code)
			}
		}
		for profile, status := range map[string]int{"anonymous": 401, "employee": 403, "admin": 403} {
			if got := f.get(profile, path, ""); got.Code != status {
				t.Fatalf("image profile=%s status=%d", profile, got.Code)
			}
			if got := f.get(profile, path+"/320", ""); got.Code != status {
				t.Fatalf("thumbnail profile=%s status=%d", profile, got.Code)
			}
		}
	})

	t.Run("parallel stable reads", func(t *testing.T) {
		var wait sync.WaitGroup
		errors := make(chan string, 8)
		for i := 0; i < 8; i++ {
			wait.Add(1)
			go func() {
				defer wait.Done()
				response := f.get("individual", "/catalog/products?category_id="+idCatalogE2E(f.category)+"&limit=100", "")
				if response.Code != 200 || !strings.Contains(response.Body.String(), `"total":"6"`) {
					errors <- response.Body.String()
				}
			}()
		}
		wait.Wait()
		close(errors)
		for problem := range errors {
			t.Fatal(problem)
		}
	})
}

func newCatalogE2EFixture(t *testing.T) *catalogE2EFixture {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement configuration test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "http", "../../migrations")
	cfg.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	f := &catalogE2EFixture{pool: pool, marker: fmt.Sprintf("G7F%d", time.Now().UnixNano()), users: map[string]int64{}, sessions: map[string]sessions.CreatedSession{}}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(ctx, `DELETE FROM sessions WHERE user_id=ANY($1)`, catalogE2EUserIDs(f))
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE reference LIKE $1`, f.marker+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM subcategories WHERE name LIKE $1`, f.marker+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM categories WHERE name LIKE $1`, f.marker+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM tax_categories WHERE name LIKE $1`, f.marker+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=ANY($1)`, catalogE2EUserIDs(f))
		pool.Close()
	})
	for name, profile := range map[string][2]string{"individual": {"INDIVIDUAL", "USER"}, "company": {"COMPANY", "USER"}, "employee": {"INDIVIDUAL", "EMPLOYEE"}, "admin": {"INDIVIDUAL", "ADMIN"}} {
		var userID int64
		f.scan(t, `INSERT INTO users(email,password_hash,first_name,last_name,customer_type,role,active) VALUES($1,'fixture-not-a-password','G7F','User',$2,$3,TRUE) RETURNING id`, &userID, strings.ToLower(fmt.Sprintf("%s-%s@example.invalid", f.marker, name)), profile[0], profile[1])
		f.users[name] = userID
	}
	insertCategory := func(name string, active bool) int64 {
		var id int64
		f.scan(t, `INSERT INTO categories(name,active) VALUES($1,$2) RETURNING id`, &id, name, active)
		return id
	}
	f.category = insertCategory(f.marker+" active", true)
	f.otherCategory = insertCategory(f.marker+" other", true)
	hiddenCategory := insertCategory(f.marker+" hidden", false)
	insertSub := func(category int64, name string, active bool) int64 {
		var id int64
		f.scan(t, `INSERT INTO subcategories(category_id,name,active) VALUES($1,$2,$3) RETURNING id`, &id, category, name, active)
		return id
	}
	f.subcategory = insertSub(f.category, f.marker+" alpha", true)
	f.otherSubcategory = insertSub(f.otherCategory, f.marker+" beta", true)
	hiddenSub := insertSub(f.category, f.marker+" hidden sub", false)
	hiddenParentSub := insertSub(hiddenCategory, f.marker+" hidden parent sub", true)
	f.scan(t, `INSERT INTO categories(customer_type,name,active) VALUES('COMPANY',$1,TRUE) RETURNING id`, &f.companyCategory, f.marker+" company active")
	f.scan(t, `INSERT INTO subcategories(customer_type,category_id,name,active) VALUES('COMPANY',$1,$2,TRUE) RETURNING id`, &f.companySubcategory, f.companyCategory, f.marker+" company sub")
	f.exec(t, `UPDATE categories SET icon_key='grocery' WHERE id=$1`, f.category)
	f.exec(t, `INSERT INTO category_translations(category_id,language,name) VALUES($1,'de',$2)`, f.category, "DE "+f.marker)
	f.exec(t, `INSERT INTO subcategory_translations(subcategory_id,language,name) VALUES($1,'de',$2)`, f.subcategory, "DE sub "+f.marker)
	var tax int64
	f.scan(t, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, &tax, f.marker+" tax")
	insertProduct := func(ref, name string, cat, sub int64, active bool, detail, origin *string) int64 {
		var id int64
		f.scan(t, `INSERT INTO products(reference,name,detail,category_id,subcategory_id,price_cents,unit,unit_quantity,unit_content_value,unit_content_unit,weight_kg,origin,tax_category_id,minimum_stock,active) VALUES($1,$2,$3,$4,$5,1200,'KG',1.250,0.375,'KG',2.125,$6,$7,0,$8) RETURNING id`, &id, ref, name, detail, cat, sub, origin, tax, active)
		return id
	}
	detail, origin := "Unicode éclat et détail", "Suisse"
	f.visible = insertProduct(f.marker+"-A", f.marker+" Alpha", f.category, f.subcategory, true, &detail, &origin)
	f.zero = insertProduct(f.marker+"-B", f.marker+" Bravo", f.category, f.subcategory, true, nil, nil)
	f.absent = insertProduct(f.marker+"-C", f.marker+" Charlie", f.category, f.subcategory, true, nil, nil)
	f.promoted = insertProduct(f.marker+"-D", f.marker+" Delta", f.category, f.subcategory, true, nil, nil)
	f.future = insertProduct(f.marker+"-E", f.marker+" Echo", f.category, f.subcategory, true, nil, nil)
	literalDetail := f.marker + "-LIT%_\\"
	f.literal = insertProduct(f.marker+"-F", f.marker+" Foxtrot", f.category, f.subcategory, true, &literalDetail, nil)
	f.hiddenProduct = insertProduct(f.marker+"-H1", f.marker+" hidden product", f.category, f.subcategory, false, nil, nil)
	f.hiddenCategoryProduct = insertProduct(f.marker+"-H2", f.marker+" hidden category", hiddenCategory, hiddenParentSub, true, nil, nil)
	f.hiddenSubcategoryProduct = insertProduct(f.marker+"-H3", f.marker+" hidden subcategory", f.category, hiddenSub, true, nil, nil)
	f.exec(t, `INSERT INTO catalog_product_publications
        (product_id,customer_type,category_id,subcategory_id,price_cents,active)
    SELECT id,'COMPANY',$1,$2,price_cents,active
    FROM products WHERE reference LIKE $3`, f.companyCategory, f.companySubcategory, f.marker+"%")
	f.exec(t, `INSERT INTO stocks(product_id,quantity) VALUES($1,5),($2,0),($3,2),($4,3),($5,1)`, f.visible, f.zero, f.promoted, f.future, f.literal)
	now := time.Now().UTC()
	f.exec(t, `INSERT INTO product_promotions(product_id,promotional_price_cents,starts_at,ends_at,active) VALUES($1,900,$2,$3,TRUE),($4,800,$5,NULL,TRUE)`, f.promoted, now.Add(-time.Hour), now.Add(time.Hour), f.future, now.Add(24*time.Hour))
	f.exec(t, `INSERT INTO catalog_product_promotions(publication_id,promotional_price_cents,starts_at,ends_at,active)
        SELECT publication.id,promotion.promotional_price_cents,promotion.starts_at,promotion.ends_at,promotion.active
        FROM catalog_product_publications AS publication
        JOIN product_promotions AS promotion ON promotion.product_id=publication.product_id
        WHERE publication.customer_type='COMPANY' AND publication.product_id=ANY($1)`, []int64{f.promoted, f.future})
	store, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := store.Save(context.Background(), f.literal, ".png", bytes.NewReader([]byte("\x89PNG\r\n\x1a\nG7F")))
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, `UPDATE products SET image_path=$2 WHERE id=$1`, f.literal, key)
	f.customImage = key
	f.customImageProduct = "/catalog/products/" + idCatalogE2E(f.literal) + "/image"
	sessionService := sessions.NewService(sessions.NewRepository(pool), nil, nil)
	for name, id := range f.users {
		created, err := sessionService.Create(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		f.sessions[name] = created
	}
	catalogService := catalog.NewService(catalog.NewRepository(pool), nil)
	catalogHandler := catalog.NewHandler(catalogService, catalog.NewImageService(catalogService, store))
	cookie := auth.CookieConfig{LocalHTTP: true}
	f.router = NewRouter(auth.NewHandler(nil, sessionService, cookie), catalogHandler, categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(sessionService, cookie), auth.RequireMutationAuthentication(sessionService, cookie))
	return f
}

func (f *catalogE2EFixture) scan(t *testing.T, query string, destination any, args ...any) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(), query, args...).Scan(destination); err != nil {
		t.Fatal(err)
	}
}
func (f *catalogE2EFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}
func (f *catalogE2EFixture) get(profile, path, etag string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if profile != "anonymous" {
		request = catalogE2ERequest(http.MethodGet, path, f.sessions[profile])
	}
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)
	return response
}
func catalogE2ERequest(method, path string, session sessions.CreatedSession) *http.Request {
	request := httptest.NewRequest(method, path, nil)
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: session.Token})
	return request
}
func decodeCatalogE2E(t *testing.T, response *httptest.ResponseRecorder, destination any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), destination); err != nil {
		t.Fatalf("decode status=%d body=%s err=%v", response.Code, response.Body.String(), err)
	}
}
func idCatalogE2E(id int64) string { return strconv.FormatInt(id, 10) }
func catalogE2EUserIDs(f *catalogE2EFixture) []int64 {
	ids := make([]int64, 0, len(f.users))
	for _, id := range f.users {
		ids = append(ids, id)
	}
	return ids
}

var _ = math.MaxInt64
