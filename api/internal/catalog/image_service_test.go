package catalog

import (
	"bytes"
	"context"
	"errors"
	"io"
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
	opened storage.OpenedImage
	err    error
	ctx    context.Context
	key    string
	calls  int
}

func (s *catalogImageStoreDouble) Save(context.Context, int64, string, io.Reader) (string, error) {
	return "", errors.New("unexpected save")
}
func (s *catalogImageStoreDouble) Remove(context.Context, string) error {
	return errors.New("unexpected remove")
}
func (s *catalogImageStoreDouble) Open(ctx context.Context, key string) (storage.OpenedImage, error) {
	s.ctx, s.key, s.calls = ctx, key, s.calls+1
	return s.opened, s.err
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
