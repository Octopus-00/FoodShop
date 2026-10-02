package productimagebackfill

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"testing"
	"time"

	"foodshop/api/internal/storage"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5"
)

type databaseSnapshot struct {
	ImagePath          string
	ProductUpdatedAt   time.Time
	PublicationPrice   int32
	PublicationActive  bool
	PublicationUpdated time.Time
	StockQuantity      string
	StockUpdated       time.Time
}

func TestPostgresRepositoryBackfillIsReadOnly(t *testing.T) {
	database := testdb.Create(t, "thumbbackfill", "../../migrations")
	pool := database.Pool
	ctx := context.Background()
	var categoryID, subcategoryID, taxID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM categories WHERE customer_type='INDIVIDUAL' ORDER BY id LIMIT 1`).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM subcategories WHERE customer_type='INDIVIDUAL' AND category_id=$1 ORDER BY id LIMIT 1`, categoryID).Scan(&subcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM tax_categories WHERE active=TRUE ORDER BY id LIMIT 1`).Scan(&taxID); err != nil {
		t.Fatal(err)
	}

	store, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	products := make([]Product, 0, 2)
	originalHashes := make(map[string][32]byte)
	for index, original := range [][]byte{encodedJPEG(t, 720, 480), encodedPNG(t, 480, 720, true)} {
		reference := fmt.Sprintf("THUMB-E2E-%d", index+1)
		var productID int64
		if err := pool.QueryRow(ctx, `INSERT INTO products
    (reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
VALUES($1,$2,$3,$4,1200,'PIECE',$5,0,TRUE) RETURNING id`, reference, reference, categoryID, subcategoryID, taxID).Scan(&productID); err != nil {
			t.Fatal(err)
		}
		key, err := store.Save(ctx, productID, imageExtension(original), bytes.NewReader(original))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE products SET image_path=$2 WHERE id=$1`, productID, key); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,7.500)`, productID); err != nil {
			t.Fatal(err)
		}
		products = append(products, Product{ID: productID, Reference: reference, ImagePath: key})
		originalHashes[key] = sha256.Sum256(original)
	}
	var noImageID int64
	if err := pool.QueryRow(ctx, `INSERT INTO products
    (reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
VALUES('THUMB-E2E-NONE','No image',$1,$2,1200,'PIECE',$3,0,TRUE) RETURNING id`, categoryID, subcategoryID, taxID).Scan(&noImageID); err != nil {
		t.Fatal(err)
	}

	before := make(map[int64]databaseSnapshot)
	for _, product := range products {
		before[product.ID] = readDatabaseSnapshot(t, ctx, pool, product.ID)
	}
	repository := NewPostgresRepository(pool)
	listed, err := repository.ListProductImages(ctx)
	if err != nil || len(listed) != 2 || listed[0].ID != products[0].ID || listed[1].ID != products[1].ID {
		t.Fatalf("listed=%+v err=%v", listed, err)
	}
	for _, product := range listed {
		if product.ID == noImageID || product.Reference == "" || product.ImagePath == "" {
			t.Fatalf("invalid repository projection: %+v", product)
		}
	}
	result, err := New(repository, store).Run(ctx, false)
	if err != nil || result.Total != 2 || result.Generated != 2 || result.Failed != 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	for _, product := range products {
		if after := readDatabaseSnapshot(t, ctx, pool, product.ID); after != before[product.ID] {
			t.Fatalf("database changed for product %d: before=%+v after=%+v", product.ID, before[product.ID], after)
		}
		opened, err := store.Open(ctx, product.ImagePath)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(opened.Content)
		_ = opened.Content.Close()
		if sha256.Sum256(data) != originalHashes[product.ImagePath] {
			t.Fatalf("original changed for product %d", product.ID)
		}
	}
}

func readDatabaseSnapshot(t *testing.T, ctx context.Context, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, productID int64) databaseSnapshot {
	t.Helper()
	var snapshot databaseSnapshot
	if err := pool.QueryRow(ctx, `SELECT p.image_path,p.updated_at,publication.price_cents,publication.active,publication.updated_at,
    stock.quantity::text,stock.updated_at
FROM products AS p
JOIN catalog_product_publications AS publication ON publication.product_id=p.id AND publication.customer_type='INDIVIDUAL'
JOIN stocks AS stock ON stock.product_id=p.id
WHERE p.id=$1`, productID).Scan(&snapshot.ImagePath, &snapshot.ProductUpdatedAt, &snapshot.PublicationPrice,
		&snapshot.PublicationActive, &snapshot.PublicationUpdated, &snapshot.StockQuantity, &snapshot.StockUpdated); err != nil {
		t.Fatal(err)
	}
	return snapshot
}
