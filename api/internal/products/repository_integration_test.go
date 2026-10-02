package products_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/products"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

const fixturePrefix = "E2E45I"

// Ce scénario PostgreSQL couvre les contraintes Product/Publication/Image et l'Outbox. Les échecs
// injectés doivent préserver simultanément métadonnées DB et ownership des fichiers.
func TestRepositoryIntegration(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "products", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion à foodshop impossible")
	}
	t.Cleanup(pool.Close)

	cleanupFixtures(t, ctx, pool)
	t.Cleanup(func() { cleanupFixtures(t, context.Background(), pool) })
	fixture := createFixtureParents(t, ctx, pool)
	repository := products.NewRepository(pool)

	t.Run("admin active serializes concurrent mutations", func(t *testing.T) {
		created, err := repository.CreateAdmin(ctx, fixture.params("E2E45I-ACTIVE-RACE", "Active Race", "", true))
		if err != nil {
			t.Fatalf("CreateAdmin activation: %v", err)
		}
		type outcome struct {
			result products.AdminActiveResult
			err    error
		}
		outcomes := make(chan outcome, 2)
		var ready sync.WaitGroup
		ready.Add(2)
		start := make(chan struct{})
		for range 2 {
			go func() {
				ready.Done()
				<-start
				result, mutationErr := repository.SetAdminActive(ctx, created.ID, false, created.UpdatedAt)
				outcomes <- outcome{result, mutationErr}
			}()
		}
		ready.Wait()
		close(start)

		var success products.AdminActiveResult
		successes, conflicts := 0, 0
		for range 2 {
			outcome := <-outcomes
			switch {
			case outcome.err == nil:
				successes++
				success = outcome.result
			case errors.Is(outcome.err, products.ErrProductVersionConflict), errors.Is(outcome.err, products.ErrProductStateConflict):
				conflicts++
			default:
				t.Fatalf("résultat concurrent inattendu: %v", outcome.err)
			}
		}
		if successes != 1 || conflicts != 1 || success.Active || !success.UpdatedAt.After(created.UpdatedAt) {
			t.Fatalf("sérialisation incorrecte: succès=%d conflits=%d résultat=%+v", successes, conflicts, success)
		}

		if _, err := repository.SetAdminActive(ctx, created.ID, false, success.UpdatedAt); !errors.Is(err, products.ErrProductStateConflict) {
			t.Fatalf("même état non refusé: %v", err)
		}
		var active bool
		var updatedAt time.Time
		if err := pool.QueryRow(ctx, "SELECT active,updated_at FROM products WHERE id=$1", created.ID).Scan(&active, &updatedAt); err != nil || active || !updatedAt.Equal(success.UpdatedAt) {
			t.Fatalf("écriture parasite après conflit: active=%t updated_at=%s err=%v", active, updatedAt, err)
		}
	})

	t.Run("admin create writes product only", func(t *testing.T) {
		params := fixture.params("E2E45I-ADMIN-CREATE", "Admin Create", "", true)
		created, err := repository.CreateAdmin(ctx, params)
		if err != nil || created.ID <= 0 || created.ImagePath != nil {
			t.Fatalf("CreateAdmin incorrect: product=%+v err=%v", created, err)
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stocks WHERE product_id=$1", created.ID, 0)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_id=$1", created.ID, 0)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM product_promotions WHERE product_id=$1", created.ID, 0)
	})

	t.Run("audience create and publish preserve one physical product and stock", func(t *testing.T) {
		params := fixture.params("E2E45I-AUDIENCE", "Audience Product", "", true)
		params.InitialStock = "0"
		params.CategoryID, params.SubcategoryID = fixture.companyCategoryID, fixture.companySubcategoryID
		created, err := repository.CreateAdminForAudience(ctx, catalogaudience.Company, params)
		if err != nil {
			t.Fatalf("CreateAdminForAudience Company: %v", err)
		}
		if !regexp.MustCompile(`^P[0-9]{6,}$`).MatchString(created.Reference) || created.Reference == params.Reference {
			t.Fatalf("référence automatique incorrecte: %q", created.Reference)
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM products WHERE id=$1", created.ID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stocks WHERE product_id=$1", created.ID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM catalog_product_publications WHERE product_id=$1 AND customer_type='COMPANY'", created.ID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM catalog_product_publications WHERE product_id=$1 AND customer_type='INDIVIDUAL'", created.ID, 0)

		published, err := repository.PublishExisting(ctx, catalogaudience.Individual, created.ID, products.PublishExistingInput{
			CategoryID: fixture.categoryID, SubcategoryID: fixture.subcategoryID, PriceCents: 799, Active: false,
		})
		if err != nil || published.ID != created.ID || published.PriceCents != 799 || published.Active {
			t.Fatalf("PublishExisting Individual: product=%+v err=%v", published, err)
		}
		if published.Reference != created.Reference {
			t.Fatalf("PublishExisting a remplacé la référence: avant=%q après=%q", created.Reference, published.Reference)
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM products WHERE id=$1", created.ID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stocks WHERE product_id=$1", created.ID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM catalog_product_publications WHERE product_id=$1", created.ID, 2)
		if _, err := repository.PublishExisting(ctx, catalogaudience.Individual, created.ID, products.PublishExistingInput{
			CategoryID: fixture.categoryID, SubcategoryID: fixture.subcategoryID, PriceCents: 799, Active: true,
		}); !errors.Is(err, products.ErrPublicationExists) {
			t.Fatalf("publication dupliquée non refusée: %v", err)
		}
	})

	t.Run("audience create reserves unique references concurrently", func(t *testing.T) {
		type outcome struct {
			product products.AdminProduct
			err     error
		}
		outcomes := make(chan outcome, 2)
		var ready sync.WaitGroup
		ready.Add(2)
		start := make(chan struct{})
		for i := range 2 {
			go func(index int) {
				params := fixture.params("IGNORED", "E2E45I Automatic Concurrent "+string(rune('A'+index)), "0", true)
				ready.Done()
				<-start
				product, createErr := repository.CreateAdminForAudience(ctx, catalogaudience.Individual, params)
				outcomes <- outcome{product, createErr}
			}(i)
		}
		ready.Wait()
		close(start)
		first, second := <-outcomes, <-outcomes
		if first.err != nil || second.err != nil || first.product.Reference == second.product.Reference ||
			!regexp.MustCompile(`^P[0-9]{6,}$`).MatchString(first.product.Reference) ||
			!regexp.MustCompile(`^P[0-9]{6,}$`).MatchString(second.product.Reference) {
			t.Fatalf("créations concurrentes incorrectes: first=%+v second=%+v", first, second)
		}
	})

	t.Run("audience create rolls back product after generated reference", func(t *testing.T) {
		params := fixture.params("IGNORED", "E2E45I Automatic Rollback", "-1", true)
		if _, err := repository.CreateAdminForAudience(ctx, catalogaudience.Individual, params); err == nil {
			t.Fatal("stock invalide accepté")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM products WHERE name=$1", "E2E45I Automatic Rollback", 0)
	})

	t.Run("concurrent publication creates exactly one audience row", func(t *testing.T) {
		product := createProduct(t, ctx, repository, fixture.params("E2E45I-PUBLISH-RACE", "Publish Race", "0", true))
		input := products.PublishExistingInput{CategoryID: fixture.companyCategoryID, SubcategoryID: fixture.companySubcategoryID, PriceCents: 500, Active: true}
		outcomes := make(chan error, 2)
		var ready sync.WaitGroup
		ready.Add(2)
		start := make(chan struct{})
		for range 2 {
			go func() {
				ready.Done()
				<-start
				_, publishErr := repository.PublishExisting(ctx, catalogaudience.Company, product.ID, input)
				outcomes <- publishErr
			}()
		}
		ready.Wait()
		close(start)
		successes, conflicts := 0, 0
		for range 2 {
			switch err := <-outcomes; {
			case err == nil:
				successes++
			case errors.Is(err, products.ErrPublicationExists):
				conflicts++
			default:
				t.Fatalf("résultat concurrent inattendu: %v", err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("publication concurrente: succès=%d conflits=%d", successes, conflicts)
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM catalog_product_publications WHERE product_id=$1 AND customer_type='COMPANY'", product.ID, 1)
	})

	t.Run("create initial stock zero", func(t *testing.T) {
		created := createProduct(t, ctx, repository, fixture.params("E2E45I-ZERO", "Zero Product", "0", true))
		assertNumeric(t, ctx, pool, "SELECT quantity FROM stocks WHERE product_id=$1", created.ID, "0")
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_id=$1", created.ID, 0)
		if created.CurrentStock != "0.000" && created.CurrentStock != "0" {
			t.Fatalf("stock lu inattendu : %s", created.CurrentStock)
		}
	})

	t.Run("create positive initial stock", func(t *testing.T) {
		created := createProduct(t, ctx, repository, fixture.params("E2E45I-POS", "Positive Product", "5.500", true))
		assertNumeric(t, ctx, pool, "SELECT quantity FROM stocks WHERE product_id=$1", created.ID, "5.500")
		var movementType, quantity, before, after, reason, reference, name string
		err := pool.QueryRow(ctx, `SELECT movement_type, quantity::text, quantity_before::text,
            quantity_after::text, reason, product_reference, product_name
            FROM stock_movements WHERE product_id=$1`, created.ID).Scan(
			&movementType, &quantity, &before, &after, &reason, &reference, &name)
		if err != nil || movementType != "RECEIPT" || quantity != "5.500" ||
			before != "0.000" || after != "5.500" || reason != "Stock initial" ||
			reference != created.Reference || name != created.Name {
			t.Fatal("mouvement initial incorrect")
		}
	})

	t.Run("create errors and atomicity", func(t *testing.T) {
		base := fixture.params("E2E45I-CONFLICT", "Conflict", "0", true)
		createProduct(t, ctx, repository, base)
		duplicate := base
		duplicate.Reference = "e2e45i-conflict"
		if _, err := repository.Create(ctx, duplicate); !errors.Is(err, products.ErrProductReferenceConflict) {
			t.Fatal("conflit de référence non mappé")
		}

		mismatch := fixture.params("E2E45I-MISMATCH", "Mismatch", "0", true)
		mismatch.SubcategoryID = fixture.otherSubcategoryID
		if _, err := repository.Create(ctx, mismatch); !errors.Is(err, products.ErrProductCategorySubcategoryMismatch) {
			t.Fatal("couple catégorie/sous-catégorie non mappé")
		}

		invalidTax := fixture.params("E2E45I-BAD-TAX", "Bad Tax", "0", true)
		invalidTax.TaxCategoryID = 9223372036854775807
		if _, err := repository.Create(ctx, invalidTax); !errors.Is(err, products.ErrTaxCategoryNotFound) {
			t.Fatal("catégorie fiscale inexistante non mappée")
		}

		negative := fixture.params("E2E45I-ATOMIC-CREATE", "Atomic Create", "-1", true)
		if _, err := repository.Create(ctx, negative); err == nil {
			t.Fatal("stock initial négatif accepté")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM products WHERE reference=$1", int64Arg(negative.Reference), 0)
		assertCount(t, ctx, pool, `SELECT COUNT(*) FROM stocks s JOIN products p ON p.id=s.product_id
            WHERE p.reference=$1`, int64Arg(negative.Reference), 0)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_reference=$1", int64Arg(negative.Reference), 0)
	})

	t.Run("get and tax lookup", func(t *testing.T) {
		active := createProduct(t, ctx, repository, fixture.params("E2E45I-GET-A", "Get Active", "0", true))
		inactive := createProduct(t, ctx, repository, fixture.params("E2E45I-GET-I", "Get Inactive", "0", false))
		for _, want := range []products.AdminProduct{active, inactive} {
			got, err := repository.GetByID(ctx, want.ID)
			if err != nil || got.ID != want.ID || got.Active != want.Active {
				t.Fatal("GetByID incorrect")
			}
		}
		if _, err := repository.GetByID(ctx, 9223372036854775807); !errors.Is(err, products.ErrProductNotFound) {
			t.Fatal("produit absent non mappé")
		}
		tax, err := repository.GetTaxCategoryByID(ctx, fixture.inactiveTaxID)
		if err != nil || tax.Active || tax.Name != fixturePrefix+" Inactive Tax" {
			t.Fatal("lecture catégorie fiscale inactive incorrecte")
		}
		if _, err := repository.GetTaxCategoryByID(ctx, 9223372036854775807); !errors.Is(err, products.ErrTaxCategoryNotFound) {
			t.Fatal("catégorie fiscale absente non mappée")
		}
	})

	t.Run("list pagination and search", func(t *testing.T) {
		first := createProduct(t, ctx, repository, fixture.params("E2E45I-SEARCH-ALPHA", "Ordinary", "0", true))
		second := createProduct(t, ctx, repository, fixture.params("E2E45I-SEARCH-BETA", "Name Needle Here", "0", false))
		result, err := repository.List(ctx, products.ListParams{Search: "E2E45I-SEARCH", Page: 1, Limit: 1})
		if err != nil || result.Total != 2 || len(result.Items) != 1 || result.Items[0].ID != first.ID {
			t.Fatal("liste paginée ou ordre incorrect")
		}
		page2, err := repository.List(ctx, products.ListParams{Search: "E2E45I-SEARCH", Page: 2, Limit: 1})
		if err != nil || page2.Total != 2 || len(page2.Items) != 1 || page2.Items[0].ID != second.ID || page2.Items[0].Active {
			t.Fatal("deuxième page ou produit inactif absent")
		}
		byReference, err := repository.List(ctx, products.ListParams{Search: "e2e45i-search-al", Page: 1, Limit: 10})
		if err != nil || byReference.Total != 1 || byReference.Items[0].ID != first.ID {
			t.Fatal("préfixe référence insensible à la casse incorrect")
		}
		byName, err := repository.List(ctx, products.ListParams{Search: "needle", Page: 1, Limit: 10})
		if err != nil || byName.Total != 1 || byName.Items[0].ID != second.ID {
			t.Fatal("sous-chaîne nom insensible à la casse incorrecte")
		}
	})

	t.Run("search treats LIKE characters literally", func(t *testing.T) {
		percent := createProduct(t, ctx, repository, fixture.params("E2E45I-LIKE%P", "Literal Percent", "0", true))
		createProduct(t, ctx, repository, fixture.params("E2E45I-LIKEXP", "Percent Decoy", "0", true))
		underscore := createProduct(t, ctx, repository, fixture.params("E2E45I-LIKE_UNDER", "Literal Underscore", "0", true))
		createProduct(t, ctx, repository, fixture.params("E2E45I-LIKEXUNDER", "Underscore Decoy", "0", true))
		backslash := createProduct(t, ctx, repository, fixture.params(`E2E45I-LIKE\SLASH`, "Literal Backslash", "0", true))

		for _, test := range []struct {
			search string
			id     int64
		}{
			{"E2E45I-LIKE%", percent.ID},
			{"E2E45I-LIKE_", underscore.ID},
			{`E2E45I-LIKE\`, backslash.ID},
		} {
			result, err := repository.List(ctx, products.ListParams{Search: test.search, Page: 1, Limit: 10})
			if err != nil || result.Total != 1 || len(result.Items) != 1 || result.Items[0].ID != test.id {
				t.Fatalf("recherche littérale %q incorrecte", test.search)
			}
		}
	})

	t.Run("update", func(t *testing.T) {
		created := createProduct(t, ctx, repository, fixture.params("E2E45I-UPDATE", "Before Update", "0", true))
		time.Sleep(2 * time.Millisecond)
		detail := "Updated detail"
		updated, err := repository.Update(ctx, created.ID, products.UpdateParams{
			Name: "After Update", Detail: &detail, CategoryID: fixture.categoryID,
			SubcategoryID: fixture.subcategoryID, PriceCents: 999, Unit: "COLIS",
			TaxCategoryID: fixture.taxCategoryID, MinimumStock: "2.000", Active: false,
		})
		if err != nil || updated.Name != "After Update" || updated.Reference != created.Reference ||
			updated.Active || !updated.UpdatedAt.After(created.UpdatedAt) {
			t.Fatal("Update incorrect")
		}
		absentParams := products.UpdateParams{Name: "Absent", CategoryID: fixture.categoryID,
			SubcategoryID: fixture.subcategoryID, PriceCents: 1, Unit: "PIECE",
			TaxCategoryID: fixture.taxCategoryID, MinimumStock: "0", Active: true}
		if _, err := repository.Update(ctx, 9223372036854775807, absentParams); !errors.Is(err, products.ErrProductNotFound) {
			t.Fatal("Update absent non mappé")
		}
	})

	t.Run("reference is immutable in database", func(t *testing.T) {
		created := createProduct(t, ctx, repository, fixture.params("E2E45I-IMMUTABLE", "Immutable", "0", true))
		_, err := pool.Exec(ctx, "UPDATE products SET reference=$2 WHERE id=$1", created.ID, "E2E45I-CHANGED")
		var postgresError *pgconn.PgError
		if !errors.As(err, &postgresError) || postgresError.Code != "23514" || postgresError.ConstraintName != "product_reference_immutable" {
			t.Fatal("immutabilité DB de la référence non appliquée")
		}
	})

	t.Run("delete outbox histories and atomicity", func(t *testing.T) {
		withoutImage := createProduct(t, ctx, repository, fixture.params("E2E45I-DELETE-NO-IMAGE", "Delete No Image", "0", true))
		if err := repository.Delete(ctx, withoutImage.ID); err != nil {
			t.Fatal("Delete sans image refusé")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key LIKE 'products/e2e45i/%'", noArg(), 0)

		withImage := createProduct(t, ctx, repository, fixture.params("E2E45I-DELETE-IMAGE", "Delete Image", "0", true))
		imageKey := "products/e2e45i/custom.webp"
		if _, err := pool.Exec(ctx, "UPDATE products SET image_path=$2 WHERE id=$1", withImage.ID, imageKey); err != nil {
			t.Fatal("fixture image impossible")
		}
		if err := repository.Delete(ctx, withImage.ID); err != nil {
			t.Fatal("Delete avec image refusé")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(imageKey), 1)

		history := createProduct(t, ctx, repository, fixture.params("E2E45I-HISTORY", "History Product", "2", true))
		orderID, invoiceID := createHistoryParents(t, ctx, pool, fixture.userID)
		if _, err := pool.Exec(ctx, `INSERT INTO order_items
			(order_id,product_id,product_reference,product_name,product_unit,quantity,unit_price_cents,vat_rate,line_ht_exact_cents,line_total_cents)
			VALUES ($1,$2,$3,$4,$5,1,$6::BIGINT,$7,$6::NUMERIC,$6::NUMERIC)`, orderID, history.ID,
			history.Reference, history.Name, history.Unit, history.PriceCents, history.TaxRate); err != nil {
			t.Fatalf("fixture order_item impossible: %v", err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO invoice_items
			(invoice_id,product_id,product_reference,product_name,product_unit,quantity,unit_price_cents,vat_rate,line_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents)
			VALUES ($1,$2,$3,$4,$5,1,$6::BIGINT,$7,$6::NUMERIC,$6::BIGINT,0,$6::BIGINT)`, invoiceID, history.ID,
			history.Reference, history.Name, history.Unit, history.PriceCents, history.TaxRate); err != nil {
			t.Fatalf("fixture invoice_item impossible: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE orders SET status='DELIVERED' WHERE id=$1`, orderID); err != nil {
			t.Fatalf("fixture order livrée impossible: %v", err)
		}
		if err := repository.Delete(ctx, history.ID); err != nil {
			t.Fatalf("Delete avec historiques refusé: %v", err)
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM order_items WHERE order_id=$1 AND product_id IS NULL", orderID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM invoice_items WHERE invoice_id=$1 AND product_id IS NULL", invoiceID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_reference=$1 AND product_id IS NULL", int64Arg(history.Reference), 1)

		if err := repository.Delete(ctx, 9223372036854775807); !errors.Is(err, products.ErrProductNotFound) {
			t.Fatal("Delete absent non mappé")
		}

		atomic := createProduct(t, ctx, repository, fixture.params("E2E45I-ATOMIC-DELETE", "Atomic Delete", "0", true))
		atomicKey := "products/e2e45i/fail.webp"
		if _, err := pool.Exec(ctx, "UPDATE products SET image_path=$2 WHERE id=$1", atomic.ID, atomicKey); err != nil {
			t.Fatal("fixture atomic image impossible")
		}
		if _, err := pool.Exec(ctx, `ALTER TABLE file_deletion_outbox
            ADD CONSTRAINT e2e45i_force_outbox_failure CHECK (storage_key <> 'products/e2e45i/fail.webp')`); err != nil {
			t.Fatal("contrainte temporaire impossible")
		}
		defer pool.Exec(context.Background(), `ALTER TABLE file_deletion_outbox
            DROP CONSTRAINT IF EXISTS e2e45i_force_outbox_failure`)
		if err := repository.Delete(ctx, atomic.ID); err == nil {
			t.Fatal("échec Outbox attendu")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM products WHERE id=$1", atomic.ID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(atomicKey), 0)
		if _, err := pool.Exec(ctx, `ALTER TABLE file_deletion_outbox
            DROP CONSTRAINT e2e45i_force_outbox_failure`); err != nil {
			t.Fatal("suppression contrainte temporaire impossible")
		}
	})

	t.Run("replace and remove image transactions", func(t *testing.T) {
		item := createProduct(t, ctx, repository, fixture.params("E2E45I-IMAGE-TX", "Image Transactions", "0", true))
		firstKey := "products/e2e45i/first.jpg"
		updated, err := repository.ReplaceImage(ctx, item.ID, firstKey)
		if err != nil || updated.ImagePath == nil || *updated.ImagePath != firstKey {
			t.Fatal("ReplaceImage NULL vers clé incorrect")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(firstKey), 0)

		secondKey := "products/e2e45i/second.png"
		updated, err = repository.ReplaceImage(ctx, item.ID, secondKey)
		if err != nil || updated.ImagePath == nil || *updated.ImagePath != secondKey {
			t.Fatal("ReplaceImage ancienne vers nouvelle incorrect")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(firstKey), 1)
		if _, err = repository.ReplaceImage(ctx, item.ID, secondKey); err != nil {
			t.Fatal("ReplaceImage même clé refusé")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(secondKey), 0)

		if err = repository.RemoveImage(ctx, item.ID); err != nil {
			t.Fatal("RemoveImage custom refusé")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM products WHERE id=$1 AND image_path IS NULL", item.ID, 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(secondKey), 1)
		if err = repository.RemoveImage(ctx, item.ID); err != nil {
			t.Fatal("RemoveImage NULL non idempotent")
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(secondKey), 1)

		if _, err = repository.ReplaceImage(ctx, 9223372036854775807, "products/e2e45i/absent.jpg"); !errors.Is(err, products.ErrProductNotFound) {
			t.Fatal("ReplaceImage absent mal classé")
		}
		if err = repository.RemoveImage(ctx, 9223372036854775807); !errors.Is(err, products.ErrProductNotFound) {
			t.Fatal("RemoveImage absent mal classé")
		}

		atomic := createProduct(t, ctx, repository, fixture.params("E2E45I-IMAGE-ATOMIC", "Image Atomic", "0", true))
		oldKey := "products/e2e45i/atomic-old.jpg"
		if _, err = repository.ReplaceImage(ctx, atomic.ID, oldKey); err != nil {
			t.Fatal("préparation image atomique impossible")
		}
		if _, err = pool.Exec(ctx, `ALTER TABLE file_deletion_outbox
            ADD CONSTRAINT e2e45i_force_image_outbox_failure CHECK (storage_key <> 'products/e2e45i/atomic-old.jpg')`); err != nil {
			t.Fatal("contrainte image temporaire impossible")
		}
		defer pool.Exec(context.Background(), `ALTER TABLE file_deletion_outbox DROP CONSTRAINT IF EXISTS e2e45i_force_image_outbox_failure`)
		if _, err = repository.ReplaceImage(ctx, atomic.ID, "products/e2e45i/atomic-new.png"); err == nil {
			t.Fatal("échec Outbox image attendu")
		}
		var persisted string
		if err = pool.QueryRow(ctx, "SELECT image_path FROM products WHERE id=$1", atomic.ID).Scan(&persisted); err != nil || persisted != oldKey {
			t.Fatal("rollback ReplaceImage incorrect")
		}
		if _, err = pool.Exec(ctx, `ALTER TABLE file_deletion_outbox DROP CONSTRAINT e2e45i_force_image_outbox_failure`); err != nil {
			t.Fatal("suppression contrainte image temporaire impossible")
		}
	})

	t.Run("concurrent image replacements never enqueue winner", func(t *testing.T) {
		item := createProduct(t, ctx, repository, fixture.params("E2E45I-IMAGE-RACE", "Image Race", "0", true))
		keys := []string{"products/e2e45i/race-first.jpg", "products/e2e45i/race-second.png"}
		errorsChannel := make(chan error, len(keys))
		start := make(chan struct{})
		var ready sync.WaitGroup
		ready.Add(len(keys))
		for _, key := range keys {
			key := key
			go func() {
				ready.Done()
				<-start
				_, replaceErr := repository.ReplaceImage(ctx, item.ID, key)
				errorsChannel <- replaceErr
			}()
		}
		ready.Wait()
		close(start)
		for range keys {
			if err := <-errorsChannel; err != nil {
				t.Fatalf("remplacement concurrent refusé: %v", err)
			}
		}
		var winner string
		if err := pool.QueryRow(ctx, "SELECT image_path FROM products WHERE id=$1", item.ID).Scan(&winner); err != nil {
			t.Fatal(err)
		}
		loser := keys[0]
		if winner == keys[0] {
			loser = keys[1]
		} else if winner != keys[1] {
			t.Fatalf("clé gagnante inattendue: %q", winner)
		}
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(loser), 1)
		assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(winner), 0)
	})

	t.Run("admin list preserves operational projections and filters", func(t *testing.T) {
		missing := createProduct(t, ctx, repository, fixture.params("E2E45I-ADMIN-NULL", "Admin Éclair %_\\", "0", true))
		zero := createProduct(t, ctx, repository, fixture.params("E2E45I-ADMIN-ZERO", "Admin Zero", "0", false))
		if _, err := pool.Exec(ctx, "DELETE FROM stocks WHERE product_id=$1", missing.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, "UPDATE categories SET active=FALSE WHERE id=$1", fixture.categoryID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, "UPDATE subcategories SET active=FALSE WHERE id=$1", fixture.subcategoryID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO product_promotions(product_id,promotional_price_cents,active) VALUES($1,100,TRUE)`, missing.ID); err != nil {
			t.Fatal(err)
		}
		active := true
		result, err := repository.ListAdmin(ctx, products.AdminListInput{Search: `%_\`, Page: 1, Limit: 40, Active: &active, CategoryID: &fixture.categoryID, SubcategoryID: &fixture.subcategoryID}, time.Now())
		if err != nil || result.Total != 1 || len(result.Items) != 1 || result.Items[0].ID != missing.ID {
			t.Fatalf("intersection/recherche littérale incorrecte: result=%+v err=%v", result, err)
		}
		item := result.Items[0]
		if item.StockQuantity != nil || item.CategoryActive || item.SubcategoryActive || !item.Critical || item.TaxRate != "95.11" || item.PromotionStatus != "EFFECTIVE" {
			t.Fatalf("projection Admin incorrecte: %+v", item)
		}
		inactive := false
		result, err = repository.ListAdmin(ctx, products.AdminListInput{Page: 1, Limit: 40, Active: &inactive}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		foundZero := false
		for _, candidate := range result.Items {
			if candidate.ID == zero.ID {
				foundZero = candidate.StockQuantity != nil && (*candidate.StockQuantity == "0.000" || *candidate.StockQuantity == "0") && !candidate.Critical
			}
		}
		if !foundZero {
			t.Fatal("stock zéro distinct ou produit inactif absent")
		}
	})
}

type fixtureParents struct {
	categoryID, subcategoryID, otherSubcategoryID int64
	companyCategoryID, companySubcategoryID       int64
	taxCategoryID, inactiveTaxID, userID          int64
}

func (f fixtureParents) params(reference, name, initialStock string, active bool) products.CreateParams {
	return products.CreateParams{Reference: reference, Name: name, CategoryID: f.categoryID,
		SubcategoryID: f.subcategoryID, PriceCents: 450, Unit: "PIECE",
		TaxCategoryID: f.taxCategoryID, MinimumStock: "0", Active: active,
		InitialStock: initialStock, CreatedBy: &f.userID}
}

func createFixtureParents(t *testing.T, ctx context.Context, pool *pgxpool.Pool) fixtureParents {
	t.Helper()
	var f fixtureParents
	mustScan(t, pool.QueryRow(ctx, `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role)
        VALUES ('e2e45i@example.invalid','fictive','E2E45I','User','INDIVIDUAL','USER') RETURNING id`), &f.userID)
	mustScan(t, pool.QueryRow(ctx, "INSERT INTO categories(name) VALUES ($1) RETURNING id", fixturePrefix+" Category"), &f.categoryID)
	var otherCategoryID int64
	mustScan(t, pool.QueryRow(ctx, "INSERT INTO categories(name) VALUES ($1) RETURNING id", fixturePrefix+" Other Category"), &otherCategoryID)
	mustScan(t, pool.QueryRow(ctx, "INSERT INTO subcategories(category_id,name) VALUES ($1,$2) RETURNING id", f.categoryID, fixturePrefix+" Subcategory"), &f.subcategoryID)
	mustScan(t, pool.QueryRow(ctx, "INSERT INTO subcategories(category_id,name) VALUES ($1,$2) RETURNING id", otherCategoryID, fixturePrefix+" Other Subcategory"), &f.otherSubcategoryID)
	mustScan(t, pool.QueryRow(ctx, "INSERT INTO categories(name,customer_type) VALUES ($1,'COMPANY') RETURNING id", fixturePrefix+" Company Category"), &f.companyCategoryID)
	mustScan(t, pool.QueryRow(ctx, "INSERT INTO subcategories(category_id,name,customer_type) VALUES ($1,$2,'COMPANY') RETURNING id", f.companyCategoryID, fixturePrefix+" Company Subcategory"), &f.companySubcategoryID)
	mustScan(t, pool.QueryRow(ctx, "INSERT INTO tax_categories(name,rate,active) VALUES ($1,95.11,TRUE) RETURNING id", fixturePrefix+" Tax"), &f.taxCategoryID)
	mustScan(t, pool.QueryRow(ctx, "INSERT INTO tax_categories(name,rate,active) VALUES ($1,95.12,FALSE) RETURNING id", fixturePrefix+" Inactive Tax"), &f.inactiveTaxID)
	return f
}

func createProduct(t *testing.T, ctx context.Context, repository *products.Repository, params products.CreateParams) products.AdminProduct {
	t.Helper()
	product, err := repository.Create(ctx, params)
	if err != nil {
		t.Fatalf("Create %s: %v", params.Reference, err)
	}
	return product
}

func createHistoryParents(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID int64) (int64, int64) {
	t.Helper()
	var orderID, invoiceID int64
	mustScan(t, pool.QueryRow(ctx, `INSERT INTO orders
		 (order_number,customer_user_id,created_by_user_id,payment_mode,planned_delivery_date,
		 delivery_address,delivery_postal_code,delivery_locality,delivery_country,
		 idempotency_key,idempotency_request_hash,
		 total_ht_exact_cents,total_ht_cents,total_vat_cents,cash_rounding_cents,total_ttc_cents,total_ttc_rounding_policy,customer_type)
		VALUES ('FS-20990101-E2E45I',$1,$1,'INVOICE',CURRENT_DATE,'Test','0000','Test','Test',
		        'e2e45i-history',decode(repeat('00',32),'hex'),0,0,0,0,0,'CENT','INDIVIDUAL') RETURNING id`, userID), &orderID)
	mustScan(t, pool.QueryRow(ctx, `INSERT INTO invoices
        (invoice_number,order_id,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
		 cash_rounding_cents,total_ttc_rounding_policy,
		 seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,document_policy)
		VALUES ('INV-20990101-E2E45I',$1,'Test','Test','0000','Test','Test',
		        0,'CENT','Test Seller','Test','0000','Test','Test','seller@example.invalid','000','STANDARD_V1') RETURNING id`, orderID), &invoiceID)
	return orderID, invoiceID
}

type scanner interface{ Scan(...any) error }

func mustScan(t *testing.T, row scanner, destination ...any) {
	t.Helper()
	if err := row.Scan(destination...); err != nil {
		t.Fatal(err)
	}
}

type countArg struct {
	value   any
	present bool
}

func int64Arg(value any) countArg { return countArg{value: value, present: true} }
func noArg() countArg             { return countArg{} }

func assertCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, argument any, want int64) {
	t.Helper()
	var got int64
	var err error
	if arg, ok := argument.(countArg); ok {
		if arg.present {
			err = pool.QueryRow(ctx, sql, arg.value).Scan(&got)
		} else {
			err = pool.QueryRow(ctx, sql).Scan(&got)
		}
	} else {
		err = pool.QueryRow(ctx, sql, argument).Scan(&got)
	}
	if err != nil || got != want {
		t.Fatalf("count=%d want=%d err=%v", got, want, err)
	}
}

func assertNumeric(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, id int64, want string) {
	t.Helper()
	var equal bool
	if err := pool.QueryRow(ctx, "SELECT ("+sql+") = $2::numeric", id, want).Scan(&equal); err != nil || !equal {
		t.Fatalf("numeric mismatch err=%v", err)
	}
}

func cleanupFixtures(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	statements := []string{
		`ALTER TABLE file_deletion_outbox DROP CONSTRAINT IF EXISTS e2e45i_force_outbox_failure`,
		`ALTER TABLE file_deletion_outbox DROP CONSTRAINT IF EXISTS e2e45i_force_image_outbox_failure`,
		`DELETE FROM file_deletion_outbox WHERE storage_key LIKE 'products/e2e45i/%'`,
		`DELETE FROM stock_movements WHERE product_reference LIKE 'E2E45I-%'`,
		`DELETE FROM invoices WHERE invoice_number='INV-20990101-E2E45I'`,
		`DELETE FROM orders WHERE order_number='FS-20990101-E2E45I'`,
		`DELETE FROM products WHERE reference LIKE 'E2E45I-%' OR tax_category_id IN (SELECT id FROM tax_categories WHERE name LIKE 'E2E45I%')`,
		`DELETE FROM subcategories WHERE name LIKE 'E2E45I%'`,
		`DELETE FROM categories WHERE name LIKE 'E2E45I%'`,
		`DELETE FROM tax_categories WHERE name LIKE 'E2E45I%'`,
		`DELETE FROM users WHERE email='e2e45i@example.invalid'`,
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("cleanup fixtures: %v", err)
		}
	}
}
