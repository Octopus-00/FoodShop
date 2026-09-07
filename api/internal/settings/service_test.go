package settings

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"
	"time"

	"foodshop/api/internal/storage"
)

type repositoryStub struct {
	current  SellerSettings
	updates  int
	logoKey  string
	logoHash [32]byte
}

func (r *repositoryStub) GetSellerSettings(context.Context) (SellerSettings, error) {
	return r.current, nil
}
func (r *repositoryStub) UpdateSellerSettings(_ context.Context, input UpdateSellerSettingsInput) (SellerSettings, error) {
	r.updates++
	r.current.LegalName = input.LegalName
	r.current.UID = input.UID
	return r.current, nil
}
func (r *repositoryStub) ReplaceLogo(_ context.Context, key string, hash [32]byte) (SellerSettings, error) {
	r.logoKey = key
	r.logoHash = hash
	r.current.LogoPath = &key
	r.current.LogoSHA256 = &hash
	return r.current, nil
}
func (r *repositoryStub) RemoveLogo(context.Context) (SellerSettings, error) {
	r.current.LogoPath = nil
	r.current.LogoSHA256 = nil
	return r.current, nil
}

type imageStoreStub struct {
	saved   []byte
	removed string
}

func (s *imageStoreStub) SaveAsset(_ context.Context, namespace, extension string, source io.Reader) (string, error) {
	s.saved, _ = io.ReadAll(source)
	return namespace + "/opaque" + extension, nil
}
func (s *imageStoreStub) Open(context.Context, string) (storage.OpenedImage, error) {
	return storage.OpenedImage{}, nil
}
func (s *imageStoreStub) Remove(_ context.Context, key string) error { s.removed = key; return nil }

func TestServiceUpdateValidationAndNullables(t *testing.T) {
	repo := &repositoryStub{}
	service := NewService(repo, &imageStoreStub{})
	empty := " "
	input := UpdateSellerSettingsInput{LegalName: " FOODSHOP SARL ", Address: " A ", PostalCode: " 1 ", Locality: " V ", Country: " CH ", UID: &empty, Email: "info@foodshop.ch", Phone: " 021 ", ExpectedUpdatedAt: time.Now()}
	result, err := service.Update(context.Background(), input)
	if err != nil || repo.updates != 1 || result.LegalName != "FOODSHOP SARL" || result.UID != nil {
		t.Fatalf("normalisation invalide: %+v %v", result, err)
	}
	input.Email = "bad"
	if _, err = service.Update(context.Background(), input); err == nil {
		t.Fatal("email invalide accepté")
	}
}

func TestServiceReplaceLogoValidatesBytesAndStoresHash(t *testing.T) {
	repo := &repositoryStub{}
	images := &imageStoreStub{}
	service := NewService(repo, images)
	data := pngFixture(t)
	result, err := service.ReplaceLogo(context.Background(), bytes.NewReader(data))
	if err != nil || result.LogoPath == nil || repo.logoKey != "seller/opaque.png" || len(images.saved) != len(data) || repo.logoHash == ([32]byte{}) {
		t.Fatalf("logo invalide: %+v %v", result, err)
	}
	if _, err = service.ReplaceLogo(context.Background(), bytes.NewBufferString("renamed text")); err == nil {
		t.Fatal("faux PNG accepté")
	}
	if _, err = service.ReplaceLogo(context.Background(), bytes.NewReader(bytes.Repeat([]byte{'x'}, storage.MaxImageBytes+1))); err == nil {
		t.Fatal("logo trop volumineux accepté")
	}
}

func pngFixture(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.White)
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}
