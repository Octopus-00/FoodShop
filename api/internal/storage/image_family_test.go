package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	productTokenA = "0123456789abcdef0123456789abcdef"
	productTokenB = "fedcba9876543210fedcba9876543210"
)

func TestProductThumbnailKey(t *testing.T) {
	for _, test := range []struct {
		original string
		want     string
	}{
		{"products/42/" + productTokenA + ".png", "products/42/" + productTokenA + ".thumb-320"},
		{"products/7/" + productTokenB + ".jpg", "products/7/" + productTokenB + ".thumb-320"},
	} {
		got, err := ProductThumbnailKey(test.original)
		if err != nil || got != test.want {
			t.Fatalf("ProductThumbnailKey(%q) = %q, %v", test.original, got, err)
		}
	}
}

func TestProductThumbnailKeyRejectsInvalidKeys(t *testing.T) {
	for _, key := range []string{
		"", "/products/1/" + productTokenA + ".png", "../products/1/" + productTokenA + ".png",
		"products/1/../" + productTokenA + ".png", `products\1\` + productTokenA + ".png",
		"assets/1/" + productTokenA + ".png", "products/0/" + productTokenA + ".png",
		"products/-1/" + productTokenA + ".png", "products/01/" + productTokenA + ".png",
		"products/x/" + productTokenA + ".png", "products/1/", "products/1/name.png",
		"products/1/" + productTokenA + ".jpeg", "products/1/" + strings.ToUpper(productTokenA) + ".png",
		"products/1/" + productTokenA + ".thumb-320", "products/1/" + productTokenA + ".thumb-320.png",
		"products/1/" + productTokenA + ".thumb-320.thumb-320", "products//" + productTokenA + ".png",
		"products/1//" + productTokenA + ".png", "products/1/" + productTokenA + ".png/extra",
	} {
		if _, err := ProductThumbnailKey(key); err == nil {
			t.Fatalf("invalid key accepted: %q", key)
		}
	}
}

func TestLocalImageStoreProductThumbnailWriteOpenReplaceAndRemove(t *testing.T) {
	store := newImageFamilyStore(t)
	original := "products/42/" + productTokenA + ".png"
	first := []byte("thumbnail-png-bytes")
	key, err := store.SaveProductThumbnail(context.Background(), original, bytes.NewReader(first))
	if err != nil || key != "products/42/"+productTokenA+".thumb-320" {
		t.Fatalf("SaveProductThumbnail = %q, %v", key, err)
	}
	path, err := store.resolve(key)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("thumbnail mode = %v, %v", info, err)
	}
	assertOpenedContent(t, store, original, first)

	second := []byte("replacement-jpeg-bytes-with-a-different-length")
	if _, err := store.SaveProductThumbnail(context.Background(), original, bytes.NewReader(second)); err != nil {
		t.Fatal(err)
	}
	assertOpenedContent(t, store, original, second)
	assertNoUploadTemporary(t, filepath.Dir(path))

	if err := store.RemoveProductThumbnail(context.Background(), original); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveProductThumbnail(context.Background(), original); err != nil {
		t.Fatal("thumbnail removal is not idempotent")
	}
}

func TestLocalImageStoreProductThumbnailWriteFailureKeepsExistingFile(t *testing.T) {
	store := newImageFamilyStore(t)
	original := "products/42/" + productTokenA + ".jpg"
	before := []byte("complete-existing-thumbnail")
	key, err := store.SaveProductThumbnail(context.Background(), original, bytes.NewReader(before))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveProductThumbnail(context.Background(), original, &failingImageReader{}); err == nil {
		t.Fatal("write failure accepted")
	}
	assertOpenedContent(t, store, original, before)
	path, _ := store.resolve(key)
	assertNoUploadTemporary(t, filepath.Dir(path))
}

func TestLocalImageStoreProductThumbnailRenameFailureLeavesNoTemporary(t *testing.T) {
	store := newImageFamilyStore(t)
	original := "products/42/" + productTokenA + ".png"
	key, _ := ProductThumbnailKey(original)
	destination, _ := store.resolve(key)
	if err := os.MkdirAll(destination, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveProductThumbnail(context.Background(), original, strings.NewReader("thumbnail")); err == nil {
		t.Fatal("rename failure accepted")
	}
	assertNoUploadTemporary(t, filepath.Dir(destination))
}

func TestLocalImageStoreRemoveProductImageFamilyHandlesPartialStates(t *testing.T) {
	t.Run("original_without_thumbnail", func(t *testing.T) {
		store := newImageFamilyStore(t)
		original := saveOriginal(t, store, 42, ".png", []byte("original"))
		if err := store.RemoveProductImageFamily(context.Background(), original); err != nil {
			t.Fatal(err)
		}
		assertFamilyAbsent(t, store, original)
	})
	t.Run("thumbnail_without_original", func(t *testing.T) {
		store := newImageFamilyStore(t)
		original := "products/42/" + productTokenA + ".jpg"
		if _, err := store.SaveProductThumbnail(context.Background(), original, strings.NewReader("thumbnail")); err != nil {
			t.Fatal(err)
		}
		if err := store.RemoveProductImageFamily(context.Background(), original); err != nil {
			t.Fatal(err)
		}
		assertFamilyAbsent(t, store, original)
		if err := store.RemoveProductImageFamily(context.Background(), original); err != nil {
			t.Fatal("family removal is not idempotent")
		}
	})
}

func TestLocalImageStoreRemoveProductImageFamilyDoesNotCrossRevisionsOrProducts(t *testing.T) {
	store := newImageFamilyStore(t)
	families := []string{
		"products/42/" + productTokenA + ".png",
		"products/42/" + productTokenB + ".jpg",
		"products/43/" + productTokenA + ".png",
	}
	for _, original := range families {
		path, _ := store.resolve(original)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("original:"+original), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.SaveProductThumbnail(context.Background(), original, strings.NewReader("thumbnail:"+original)); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.RemoveProductImageFamily(context.Background(), families[0]); err != nil {
		t.Fatal(err)
	}
	assertFamilyAbsent(t, store, families[0])
	for _, original := range families[1:] {
		assertFamilyPresent(t, store, original)
	}
}

func TestLocalImageStoreConcurrentProductThumbnailPublicationIsAtomic(t *testing.T) {
	store := newImageFamilyStore(t)
	original := "products/42/" + productTokenA + ".png"
	contents := [][]byte{
		bytes.Repeat([]byte("first-complete-content-"), 4096),
		bytes.Repeat([]byte("second-complete-content-"), 4096),
	}
	start := make(chan struct{})
	errorsChannel := make(chan error, len(contents))
	var wait sync.WaitGroup
	for _, content := range contents {
		content := content
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, err := store.SaveProductThumbnail(context.Background(), original, bytes.NewReader(content))
			errorsChannel <- err
		}()
	}
	close(start)
	wait.Wait()
	close(errorsChannel)
	for err := range errorsChannel {
		if err != nil {
			t.Fatal(err)
		}
	}
	opened, err := store.OpenProductThumbnail(context.Background(), original)
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := io.ReadAll(opened.Content)
	closeErr := opened.Content.Close()
	if readErr != nil || closeErr != nil || (!bytes.Equal(got, contents[0]) && !bytes.Equal(got, contents[1])) {
		t.Fatal("concurrent publication produced mixed or invalid content")
	}
	key, _ := ProductThumbnailKey(original)
	path, _ := store.resolve(key)
	assertNoUploadTemporary(t, filepath.Dir(path))
}

func TestLocalImageStoreProductThumbnailRejectsInvalidInput(t *testing.T) {
	store := newImageFamilyStore(t)
	valid := "products/42/" + productTokenA + ".png"
	if _, err := store.SaveProductThumbnail(context.Background(), valid, nil); err == nil {
		t.Fatal("nil source accepted")
	}
	if _, err := store.SaveProductThumbnail(context.Background(), "../outside.png", strings.NewReader("x")); err == nil {
		t.Fatal("invalid original accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.SaveProductThumbnail(ctx, valid, strings.NewReader("x")); err == nil {
		t.Fatal("cancelled context ignored")
	}
}

func TestLocalImageStoreDistinguishesMissingImageFromOtherOpenErrors(t *testing.T) {
	store := newImageFamilyStore(t)
	original := "products/42/" + productTokenA + ".png"
	if _, err := store.OpenProductThumbnail(context.Background(), original); !errors.Is(err, ErrImageNotFound) {
		t.Fatalf("missing thumbnail error=%v", err)
	}
	if _, err := store.Open(context.Background(), "../invalid"); err == nil || errors.Is(err, ErrImageNotFound) {
		t.Fatalf("invalid key was confused with absence: %v", err)
	}
}

type failingImageReader struct{ read bool }

func (reader *failingImageReader) Read(destination []byte) (int, error) {
	if reader.read {
		return 0, errors.New("fixture write failure")
	}
	reader.read = true
	return copy(destination, "partial"), nil
}

func newImageFamilyStore(t *testing.T) *LocalImageStore {
	t.Helper()
	store, err := NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func saveOriginal(t *testing.T, store *LocalImageStore, productID int64, extension string, content []byte) string {
	t.Helper()
	key, err := store.Save(context.Background(), productID, extension, bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func assertOpenedContent(t *testing.T, store *LocalImageStore, original string, want []byte) {
	t.Helper()
	opened, err := store.OpenProductThumbnail(context.Background(), original)
	if err != nil || opened.Size != int64(len(want)) {
		t.Fatalf("OpenProductThumbnail: size=%d err=%v", opened.Size, err)
	}
	got, readErr := io.ReadAll(opened.Content)
	closeErr := opened.Content.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(got, want) {
		t.Fatal("thumbnail content differs")
	}
}

func assertNoUploadTemporary(t *testing.T, directory string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(directory, ".upload-*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("temporary files remain: %v, %v", matches, err)
	}
}

func assertFamilyAbsent(t *testing.T, store *LocalImageStore, original string) {
	t.Helper()
	thumbnail, _ := ProductThumbnailKey(original)
	for _, key := range []string{original, thumbnail} {
		path, _ := store.resolve(key)
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("family member still exists: %s (%v)", key, err)
		}
	}
}

func assertFamilyPresent(t *testing.T, store *LocalImageStore, original string) {
	t.Helper()
	thumbnail, _ := ProductThumbnailKey(original)
	for _, key := range []string{original, thumbnail} {
		path, _ := store.resolve(key)
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			t.Fatalf("family member missing: %s (%v)", key, err)
		}
	}
}
