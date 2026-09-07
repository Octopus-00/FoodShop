// Command dev-seed-catalog-volume crée un catalogue fictif volumineux pour
// vérifier localement la pagination et les lectures Catalogue avec 1 000+ produits.
// Il n'est appelé ni par le serveur, ni par le Migration Runner.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

const (
	allowSeedEnvironment  = "FOODSHOP_ALLOW_DEV_SEED"
	volumeProductCount    = 1200
	volumeCategoryCount   = 10
	volumeSubcategories   = 4
	volumeReferencePrefix = "DEV-VOL-"
)

type volumeProductSpec struct {
	reference, name, detail, category, subcategory, unit, origin string
	price, stock                                                 int32
	promotionalPrice                                             *int32
}

type volumeCounts struct {
	products, categories, subcategories, stocks, promotions int
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("dev catalog volume seed: impossible de charger .env")
	}
	if err := validateOptIn(os.Getenv(allowSeedEnvironment)); err != nil {
		return err
	}

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := database.Connect(cfg)
	if err != nil {
		return errors.New("dev catalog volume seed: connexion PostgreSQL impossible")
	}
	defer conn.Close(context.Background())

	if err := seed(ctx, conn); err != nil {
		return err
	}
	log.Printf("dev catalog volume seed: %d produits vérifiés", volumeProductCount)
	return nil
}

func validateOptIn(value string) error {
	if value != "1" {
		return fmt.Errorf("dev catalog volume seed refused: set %s=1 explicitly", allowSeedEnvironment)
	}
	return nil
}

func seed(ctx context.Context, conn *pgx.Conn) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return errors.New("dev catalog volume seed: begin transaction failed")
	}
	defer tx.Rollback(context.Background())

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('foodshop-dev-seed-catalog-volume'))"); err != nil {
		return errors.New("dev catalog volume seed: advisory lock failed")
	}
	if err := seedCatalogVolume(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return errors.New("dev catalog volume seed: commit failed")
	}
	return nil
}

func seedCatalogVolume(ctx context.Context, tx pgx.Tx) error {
	taxID, err := ensureVolumeTax(ctx, tx)
	if err != nil {
		return err
	}

	categories := make([]int64, volumeCategoryCount)
	subcategories := make([][]int64, volumeCategoryCount)
	for categoryIndex := range volumeCategoryCount {
		categoryName := volumeCategoryName(categoryIndex)
		categories[categoryIndex], err = ensureVolumeCategory(ctx, tx, categoryName)
		if err != nil {
			return err
		}
		subcategories[categoryIndex] = make([]int64, volumeSubcategories)
		for subcategoryIndex := range volumeSubcategories {
			name := volumeSubcategoryName(categoryIndex, subcategoryIndex)
			subcategories[categoryIndex][subcategoryIndex], err = ensureVolumeSubcategory(ctx, tx, categories[categoryIndex], name)
			if err != nil {
				return err
			}
		}
	}

	for productIndex := 1; productIndex <= volumeProductCount; productIndex++ {
		spec := makeVolumeProduct(productIndex)
		categoryIndex := (productIndex - 1) % volumeCategoryCount
		subcategoryIndex := ((productIndex - 1) / volumeCategoryCount) % volumeSubcategories
		productID, err := ensureVolumeProduct(ctx, tx, taxID, categories[categoryIndex], subcategories[categoryIndex][subcategoryIndex], spec)
		if err != nil {
			return err
		}
		if err := ensureVolumeStock(ctx, tx, productID, spec.stock); err != nil {
			return err
		}
		if err := ensureVolumePromotion(ctx, tx, productID, spec.promotionalPrice); err != nil {
			return err
		}
	}

	counts, err := readVolumeCounts(ctx, tx)
	if err != nil {
		return err
	}
	expected := volumeCounts{products: 1200, categories: 10, subcategories: 40, stocks: 1080, promotions: 120}
	if counts != expected {
		return fmt.Errorf("dev catalog volume seed: namespace incompatible: got %+v, want %+v", counts, expected)
	}
	return nil
}

