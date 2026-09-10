// Command dev-seed-catalog crée un petit catalogue fictif pour le développement local.
// Il n'est appelé ni par le serveur de production, ni par le Migration Runner.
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

const allowSeedEnvironment = "FOODSHOP_ALLOW_DEV_SEED"

type productSpec struct {
	reference, name, detail, category, subcategory, unit, origin string
	price, stock                                                 int32
	promotionalPrice                                             *int32
}

var developmentProducts = []productSpec{
	{"DEV-CAT-CARROT", "Carottes de démonstration", "Légume fictif pour l'interface", "DEV — Légumes", "DEV — Légumes racines", "KG", "Suisse", 390, 18, nil},
	{"DEV-CAT-TOMATO", "Tomates de démonstration", "Produit fictif en promotion", "DEV — Légumes", "DEV — Légumes frais", "KG", "Suisse", 590, 12, int32Pointer(449)},
	{"DEV-CAT-POTATO", "Pommes de terre fictives", "Sac de développement", "DEV — Légumes", "DEV — Légumes racines", "KG", "Suisse", 320, 0, nil},
	{"DEV-CAT-APPLE", "Pommes de démonstration", "Variété fictive", "DEV — Fruits", "DEV — Fruits locaux", "KG", "Suisse", 450, 20, nil},
	{"DEV-CAT-PEAR", "Poires de démonstration", "Catalogue local", "DEV — Fruits", "DEV — Fruits locaux", "KG", "Suisse", 520, 9, int32Pointer(420)},
	{"DEV-CAT-LEMON", "Citrons fictifs", "À la pièce", "DEV — Fruits", "DEV — Agrumes", "PIECE", "Espagne", 95, 30, nil},
	{"DEV-CAT-BASIL", "Basilic de démonstration", "Herbe fictive", "DEV — Herbes", "DEV — Herbes fraîches", "PIECE", "Suisse", 280, 8, nil},
	{"DEV-CAT-MINT", "Menthe de démonstration", "Herbe fictive sans stock", "DEV — Herbes", "DEV — Herbes fraîches", "PIECE", "Suisse", 250, -1, nil},
	{"DEV-CAT-WATER", "Eau de démonstration", "Bouteille fictive", "DEV — Boissons", "DEV — Boissons froides", "BOUTEILLE", "Suisse", 180, 24, nil},
	{"DEV-CAT-JUICE", "Jus de pomme fictif", "Bouteille de développement", "DEV — Boissons", "DEV — Boissons froides", "BOUTEILLE", "Suisse", 420, 7, int32Pointer(350)},
	{"DEV-CAT-RICE", "Riz de démonstration", "Colis fictif", "DEV — Épicerie", "DEV — Produits secs", "COLIS", "Italie", 690, 11, nil},
	{"DEV-CAT-PASTA", "Pâtes de démonstration", "Produit fictif", "DEV — Épicerie", "DEV — Produits secs", "COLIS", "Italie", 390, 16, nil},
}

func int32Pointer(value int32) *int32 { return &value }

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("dev catalog seed: impossible de charger .env")
	}
	if err := validateOptIn(os.Getenv(allowSeedEnvironment)); err != nil {
		return err
	}
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := database.Connect(cfg)
	if err != nil {
		return errors.New("dev catalog seed: connexion PostgreSQL impossible")
	}
	defer conn.Close(context.Background())
	if err := seed(ctx, conn); err != nil {
		return err
	}
	log.Printf("dev catalog seed: %d produits vérifiés", len(developmentProducts))
	return nil
}

func validateOptIn(value string) error {
	if value != "1" {
		return fmt.Errorf("dev catalog seed refused: set %s=1 explicitly", allowSeedEnvironment)
	}
	return nil
}

func seed(ctx context.Context, conn *pgx.Conn) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return errors.New("dev catalog seed: begin transaction failed")
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('foodshop-dev-seed-catalog'))"); err != nil {
		return errors.New("dev catalog seed: advisory lock failed")
	}
	if err := seedCatalog(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return errors.New("dev catalog seed: commit failed")
	}
	return nil
}

