package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// OpenedDocument transporte un document privé sans exposer son chemin local.
type OpenedDocument struct {
	Content ReadSeekCloser
	Size    int64
}

// DocumentStore conserve les PDF officiels sous des clés opaques contrôlées
// par le serveur. Delete sert uniquement au nettoyage d'un fichier non retenu.
type DocumentStore interface {
	Save(context.Context, io.Reader) (string, error)
	Open(context.Context, string) (OpenedDocument, error)
	Delete(context.Context, string) error
}

type LocalDocumentStore struct{ root string }

func NewLocalDocumentStore(storageRoot string) (*LocalDocumentStore, error) {
	if strings.TrimSpace(storageRoot) == "" {
		return nil, errors.New("storage root is required")
	}
	root, err := filepath.Abs(filepath.Clean(storageRoot))
	if err != nil {
		return nil, errors.New("resolve storage root")
	}
	if err = os.MkdirAll(root, 0o750); err != nil {
		return nil, errors.New("create storage root")
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, errors.New("storage root is not a directory")
	}
	return &LocalDocumentStore{root: root}, nil
}

func (store *LocalDocumentStore) Save(ctx context.Context, source io.Reader) (string, error) {
	// La valeur retournée est une clé portable à persister, jamais le PDF ni son
	// chemin absolu. Le temporaire et Rename évitent de publier un fichier partiel.
	if source == nil {
		return "", errors.New("document source is required")
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", errors.New("generate document key")
	}
	key := "invoices/" + hex.EncodeToString(random) + ".pdf"
	destination, err := store.resolve(key)
	if err != nil {
		return "", err
	}
	directory := filepath.Dir(destination)
	if err = os.MkdirAll(directory, 0o750); err != nil {
		return "", errors.New("create document directory")
	}
	temporary, err := os.CreateTemp(directory, ".document-*")
	if err != nil {
		return "", errors.New("create temporary document")
	}
	temporaryName := temporary.Name()
	committed := false
	defer func() {
		_ = temporary.Close()
		if !committed {
			_ = os.Remove(temporaryName)
		}
	}()
	if _, err = io.Copy(temporary, contextReader{ctx: ctx, source: source}); err != nil {
		return "", errors.New("write document")
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = temporary.Sync(); err != nil {
		return "", errors.New("sync document")
	}
	if err = temporary.Close(); err != nil {
		return "", errors.New("close document")
	}
	if err = os.Rename(temporaryName, destination); err != nil {
		return "", errors.New("publish document")
	}
	committed = true
	return key, nil
}

func (store *LocalDocumentStore) Open(ctx context.Context, key string) (OpenedDocument, error) {
	if err := ctx.Err(); err != nil {
		return OpenedDocument{}, err
	}
	path, err := store.resolve(key)
	if err != nil {
		return OpenedDocument{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return OpenedDocument{}, errors.New("open document")
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return OpenedDocument{}, errors.New("inspect document")
	}
	return OpenedDocument{Content: file, Size: info.Size()}, nil
}

func (store *LocalDocumentStore) Delete(ctx context.Context, key string) error {
	// Delete sert à compenser immédiatement un document qui n'a pas été retenu.
	// Les images déjà référencées utilisent, elles, l'Outbox durable dédiée.
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := store.resolve(key)
	if err != nil {
		return err
	}
	if err = os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("delete document")
	}
	return nil
}

func (store *LocalDocumentStore) resolve(key string) (string, error) {
	if !strings.HasPrefix(key, "invoices/") || !strings.HasSuffix(key, ".pdf") || strings.Contains(key, `\`) ||
		strings.Contains(key, ":") || strings.ContainsRune(key, '\x00') || filepath.IsAbs(key) {
		return "", errors.New("invalid document key")
	}
	segments := strings.Split(key, "/")
	if len(segments) != 2 || segments[0] != "invoices" || segments[1] == "" || segments[1] == "." || segments[1] == ".." {
		return "", errors.New("invalid document key")
	}
	destination := filepath.Join(store.root, filepath.FromSlash(key))
	relative, err := filepath.Rel(store.root, destination)
	if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("document key escapes root")
	}
	return destination, nil
}
