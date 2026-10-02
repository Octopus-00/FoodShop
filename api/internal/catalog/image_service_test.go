package catalog

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"strings"
	"testing"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/storage"
)

type imagePathFinderDouble struct {
	path  *string
	err   error
	ctx   context.Context
	id    int64
	calls int
}

func (f *imagePathFinderDouble) FindVisibleProductImagePath(ctx context.Context, _ catalogaudience.Audience, id int64) (*string, error) {
	f.ctx, f.id, f.calls = ctx, id, f.calls+1
	return f.path, f.err
}

type catalogReadSeekCloser struct{ *bytes.Reader }

func (catalogReadSeekCloser) Close() error { return nil }

type catalogImageStoreDouble struct {
	opened                storage.OpenedImage
	err                   error
	thumbnailOpened       storage.OpenedImage
	thumbnailErr          error
	ctx                   context.Context
	key                   string
	calls, thumbnailCalls int
	unexpectedMutation    bool
}

func (s *catalogImageStoreDouble) Save(context.Context, int64, string, io.Reader) (string, error) {
	s.unexpectedMutation = true
	return "", errors.New("unexpected save")
}
func (s *catalogImageStoreDouble) Remove(context.Context, string) error {
	s.unexpectedMutation = true
	return errors.New("unexpected remove")
}
func (s *catalogImageStoreDouble) Open(ctx context.Context, key string) (storage.OpenedImage, error) {
	s.ctx, s.key, s.calls = ctx, key, s.calls+1
	return s.opened, s.err
}
func (s *catalogImageStoreDouble) SaveProductThumbnail(context.Context, string, io.Reader) (string, error) {
	s.unexpectedMutation = true
	return "", errors.New("unexpected thumbnail save")
}
func (s *catalogImageStoreDouble) OpenProductThumbnail(ctx context.Context, key string) (storage.OpenedImage, error) {
	s.ctx, s.key, s.thumbnailCalls = ctx, key, s.thumbnailCalls+1
	return s.thumbnailOpened, s.thumbnailErr
}
func (s *catalogImageStoreDouble) RemoveProductThumbnail(context.Context, string) error {
	s.unexpectedMutation = true
	return errors.New("unexpected thumbnail remove")
}
func (s *catalogImageStoreDouble) RemoveProductImageFamily(context.Context, string) error {
	s.unexpectedMutation = true
	return errors.New("unexpected family remove")
}

func TestCatalogImageServiceDefaultAndCustom(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "value")
	finder := &imagePathFinderDouble{}
	store := &catalogImageStoreDouble{}
	image, err := NewImageService(finder, store).GetImage(ctx, catalogaudience.Individual, 7)
	if err != nil || image.ContentType != "image/png" || image.Size <= 0 || image.ETag == "" || finder.ctx != ctx || finder.id != 7 || store.calls != 0 {
		t.Fatalf("default image=%+v error=%v", image, err)
	}
	_ = image.Close()

	path := "products/7/custom.png"
	content := []byte("\x89PNG\r\n\x1a\ncustom")
	finder.path = &path
	store.opened = storage.OpenedImage{Content: catalogReadSeekCloser{bytes.NewReader(content)}, Size: int64(len(content))}
	image, err = NewImageService(finder, store).GetImage(ctx, catalogaudience.Individual, 7)
	if err != nil || image.ContentType != "image/png" || image.Size != int64(len(content)) || image.ETag == "" || store.calls != 1 || store.ctx != ctx || store.key != path {
		t.Fatalf("custom image=%+v error=%v", image, err)
	}
	read, readErr := io.ReadAll(image.Content)
	if readErr != nil || !bytes.Equal(read, content) || image.Close() != nil {
		t.Fatal("custom content incorrect")
	}
}

func TestCatalogImageServiceThumbnailFormatsETagAndNoMutation(t *testing.T) {
	path := "products/7/0123456789abcdef0123456789abcdef.png"
	for _, test := range []struct {
		name, contentType string
		content           []byte
	}{
		{"jpeg", "image/jpeg", []byte("\xff\xd8\xff\xdbthumbnail")},
		{"png alpha", "image/png", []byte("\x89PNG\r\n\x1a\nthumbnail")},
	} {
		t.Run(test.name, func(t *testing.T) {
			finder := &imagePathFinderDouble{path: &path}
			store := &catalogImageStoreDouble{thumbnailOpened: storage.OpenedImage{Content: catalogReadSeekCloser{bytes.NewReader(test.content)}, Size: int64(len(test.content))}}
			thumbnail, err := NewImageService(finder, store).GetThumbnail(context.Background(), catalogaudience.Individual, 7)
			if err != nil || thumbnail.ContentType != test.contentType || thumbnail.Size != int64(len(test.content)) || store.thumbnailCalls != 1 || store.calls != 0 || store.unexpectedMutation {
				t.Fatalf("thumbnail=%+v error=%v store=%+v", thumbnail, err, store)
			}
			original := []byte("\x89PNG\r\n\x1a\noriginal")
			store.opened = storage.OpenedImage{Content: catalogReadSeekCloser{bytes.NewReader(original)}, Size: int64(len(original))}
			image, imageErr := NewImageService(finder, store).GetImage(context.Background(), catalogaudience.Individual, 7)
			if imageErr != nil || image.ETag == thumbnail.ETag {
				t.Fatalf("original/thumbnail ETags collide: %q", thumbnail.ETag)
			}
			_ = thumbnail.Close()
			_ = image.Close()
		})
	}
}

