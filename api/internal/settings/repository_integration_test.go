package settings_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"sync"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/settings"
	"foodshop/api/internal/storage"
	"foodshop/api/internal/testdb"
	"github.com/joho/godotenv"
)

// Deux mises à jour concurrentes partent de la même version observée : une seule doit gagner, ce
// qui prouve l'autorité de ExpectedUpdatedAt dans PostgreSQL.
func TestRepositoryPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("configuration de test absente")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "settings", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	repository := settings.NewRepository(pool)
	original, err := repository.GetSellerSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var invoiceCount int
	if err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM invoices").Scan(&invoiceCount); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `UPDATE seller_settings SET legal_name=$1,address=$2,postal_code=$3,locality=$4,country=$5,uid=$6,vat_number=$7,email=$8,phone=$9,logo_path=$10,logo_sha256=$11,updated_at=$12 WHERE id=1`, original.LegalName, original.Address, original.PostalCode, original.Locality, original.Country, original.UID, original.VATNumber, original.Email, original.Phone, original.LogoPath, hash(original.LogoSHA256), original.UpdatedAt)
		_, _ = pool.Exec(context.Background(), "DELETE FROM file_deletion_outbox WHERE storage_key LIKE 'seller/test-%'")
	})

	input := settings.UpdateSellerSettingsInput{LegalName: "FOODSHOP TEST", Address: original.Address, PostalCode: original.PostalCode, Locality: original.Locality, Country: original.Country, UID: nil, VATNumber: nil, Email: original.Email, Phone: original.Phone, ExpectedUpdatedAt: original.UpdatedAt}
	type outcome struct {
		value settings.SellerSettings
		err   error
	}
	outcomes := make(chan outcome, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			ready.Done()
			<-start
			value, updateErr := repository.UpdateSellerSettings(ctx, input)
			outcomes <- outcome{value, updateErr}
		}()
	}
	ready.Wait()
	close(start)
	successes, stales := 0, 0
	var updated settings.SellerSettings
	for range 2 {
		result := <-outcomes
		if result.err == nil {
			successes++
			updated = result.value
		} else if errors.Is(result.err, settings.ErrStaleSellerSettings) {
			stales++
		} else {
			t.Fatal(result.err)
		}
	}
	if successes != 1 || stales != 1 || updated.LegalName != "FOODSHOP TEST" || !updated.UpdatedAt.After(original.UpdatedAt) {
		t.Fatalf("concurrence incorrecte succès=%d stale=%d", successes, stales)
	}
	if original.LogoPath == nil {
		imageStore, createErr := storage.NewLocalImageStore(t.TempDir())
		if createErr != nil {
			t.Fatal(createErr)
		}
		service := settings.NewService(repository, imageStore)
		first, replaceErr := service.ReplaceLogo(ctx, bytes.NewReader(testPNG(t, color.RGBA{R: 255, A: 255})))
		if replaceErr != nil || first.LogoPath == nil {
			t.Fatalf("premier logo: %v", replaceErr)
		}
		firstKey := *first.LogoPath
		second, replaceErr := service.ReplaceLogo(ctx, bytes.NewReader(testPNG(t, color.RGBA{B: 255, A: 255})))
		if replaceErr != nil || second.LogoPath == nil || *second.LogoPath == firstKey {
			t.Fatalf("remplacement logo: %v", replaceErr)
		}
		secondKey := *second.LogoPath
		if _, removeErr := service.RemoveLogo(ctx); removeErr != nil {
			t.Fatal(removeErr)
		}
		var queued int
		if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key IN ($1,$2) AND processed_at IS NULL`, firstKey, secondKey).Scan(&queued); err != nil || queued != 2 {
			t.Fatalf("outbox logo=%d err=%v", queued, err)
		}
		if err = imageStore.Remove(ctx, firstKey); err != nil {
			t.Fatal(err)
		}
		if err = imageStore.Remove(ctx, secondKey); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `DELETE FROM file_deletion_outbox WHERE storage_key IN ($1,$2)`, firstKey, secondKey); err != nil {
			t.Fatal("nettoyage outbox logo impossible")
		}
	}
	var afterInvoices int
	if err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM invoices").Scan(&afterInvoices); err != nil || afterInvoices != invoiceCount {
		t.Fatal("une Invoice a été créée")
	}
}

func testPNG(t *testing.T, fill color.RGBA) []byte {
	t.Helper()
	var output bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	picture.Set(0, 0, fill)
	if err := png.Encode(&output, picture); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func hash(value *[32]byte) []byte {
	if value == nil {
		return nil
	}
	return value[:]
}
