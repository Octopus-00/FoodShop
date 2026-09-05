// Package storage contient le stockage local minimal des images validées.
package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ImageStore sépare l'orchestration métier du filesystem concret.
type ImageStore interface {
	Save(context.Context, int64, string, io.Reader) (string, error)
	Open(context.Context, string) (OpenedImage, error)
	Remove(context.Context, string) error
}

type ReadSeekCloser interface {
	io.Reader
	io.Seeker
	io.Closer
}

// OpenedImage transporte la ressource et sa taille, jamais son chemin local.
type OpenedImage struct {
	Content ReadSeekCloser
	Size    int64
}

// LocalImageStore résout uniquement des clés portables sous une racine privée.
// Cette racine doit être contrôlée par l'application et ne doit pas contenir de
// symlink hostile créé par un utilisateur non fiable : filepath.Rel ne protège
// pas à lui seul contre une substitution de lien symbolique.
type LocalImageStore struct{ root string }

func NewLocalImageStore(storageRoot string) (*LocalImageStore, error) {
	if strings.TrimSpace(storageRoot) == "" {
		return nil, errors.New("storage root is required")
	}
	root, err := filepath.Abs(filepath.Clean(storageRoot))
	if err != nil {
		return nil, errors.New("resolve storage root")
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, errors.New("create storage root")
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, errors.New("storage root is not a directory")
	}
	return &LocalImageStore{root: root}, nil
}

// Save ignore tout nom client. Une clé aléatoire est écrite dans un temporaire
// du répertoire final, puis Rename la rend visible en une seule opération.
func (s *LocalImageStore) Save(ctx context.Context, productID int64, extension string, source io.Reader) (string, error) {
	if productID <= 0 || source == nil {
		return "", errors.New("invalid image save input")
	}
	if extension != ".jpg" && extension != ".png" {
		return "", errors.New("unsupported image extension")
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", errors.New("generate image key")
	}
	key := fmt.Sprintf("products/%d/%s%s", productID, hex.EncodeToString(random), extension)
	destination, err := s.resolve(key)
	if err != nil {
		return "", err
	}
	directory := filepath.Dir(destination)
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return "", errors.New("create image directory")
	}
	temporary, err := os.CreateTemp(directory, ".upload-*")
	if err != nil {
		return "", errors.New("create temporary image")
	}
	temporaryName := temporary.Name()
	committed := false
	defer func() {
		_ = temporary.Close()
		if !committed {
			_ = os.Remove(temporaryName)
		}
	}()
	if _, err := io.Copy(temporary, contextReader{ctx: ctx, source: source}); err != nil {
		return "", errors.New("write image")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := temporary.Sync(); err != nil {
		return "", errors.New("sync image")
	}
	if err := temporary.Close(); err != nil {
		return "", errors.New("close image")
	}
	if err := os.Rename(temporaryName, destination); err != nil {
		return "", errors.New("publish image")
	}
	committed = true
	return key, nil
}

// Remove est idempotent : un fichier déjà absent représente l'état souhaité.
func (s *LocalImageStore) Remove(ctx context.Context, storageKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := s.resolve(storageKey)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("remove image")
	}
	return nil
}

// Open réutilise exactement la résolution sûre de Save et Remove. Le fichier
// est ouvert avant tout header HTTP ; l'appelant devient responsable de Close.
func (s *LocalImageStore) Open(ctx context.Context, storageKey string) (OpenedImage, error) {
	if err := ctx.Err(); err != nil {
		return OpenedImage{}, err
	}
	path, err := s.resolve(storageKey)
	if err != nil {
		return OpenedImage{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return OpenedImage{}, errors.New("open image")
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return OpenedImage{}, errors.New("inspect image")
	}
	return OpenedImage{Content: file, Size: info.Size()}, nil
}

// resolve refuse les formes ambiguës avant toute conversion vers les séparateurs
// locaux, puis vérifie encore la relation entre racine et destination.
func (s *LocalImageStore) resolve(storageKey string) (string, error) {
	if storageKey == "" || strings.Contains(storageKey, `\`) || strings.Contains(storageKey, ":") ||
		strings.ContainsRune(storageKey, '\x00') || strings.HasPrefix(storageKey, "/") || filepath.IsAbs(storageKey) {
		return "", errors.New("invalid storage key")
	}
	segments := strings.Split(storageKey, "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", errors.New("invalid storage key")
		}
	}
	destination := filepath.Join(s.root, filepath.FromSlash(storageKey))
	relative, err := filepath.Rel(s.root, destination)
	if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("storage key escapes root")
	}
	return destination, nil
}

type contextReader struct {
	ctx    context.Context
	source io.Reader
}

func (r contextReader) Read(destination []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.source.Read(destination)
}