func TestCatalogImageServiceThumbnailFallbackIsLimitedAndObservable(t *testing.T) {
	path := "products/7/0123456789abcdef0123456789abcdef.png"
	original := []byte("\x89PNG\r\n\x1a\noriginal")
	var logs bytes.Buffer
	store := &catalogImageStoreDouble{
		thumbnailErr: storage.ErrImageNotFound,
		opened:       storage.OpenedImage{Content: catalogReadSeekCloser{bytes.NewReader(original)}, Size: int64(len(original))},
	}
	image, err := NewImageService(&imagePathFinderDouble{path: &path}, store, log.New(&logs, "", 0)).GetThumbnail(context.Background(), catalogaudience.Individual, 7)
	if err != nil || store.thumbnailCalls != 1 || store.calls != 1 || store.unexpectedMutation ||
		logs.String() != "catalog_thumbnail_fallback product_id=7 reason=thumbnail_not_found\n" {
		t.Fatalf("fallback image=%+v err=%v store=%+v logs=%q", image, err, store, logs.String())
	}
	store.opened = storage.OpenedImage{Content: catalogReadSeekCloser{bytes.NewReader(original)}, Size: int64(len(original))}
	originalImage, originalErr := NewImageService(&imagePathFinderDouble{path: &path}, store).GetImage(context.Background(), catalogaudience.Individual, 7)
	if originalErr != nil || image.ETag == originalImage.ETag {
		t.Fatalf("fallback/original ETags collide: %q error=%v", image.ETag, originalErr)
	}
	_ = image.Close()
	_ = originalImage.Close()

	for _, test := range []struct {
		name         string
		thumbnailErr error
		opened       storage.OpenedImage
	}{
		{"storage failure", errors.New("disk failed"), storage.OpenedImage{}},
		{"invalid original key", errors.New("invalid product image key"), storage.OpenedImage{}},
		{"corrupt thumbnail", nil, storage.OpenedImage{Content: catalogReadSeekCloser{bytes.NewReader([]byte("not an image"))}, Size: 12}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var localLogs bytes.Buffer
			localStore := &catalogImageStoreDouble{thumbnailErr: test.thumbnailErr, thumbnailOpened: test.opened}
			_, gotErr := NewImageService(&imagePathFinderDouble{path: &path}, localStore, log.New(&localLogs, "", 0)).GetThumbnail(context.Background(), catalogaudience.Individual, 7)
			if gotErr == nil || localStore.calls != 0 || localStore.thumbnailCalls != 1 || localLogs.Len() != 0 {
				t.Fatalf("error=%v store=%+v logs=%q", gotErr, localStore, localLogs.String())
			}
		})
	}

	var defaultLogs bytes.Buffer
	defaultStore := &catalogImageStoreDouble{}
	defaultImage, err := NewImageService(&imagePathFinderDouble{}, defaultStore, log.New(&defaultLogs, "", 0)).GetThumbnail(context.Background(), catalogaudience.Individual, 7)
	if err != nil || defaultStore.calls != 0 || defaultStore.thumbnailCalls != 0 || defaultLogs.Len() != 0 || !strings.HasPrefix(defaultImage.ContentType, "image/") {
		t.Fatalf("default thumbnail=%+v err=%v store=%+v logs=%q", defaultImage, err, defaultStore, defaultLogs.String())
	}
	_ = defaultImage.Close()
}

func TestCatalogImageServiceErrors(t *testing.T) {
	sentinel := errors.New("path failed")
	finder := &imagePathFinderDouble{err: sentinel}
	store := &catalogImageStoreDouble{}
	_, err := NewImageService(finder, store).GetImage(context.Background(), catalogaudience.Individual, 1)
	if !errors.Is(err, sentinel) || store.calls != 0 {
		t.Fatalf("path error=%v store calls=%d", err, store.calls)
	}

	path := "products/1/missing.png"
	storageFailure := errors.New("storage failed")
	finder = &imagePathFinderDouble{path: &path}
	store = &catalogImageStoreDouble{err: storageFailure}
	_, err = NewImageService(finder, store).GetImage(context.Background(), catalogaudience.Individual, 1)
	if !errors.Is(err, storageFailure) || store.calls != 1 {
		t.Fatalf("storage error=%v calls=%d", err, store.calls)
	}

	invalid := []byte("not an image")
	store = &catalogImageStoreDouble{opened: storage.OpenedImage{Content: catalogReadSeekCloser{bytes.NewReader(invalid)}, Size: int64(len(invalid))}}
	_, err = NewImageService(finder, store).GetImage(context.Background(), catalogaudience.Individual, 1)
	if err == nil {
		t.Fatal("invalid stored image accepted")
	}
}