func makeVolumeProduct(index int) volumeProductSpec {
	units := [...]string{"KG", "G", "L", "ML", "PIECE", "BOUTEILLE", "COLIS"}
	origins := [...]string{"Suisse", "Italie", "Espagne", "France"}
	unit := units[(index-1)%len(units)]
	nameGroup := "Boisson"
	switch {
	case index%100 == 3:
		nameGroup = "Herbe"
	case index%10 == 1:
		nameGroup = "Pomme"
	case index%2 == 0:
		nameGroup = "Tomate"
	}
	price := int32(125 + (index*37)%9875)
	stock := int32(5 + index%96)
	if index%10 == 0 {
		stock = -1
	} else if index%10 == 1 {
		stock = 0
	}
	var promotion *int32
	if index%10 == 2 {
		value := price - max(1, price/5)
		promotion = &value
	}
	categoryIndex := (index - 1) % volumeCategoryCount
	subcategoryIndex := ((index - 1) / volumeCategoryCount) % volumeSubcategories
	return volumeProductSpec{
		reference:   fmt.Sprintf("%s%06d", volumeReferencePrefix, index),
		name:        fmt.Sprintf("%s volume %06d", nameGroup, index),
		detail:      fmt.Sprintf("Produit fictif de volume %06d", index),
		category:    volumeCategoryName(categoryIndex),
		subcategory: volumeSubcategoryName(categoryIndex, subcategoryIndex),
		unit:        unit, origin: origins[(index-1)%len(origins)], price: price,
		stock: stock, promotionalPrice: promotion,
	}
}

func volumeCategoryName(index int) string {
	return fmt.Sprintf("DEV VOL — Catégorie %02d", index+1)
}

func volumeSubcategoryName(categoryIndex, subcategoryIndex int) string {
	return fmt.Sprintf("DEV VOL — Catégorie %02d — Sous-catégorie %02d", categoryIndex+1, subcategoryIndex+1)
}

func ensureVolumeTax(ctx context.Context, tx pgx.Tx) (int64, error) {
	const name = "DEV — Catalogue TVA 8.10"
	var id int64
	var rate string
	var active bool
	err := tx.QueryRow(ctx, `SELECT id,rate::text,active FROM tax_categories WHERE name=$1 FOR UPDATE`, name).Scan(&id, &rate, &active)
	if err == nil {
		if rate != "8.10" || !active {
			return 0, errors.New("dev catalog volume seed: tax category incompatible")
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New("dev catalog volume seed: inspect tax category failed")
	}
	err = tx.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, name).Scan(&id)
	return id, wrapVolumeError("create tax category", err)
}

