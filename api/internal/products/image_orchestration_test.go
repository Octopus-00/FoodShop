package products

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"testing"

	"foodshop/api/internal/productimage"
	"foodshop/api/internal/storage"
)

type orchestrationImageRepository struct {
	ProductImageRepository
	calls int
}

func (r *orchestrationImageRepository) ReplaceImage(context.Context, int64, string) (AdminProduct, error) {
	r.calls++
	return AdminProduct{}, nil
}

type orchestrationImageStore struct {
	storage.ProductImageFamilyStore
	saves, thumbnailSaves, removals int
}

func (s *orchestrationImageStore) Save(context.Context, int64, string, io.Reader) (string, error) {
	s.saves++
	return "products/7/0123456789abcdef0123456789abcdef.png", nil
}

func (s *orchestrationImageStore) SaveProductThumbnail(context.Context, string, io.Reader) (string, error) {
	s.thumbnailSaves++
	return "products/7/0123456789abcdef0123456789abcdef.thumb-320", nil
}

func (s *orchestrationImageStore) RemoveProductImageFamily(context.Context, string) error {
	s.removals++
	return nil
}

func TestReplaceImageRendererFailureHasNoSideEffect(t *testing.T) {
	repository := &orchestrationImageRepository{}
	store := &orchestrationImageStore{}
	service := &Service{images: repository, imageStore: store, imageFamilies: store,
		renderThumbnail: func([]byte) (productimage.Thumbnail, error) {
			return productimage.Thumbnail{}, errors.New("renderer detail")
		}}

	_, err := service.ReplaceImage(context.Background(), 7, bytes.NewReader(orchestrationPNG(t)))
	if err == nil || repository.calls != 0 || store.saves != 0 || store.thumbnailSaves != 0 || store.removals != 0 {
		t.Fatal("échec renderer avec effet de bord")
	}
}

func orchestrationPNG(t *testing.T) []byte {
	t.Helper()
	value := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			value.SetNRGBA(x, y, color.NRGBA{R: 50, G: 100, B: 150, A: 255})
		}
	}
	var output bytes.Buffer
	if err := png.Encode(&output, value); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func BenchmarkImageUploadStages(b *testing.B) {
	value := image.NewNRGBA(image.Rect(0, 0, 1600, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 1600; x++ {
			value.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, value, &jpeg.Options{Quality: 90}); err != nil {
		b.Fatal(err)
	}
	source := encoded.Bytes()
	thumbnail, err := productimage.RenderThumbnail(source)
	if err != nil {
		b.Fatal(err)
	}
	store, err := storage.NewLocalImageStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	originalKey, err := store.Save(context.Background(), 7, ".jpg", bytes.NewReader(source))
	if err != nil {
		b.Fatal(err)
	}

	b.Run("validation", func(b *testing.B) {
		for range b.N {
			if _, err := validateImage(source); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("renderer", func(b *testing.B) {
		for range b.N {
			if _, err := productimage.RenderThumbnail(source); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("write_original", func(b *testing.B) {
		for range b.N {
			key, err := store.Save(context.Background(), 7, ".jpg", bytes.NewReader(source))
			if err != nil {
				b.Fatal(err)
			}
			b.StopTimer()
			if err := store.Remove(context.Background(), key); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
		}
	})
	b.Run("write_thumbnail", func(b *testing.B) {
		for range b.N {
			if _, err := store.SaveProductThumbnail(context.Background(), originalKey, bytes.NewReader(thumbnail.Data)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
