package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestLocalDocumentStoreSaveOpenDelete(t *testing.T) {
	store, err := NewLocalDocumentStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := store.Save(context.Background(), strings.NewReader("%PDF fixture"))
	if err != nil || !strings.HasPrefix(key, "invoices/") || !strings.HasSuffix(key, ".pdf") {
		t.Fatalf("save key=%q err=%v", key, err)
	}
	opened, err := store.Open(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(opened.Content)
	_ = opened.Content.Close()
	if err != nil || string(data) != "%PDF fixture" {
		t.Fatalf("open data=%q err=%v", data, err)
	}
	if err = store.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open(context.Background(), key); err == nil {
		t.Fatal("document supprimé encore ouvrable")
	}
}

func TestLocalDocumentStoreRejectsUnsafeKeys(t *testing.T) {
	store, err := NewLocalDocumentStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../invoice.pdf", "/tmp/invoice.pdf", `invoices\bad.pdf`, "invoices//bad.pdf", "invoices/../bad.pdf", "invoices/a.png", "invoices/a.pdf/extra.pdf"} {
		if _, err = store.Open(context.Background(), key); err == nil {
			t.Fatalf("clé dangereuse acceptée: %q", key)
		}
	}
}
