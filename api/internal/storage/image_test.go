package storage

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateImageAcceptsPNGAndJPEGAndRejectsInvalidContent(t *testing.T) {
	imageValue := image.NewRGBA(image.Rect(0, 0, 2, 2))
	imageValue.Set(0, 0, color.White)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, imageValue); err != nil {
		t.Fatal(err)
	}
	if extension, err := ValidateImage(pngData.Bytes()); err != nil || extension != ".png" {
		t.Fatalf("PNG refusé: %q %v", extension, err)
	}
	var jpegData bytes.Buffer
	if err := jpeg.Encode(&jpegData, imageValue, nil); err != nil {
		t.Fatal(err)
	}
	if extension, err := ValidateImage(jpegData.Bytes()); err != nil || extension != ".jpg" {
		t.Fatalf("JPEG refusé: %q %v", extension, err)
	}
	if _, err := ValidateImage([]byte("not an image")); err == nil {
		t.Fatal("contenu arbitraire accepté")
	}
}

func TestLocalImageStoreSaveAndRemove(t *testing.T) {
	root := t.TempDir()
	store, err := NewLocalImageStore(root)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("already-validated-image-bytes")
	first, err := store.Save(context.Background(), 42, ".jpg", bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Save(context.Background(), 42, ".jpg", bytes.NewReader(content))
	if err != nil || first == second || !strings.HasPrefix(first, "products/42/") || !strings.HasSuffix(first, ".jpg") {
		t.Fatal("clé Save incorrecte")
	}
	path, err := store.resolve(first)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatal("contenu Save incorrect")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".upload-") {
			t.Fatal("temporaire restant")
		}
	}
	opened, err := store.Open(context.Background(), first)
	if err != nil || opened.Size != int64(len(content)) {
		t.Fatal("Open incorrect")
	}
	read, err := io.ReadAll(opened.Content)
	if err != nil || !bytes.Equal(read, content) || opened.Content.Close() != nil {
		t.Fatal("contenu ou Close Open incorrect")
	}
	if err := store.Remove(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(context.Background(), first); err != nil {
		t.Fatal("Remove absent non idempotent")
	}
}

func TestLocalImageStoreOpenErrors(t *testing.T) {
	store, err := NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(context.Background(), "products/1/absent.jpg"); err == nil {
		t.Fatal("fichier absent accepté")
	}
	if _, err := store.Open(context.Background(), "../outside"); err == nil {
		t.Fatal("traversal Open accepté")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.Open(ctx, "products/1/absent.jpg"); err == nil {
		t.Fatal("contexte Open annulé ignoré")
	}
}

func TestLocalImageStoreRejectsInputsAndTraversal(t *testing.T) {
	store, err := NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{0, -1} {
		if _, err := store.Save(context.Background(), id, ".jpg", strings.NewReader("x")); err == nil {
			t.Fatal("id invalide accepté")
		}
	}
	for _, extension := range []string{"jpg", ".gif", "../x", ".jpg/x"} {
		if _, err := store.Save(context.Background(), 1, extension, strings.NewReader("x")); err == nil {
			t.Fatal("extension invalide acceptée")
		}
	}
	for _, key := range []string{"", "/tmp/x", "C:/tmp/x", `products\1\x.jpg`, "products//x.jpg", "./x", "../x", "products/./x", "products/../x", "products/1/x\x00.jpg"} {
		if err := store.Remove(context.Background(), key); err == nil {
			t.Fatalf("clé dangereuse acceptée: %q", key)
		}
	}
}

func TestLocalImageStoreContextCancellation(t *testing.T) {
	store, err := NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.Save(ctx, 1, ".png", strings.NewReader(strings.Repeat("x", 1024))); err == nil {
		t.Fatal("contexte annulé ignoré")
	}
	matches, err := filepath.Glob(filepath.Join(store.root, "products", "1", ".upload-*"))
	if err != nil || len(matches) != 0 {
		t.Fatal("temporaire après annulation")
	}
}

func TestNewLocalImageStoreValidation(t *testing.T) {
	if _, err := NewLocalImageStore(" "); err == nil {
		t.Fatal("racine vide acceptée")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewLocalImageStore(file); err == nil {
		t.Fatal("fichier accepté comme racine")
	}
}

func TestLocalImageStoreSaveAssetUsesControlledNamespace(t *testing.T) {
	store, err := NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := store.SaveAsset(context.Background(), "seller", ".png", strings.NewReader("validated"))
	if err != nil || !strings.HasPrefix(key, "seller/") || !strings.HasSuffix(key, ".png") {
		t.Fatalf("clé asset incorrecte: %q %v", key, err)
	}
	for _, namespace := range []string{"", "../seller", "seller/logo", `seller\logo`} {
		if _, err := store.SaveAsset(context.Background(), namespace, ".png", strings.NewReader("x")); err == nil {
			t.Fatalf("namespace dangereux accepté: %q", namespace)
		}
	}
}
