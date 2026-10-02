// Package storage contient le stockage local minimal des images validées.
package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	MaxImageBytes  = 5 * 1024 * 1024
	MaxImageWidth  = 4096
	MaxImageHeight = 4096
	MaxImagePixels = 16_000_000
)

var ErrImageNotFound = errors.New("image not found")

// ImageStore sépare l'orchestration métier du filesystem concret.
type ImageStore interface {
	Save(context.Context, int64, string, io.Reader) (string, error)
	Open(context.Context, string) (OpenedImage, error)
	Remove(context.Context, string) error
}

// ProductImageFamilyStore ajoute les primitives déterministes nécessaires aux
// dérivés d'une image Product sans élargir le contrat ImageStore historique.
type ProductImageFamilyStore interface {
	ImageStore
	SaveProductThumbnail(context.Context, string, io.Reader) (string, error)
	OpenProductThumbnail(context.Context, string) (OpenedImage, error)
	RemoveProductThumbnail(context.Context, string) error
	RemoveProductImageFamily(context.Context, string) error
}

var _ ProductImageFamilyStore = (*LocalImageStore)(nil)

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

// ValidateImage décode réellement PNG/JPEG et borne dimensions et pixels. Le
// nom et le type MIME envoyés par le navigateur ne participent pas à la décision.
func ValidateImage(data []byte) (string, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return "", errors.New("image must be a valid JPEG or PNG")
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > MaxImageWidth ||
		config.Height > MaxImageHeight || config.Width > MaxImagePixels/config.Height {
		return "", errors.New("image dimensions exceed limits")
	}
	_, decodedFormat, err := image.Decode(bytes.NewReader(data))
	if err != nil || decodedFormat != format {
		return "", errors.New("image must be a complete JPEG or PNG")
	}
	if format == "jpeg" {
		return ".jpg", nil
	}
	return ".png", nil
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
	return s.saveAsset(ctx, fmt.Sprintf("products/%d", productID), extension, source)
}

// SaveAsset partage l'écriture atomique avec les logos vendeur. Namespace est
// un segment contrôlé par le serveur, jamais un nom de fichier fourni par HTTP.
func (s *LocalImageStore) SaveAsset(ctx context.Context, namespace, extension string, source io.Reader) (string, error) {
	if namespace == "" || strings.ContainsAny(namespace, `/\\:`) || namespace == "." || namespace == ".." || source == nil {
		return "", errors.New("invalid image asset input")
	}
	return s.saveAsset(ctx, namespace, extension, source)
}

func (s *LocalImageStore) saveAsset(ctx context.Context, directoryKey, extension string, source io.Reader) (string, error) {
	if extension != ".jpg" && extension != ".png" {
		return "", errors.New("unsupported image extension")
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", errors.New("generate image key")
	}
	key := fmt.Sprintf("%s/%s%s", directoryKey, hex.EncodeToString(random), extension)
	if err := s.writeAtomically(ctx, key, source); err != nil {
		return "", err
	}
	return key, nil
}

// ProductThumbnailKey dérive la variante 320 d'une clé originale canonique.
// La variante conserve Product et token de révision, sans extension de format.
func ProductThumbnailKey(originalKey string) (string, error) {
	productID, token, err := parseProductOriginalKey(originalKey)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("products/%d/%s.thumb-320", productID, token), nil
}

// SaveProductThumbnail remplace atomiquement la variante déterministe. Une
// publication répétée est donc idempotente : après succès, le fichier contient
// entièrement la dernière version ; après échec, l'ancienne reste intacte.
func (s *LocalImageStore) SaveProductThumbnail(ctx context.Context, originalKey string, source io.Reader) (string, error) {
	if source == nil {
		return "", errors.New("invalid product thumbnail input")
	}
	key, err := ProductThumbnailKey(originalKey)
	if err != nil {
		return "", err
	}
	if err := s.writeAtomically(ctx, key, source); err != nil {
		return "", err
	}
	return key, nil
}

// OpenProductThumbnail ouvre uniquement la variante dérivée de l'original.
func (s *LocalImageStore) OpenProductThumbnail(ctx context.Context, originalKey string) (OpenedImage, error) {
	key, err := ProductThumbnailKey(originalKey)
	if err != nil {
		return OpenedImage{}, err
	}
	return s.Open(ctx, key)
}

// RemoveProductThumbnail supprime la variante dérivée de façon idempotente.
func (s *LocalImageStore) RemoveProductThumbnail(ctx context.Context, originalKey string) error {
	key, err := ProductThumbnailKey(originalKey)
	if err != nil {
		return err
	}
	return s.Remove(ctx, key)
}

// RemoveProductImageFamily supprime seulement l'original indiqué et sa variante
// de même Product et révision. Les deux suppressions restent tentées afin de
// permettre la compensation d'un état partiel.
func (s *LocalImageStore) RemoveProductImageFamily(ctx context.Context, originalKey string) error {
	key, err := ProductThumbnailKey(originalKey)
	if err != nil {
		return err
	}
	return errors.Join(s.Remove(ctx, originalKey), s.Remove(ctx, key))
}

func (s *LocalImageStore) writeAtomically(ctx context.Context, key string, source io.Reader) error {
	if source == nil {
		return errors.New("invalid image source")
	}
	destination, err := s.resolve(key)
	if err != nil {
		return err
	}
	directory := filepath.Dir(destination)
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return errors.New("create image directory")
	}
	temporary, err := os.CreateTemp(directory, ".upload-*")
	if err != nil {
		return errors.New("create temporary image")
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
		return errors.New("write image")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return errors.New("sync image")
	}
	if err := temporary.Close(); err != nil {
		return errors.New("close image")
	}
	if err := os.Rename(temporaryName, destination); err != nil {
		return errors.New("publish image")
	}
	committed = true
	return nil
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
		if errors.Is(err, os.ErrNotExist) {
			return OpenedImage{}, ErrImageNotFound
		}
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

func parseProductOriginalKey(key string) (int64, string, error) {
	if key == "" || strings.Contains(key, `\`) || strings.ContainsRune(key, '\x00') {
		return 0, "", errors.New("invalid product image key")
	}
	segments := strings.Split(key, "/")
	if len(segments) != 3 || segments[0] != "products" {
		return 0, "", errors.New("invalid product image key")
	}
	productID, err := strconv.ParseInt(segments[1], 10, 64)
	if err != nil || productID <= 0 || segments[1] != strconv.FormatInt(productID, 10) {
		return 0, "", errors.New("invalid product image key")
	}
	name := segments[2]
	extension := filepath.Ext(name)
	if extension != ".jpg" && extension != ".png" {
		return 0, "", errors.New("invalid product image key")
	}
	name = strings.TrimSuffix(name, extension)
	if len(name) != 32 {
		return 0, "", errors.New("invalid product image key")
	}
	decoded, err := hex.DecodeString(name)
	if err != nil || hex.EncodeToString(decoded) != name {
		return 0, "", errors.New("invalid product image key")
	}
	return productID, name, nil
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