func ensureVolumeCategory(ctx context.Context, tx pgx.Tx, name string) (int64, error) {
	var id int64
	var active bool
	err := tx.QueryRow(ctx, `SELECT id,active FROM categories WHERE name=$1 FOR UPDATE`, name).Scan(&id, &active)
	if err == nil {
		if !active {
			return 0, fmt.Errorf("dev catalog volume seed: category %q is inactive", name)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New("dev catalog volume seed: inspect category failed")
	}
	err = tx.QueryRow(ctx, `INSERT INTO categories(name,active) VALUES($1,TRUE) RETURNING id`, name).Scan(&id)
	return id, wrapVolumeError("create category", err)
}

func ensureVolumeSubcategory(ctx context.Context, tx pgx.Tx, categoryID int64, name string) (int64, error) {
	var id, persistedCategory int64
	var active bool
	err := tx.QueryRow(ctx, `SELECT id,category_id,active FROM subcategories WHERE name=$1 FOR UPDATE`, name).Scan(&id, &persistedCategory, &active)
	if err == nil {
		if persistedCategory != categoryID || !active {
			return 0, fmt.Errorf("dev catalog volume seed: subcategory %q is incompatible", name)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New("dev catalog volume seed: inspect subcategory failed")
	}
	err = tx.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,active) VALUES($1,$2,TRUE) RETURNING id`, categoryID, name).Scan(&id)
	return id, wrapVolumeError("create subcategory", err)
}

func ensureVolumeProduct(ctx context.Context, tx pgx.Tx, taxID, categoryID, subcategoryID int64, spec volumeProductSpec) (int64, error) {
	unitQuantity, contentValue, contentUnit, weight := volumeMetadata(spec.unit, spec.reference)
	var id, persistedCategory, persistedSubcategory, persistedTax int64
	var name, detail, unit, origin string
	var price int32
	var active, unitQuantityMatch, contentValueMatch, contentUnitMatch, weightMatch bool
	err := tx.QueryRow(ctx, `SELECT id,name,detail,category_id,subcategory_id,tax_category_id,price_cents,unit::text,origin,active,
    unit_quantity IS NOT DISTINCT FROM $2::numeric,
    unit_content_value IS NOT DISTINCT FROM $3::numeric,
    unit_content_unit::text IS NOT DISTINCT FROM $4,
    weight_kg IS NOT DISTINCT FROM $5::numeric
FROM products WHERE reference=$1 FOR UPDATE`, spec.reference, unitQuantity, contentValue, contentUnit, weight).
		Scan(&id, &name, &detail, &persistedCategory, &persistedSubcategory, &persistedTax, &price, &unit, &origin, &active,
			&unitQuantityMatch, &contentValueMatch, &contentUnitMatch, &weightMatch)
	if err == nil {
		if name != spec.name || detail != spec.detail || persistedCategory != categoryID || persistedSubcategory != subcategoryID ||
			persistedTax != taxID || price != spec.price || unit != spec.unit || origin != spec.origin || !active ||
			!unitQuantityMatch || !contentValueMatch || !contentUnitMatch || !weightMatch {
			return 0, fmt.Errorf("dev catalog volume seed: product %s is incompatible", spec.reference)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New("dev catalog volume seed: inspect product failed")
	}
	err = tx.QueryRow(ctx, `INSERT INTO products(reference,name,detail,category_id,subcategory_id,price_cents,unit,
    unit_quantity,unit_content_value,unit_content_unit,weight_kg,origin,tax_category_id,minimum_stock,active)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,0,TRUE) RETURNING id`,
		spec.reference, spec.name, spec.detail, categoryID, subcategoryID, spec.price, spec.unit,
		unitQuantity, contentValue, contentUnit, weight, spec.origin, taxID).Scan(&id)
	return id, wrapVolumeError("create product", err)
}

func volumeMetadata(unit, reference string) (unitQuantity, contentValue, contentUnit, weight any) {
	lastDigit := int(reference[len(reference)-1] - '0')
	if lastDigit%3 == 0 {
		return nil, nil, nil, nil
	}
	switch unit {
	case "KG":
		return "1.000", nil, nil, "1.000"
	case "G":
		return "500.000", nil, nil, "0.500"
	case "L":
		return nil, "1.000", "L", "1.050"
	case "ML":
		return nil, "500.000", "ML", "0.525"
	case "BOUTEILLE":
		return nil, "750.000", "ML", "0.800"
	case "COLIS":
		return "6.000", nil, nil, "2.000"
	default:
		return nil, nil, nil, nil
	}
}

func ensureVolumeStock(ctx context.Context, tx pgx.Tx, productID int64, wanted int32) error {
	var quantity string
	err := tx.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1 FOR UPDATE`, productID).Scan(&quantity)
	if wanted < 0 {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return errors.New("dev catalog volume seed: inspect absent stock failed")
		}
		return errors.New("dev catalog volume seed: expected product without stock")
	}
	expected := fmt.Sprintf("%d.000", wanted)
	if err == nil {
		if quantity != expected {
			return errors.New("dev catalog volume seed: existing stock is incompatible")
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return errors.New("dev catalog volume seed: inspect stock failed")
	}
	_, err = tx.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,$2)`, productID, wanted)
	return wrapVolumeError("create stock", err)
}

func ensureVolumePromotion(ctx context.Context, tx pgx.Tx, productID int64, wanted *int32) error {
	var price int32
	var active bool
	err := tx.QueryRow(ctx, `SELECT promotional_price_cents,active FROM product_promotions WHERE product_id=$1 FOR UPDATE`, productID).Scan(&price, &active)
	if wanted == nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return errors.New("dev catalog volume seed: inspect absent promotion failed")
		}
		return errors.New("dev catalog volume seed: unexpected existing promotion")
	}
	if err == nil {
		if price != *wanted || !active {
			return errors.New("dev catalog volume seed: existing promotion is incompatible")
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return errors.New("dev catalog volume seed: inspect promotion failed")
	}
	_, err = tx.Exec(ctx, `INSERT INTO product_promotions(product_id,promotional_price_cents,active) VALUES($1,$2,TRUE)`, productID, *wanted)
	return wrapVolumeError("create promotion", err)
}

func readVolumeCounts(ctx context.Context, tx pgx.Tx) (volumeCounts, error) {
	var counts volumeCounts
	queries := []struct {
		query string
		value *int
	}{
		{`SELECT COUNT(*) FROM products WHERE reference LIKE 'DEV-VOL-%'`, &counts.products},
		{`SELECT COUNT(*) FROM categories WHERE name LIKE 'DEV VOL — Catégorie __'`, &counts.categories},
		{`SELECT COUNT(*) FROM subcategories WHERE name LIKE 'DEV VOL — Catégorie __ — Sous-catégorie __'`, &counts.subcategories},
		{`SELECT COUNT(*) FROM stocks s JOIN products p ON p.id=s.product_id WHERE p.reference LIKE 'DEV-VOL-%'`, &counts.stocks},
		{`SELECT COUNT(*) FROM product_promotions pp JOIN products p ON p.id=pp.product_id WHERE p.reference LIKE 'DEV-VOL-%'`, &counts.promotions},
	}
	for _, item := range queries {
		if err := tx.QueryRow(ctx, item.query).Scan(item.value); err != nil {
			return volumeCounts{}, errors.New("dev catalog volume seed: count namespace failed")
		}
	}
	return counts, nil
}

func wrapVolumeError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("dev catalog volume seed: %s failed", operation)
}