func seedCatalog(ctx context.Context, tx pgx.Tx) error {
	taxID, err := ensureTax(ctx, tx)
	if err != nil {
		return err
	}
	categories := make(map[string]int64)
	subcategories := make(map[string]int64)
	for _, spec := range developmentProducts {
		taxonomy := make(map[string][2]int64, 2)
		for _, audience := range []string{"INDIVIDUAL", "COMPANY"} {
			categoryKey := audience + "\x00" + spec.category
			categoryID, ok := categories[categoryKey]
			if !ok {
				categoryID, err = ensureCategory(ctx, tx, audience, spec.category)
				if err != nil {
					return err
				}
				categories[categoryKey] = categoryID
			}
			subcategoryKey := audience + "\x00" + spec.subcategory
			subcategoryID, ok := subcategories[subcategoryKey]
			if !ok {
				subcategoryID, err = ensureSubcategory(ctx, tx, audience, categoryID, spec.subcategory)
				if err != nil {
					return err
				}
				subcategories[subcategoryKey] = subcategoryID
			}
			taxonomy[audience] = [2]int64{categoryID, subcategoryID}
		}
		individual := taxonomy["INDIVIDUAL"]
		productID, err := ensureProduct(ctx, tx, taxID, individual[0], individual[1], spec)
		if err != nil {
			return err
		}
		for _, audience := range []string{"INDIVIDUAL", "COMPANY"} {
			ids := taxonomy[audience]
			if err := ensurePublication(ctx, tx, productID, audience, ids[0], ids[1], spec.price); err != nil {
				return err
			}
		}
		if err := ensureStock(ctx, tx, productID, spec.stock); err != nil {
			return err
		}
		if err := ensurePromotion(ctx, tx, productID, spec.promotionalPrice); err != nil {
			return err
		}
		for _, audience := range []string{"INDIVIDUAL", "COMPANY"} {
			if err := ensurePublicationPromotion(ctx, tx, productID, audience, spec.promotionalPrice); err != nil {
				return err
			}
		}
	}
	return nil
}

func ensureTax(ctx context.Context, tx pgx.Tx) (int64, error) {
	const name = "DEV — Catalogue TVA 8.10"
	var id int64
	var rate string
	var active bool
	err := tx.QueryRow(ctx, `SELECT id,rate::text,active FROM tax_categories WHERE name=$1 FOR UPDATE`, name).Scan(&id, &rate, &active)
	if err == nil {
		if rate != "8.10" || !active {
			return 0, errors.New("dev catalog seed: tax category incompatible")
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New("dev catalog seed: inspect tax category failed")
	}
	err = tx.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, name).Scan(&id)
	return id, wrapSeedError("create tax category", err)
}

func ensureCategory(ctx context.Context, tx pgx.Tx, audience, name string) (int64, error) {
	var id int64
	var active bool
	err := tx.QueryRow(ctx, `SELECT id,active FROM categories WHERE customer_type=$1 AND name=$2 FOR UPDATE`, audience, name).Scan(&id, &active)
	if err == nil {
		if !active {
			return 0, fmt.Errorf("dev catalog seed: category %q is inactive", name)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New("dev catalog seed: inspect category failed")
	}
	err = tx.QueryRow(ctx, `INSERT INTO categories(customer_type,name,active) VALUES($1,$2,TRUE) RETURNING id`, audience, name).Scan(&id)
	return id, wrapSeedError("create category", err)
}

func ensureSubcategory(ctx context.Context, tx pgx.Tx, audience string, categoryID int64, name string) (int64, error) {
	var id, persistedCategory int64
	var active bool
	err := tx.QueryRow(ctx, `SELECT id,category_id,active FROM subcategories WHERE customer_type=$1 AND name=$2 FOR UPDATE`, audience, name).Scan(&id, &persistedCategory, &active)
	if err == nil {
		if persistedCategory != categoryID || !active {
			return 0, fmt.Errorf("dev catalog seed: subcategory %q is incompatible", name)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New("dev catalog seed: inspect subcategory failed")
	}
	err = tx.QueryRow(ctx, `INSERT INTO subcategories(customer_type,category_id,name,active) VALUES($1,$2,$3,TRUE) RETURNING id`, audience, categoryID, name).Scan(&id)
	return id, wrapSeedError("create subcategory", err)
}

func ensureProduct(ctx context.Context, tx pgx.Tx, taxID, categoryID, subcategoryID int64, spec productSpec) (int64, error) {
	var id, persistedCategory, persistedSubcategory, persistedTax int64
	var name, detail, unit, origin string
	var price int32
	var active, unitQuantityMatch, contentValueMatch, contentUnitMatch, weightMatch bool
	unitQuantity, contentValue, contentUnit, weight := developmentMetadata(spec.unit)
	err := tx.QueryRow(ctx, `SELECT id,name,detail,category_id,subcategory_id,tax_category_id,price_cents,unit::text,origin,active,
    unit_quantity IS NOT DISTINCT FROM $2::numeric,
    unit_content_value IS NOT DISTINCT FROM $3::numeric,
    unit_content_unit::text IS NOT DISTINCT FROM $4,
    weight_kg IS NOT DISTINCT FROM $5::numeric
FROM products WHERE reference=$1 FOR UPDATE`, spec.reference, unitQuantity, contentValue, contentUnit, weight).
		Scan(&id, &name, &detail, &persistedCategory, &persistedSubcategory, &persistedTax, &price, &unit, &origin, &active,
			&unitQuantityMatch, &contentValueMatch, &contentUnitMatch, &weightMatch)
	if err == nil {
		if name != spec.name || detail != spec.detail || origin != spec.origin || persistedCategory != categoryID || persistedSubcategory != subcategoryID || persistedTax != taxID || price != spec.price || unit != spec.unit || !active ||
			!unitQuantityMatch || !contentValueMatch || !contentUnitMatch || !weightMatch {
			return 0, fmt.Errorf("dev catalog seed: product %s is incompatible", spec.reference)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New("dev catalog seed: inspect product failed")
	}
	err = tx.QueryRow(ctx, `INSERT INTO products(reference,name,detail,category_id,subcategory_id,price_cents,unit,
    unit_quantity,unit_content_value,unit_content_unit,weight_kg,origin,tax_category_id,minimum_stock,active)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,0,TRUE) RETURNING id`,
		spec.reference, spec.name, spec.detail, categoryID, subcategoryID, spec.price, spec.unit,
		unitQuantity, contentValue, contentUnit, weight, spec.origin, taxID).Scan(&id)
	return id, wrapSeedError("create product", err)
}

func ensurePublication(ctx context.Context, tx pgx.Tx, productID int64, audience string, categoryID, subcategoryID int64, price int32) error {
	var persistedCategory, persistedSubcategory int64
	var persistedPrice int32
	var active bool
	err := tx.QueryRow(ctx, `SELECT category_id,subcategory_id,price_cents,active
FROM catalog_product_publications
WHERE product_id=$1 AND customer_type=$2
FOR UPDATE`, productID, audience).Scan(&persistedCategory, &persistedSubcategory, &persistedPrice, &active)
	if err == nil {
		if persistedCategory != categoryID || persistedSubcategory != subcategoryID || persistedPrice != price || !active {
			return fmt.Errorf("dev catalog seed: %s publication is incompatible", audience)
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return errors.New("dev catalog seed: inspect publication failed")
	}
	_, err = tx.Exec(ctx, `INSERT INTO catalog_product_publications
    (product_id,customer_type,category_id,subcategory_id,price_cents,active)
VALUES($1,$2,$3,$4,$5,TRUE)`, productID, audience, categoryID, subcategoryID, price)
	return wrapSeedError("create publication", err)
}

func developmentMetadata(unit string) (unitQuantity, contentValue, contentUnit, weight any) {
	switch unit {
	case "KG":
		return "1.000", nil, nil, "1.000"
	case "BOUTEILLE":
		return nil, "1.000", "L", "1.050"
	case "COLIS":
		return "1.000", nil, nil, "0.500"
	default:
		return nil, nil, nil, nil
	}
}

func ensureStock(ctx context.Context, tx pgx.Tx, productID int64, wanted int32) error {
	var quantity string
	err := tx.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1 FOR UPDATE`, productID).Scan(&quantity)
	// Le seed fournit uniquement le stock initial. Une quantité déjà présente a
	// pu évoluer par des mouvements métier et ne doit jamais être réinitialisée.
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return errors.New("dev catalog seed: inspect stock failed")
	}
	if wanted < 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,$2)`, productID, wanted)
	return wrapSeedError("create stock", err)
}

func ensurePromotion(ctx context.Context, tx pgx.Tx, productID int64, wanted *int32) error {
	var price int32
	var active bool
	err := tx.QueryRow(ctx, `SELECT promotional_price_cents,active FROM product_promotions WHERE product_id=$1 FOR UPDATE`, productID).Scan(&price, &active)
	// Comme le stock, une promotion existante appartient ensuite au métier : le
	// seed ne réactive ni ne réécrit son prix lors d'une relance.
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return errors.New("dev catalog seed: inspect promotion failed")
	}
	if wanted == nil {
		return nil
	}
	_, err = tx.Exec(ctx, `INSERT INTO product_promotions(product_id,promotional_price_cents,active) VALUES($1,$2,TRUE)`, productID, *wanted)
	return wrapSeedError("create promotion", err)
}

func ensurePublicationPromotion(ctx context.Context, tx pgx.Tx, productID int64, audience string, wanted *int32) error {
	var price int32
	var active bool
	err := tx.QueryRow(ctx, `SELECT promotion.promotional_price_cents,promotion.active
FROM catalog_product_publications AS publication
JOIN catalog_product_promotions AS promotion ON promotion.publication_id=publication.id
WHERE publication.product_id=$1 AND publication.customer_type=$2
FOR UPDATE OF promotion`, productID, audience).Scan(&price, &active)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return errors.New("dev catalog seed: inspect publication promotion failed")
	}
	if wanted == nil {
		return nil
	}
	_, err = tx.Exec(ctx, `INSERT INTO catalog_product_promotions
    (publication_id,promotional_price_cents,active)
SELECT id,$3,TRUE
FROM catalog_product_publications
WHERE product_id=$1 AND customer_type=$2`, productID, audience, *wanted)
	return wrapSeedError("create publication promotion", err)
}

func wrapSeedError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("dev catalog seed: %s failed", operation)
}
