package products_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"

	"foodshop/api/internal/products"
	"foodshop/api/internal/storage"
)

type imageRepositoryDouble struct {
	productRepoDouble
	replaceID, removeID       int64
	replaceKey                string
	replaceOut                products.AdminProduct
	replaceErr, removeErr     error
	replaceCalls, removeCalls int
}

func (r *imageRepositoryDouble) ReplaceImage(_ context.Context, id int64, key string) (products.AdminProduct, error) {
	r.replaceCalls++
	r.replaceID = id
	r.replaceKey = key
	return r.replaceOut, r.replaceErr
}
func (r *imageRepositoryDouble) RemoveImage(_ context.Context, id int64) error {
	r.removeCalls++
	r.removeID = id
	return r.removeErr
}

type imageStoreDouble struct {
	key, extension                   string
	data, thumbnailData              []byte
	saveErr, thumbnailErr, removeErr error
	saveCalls, thumbnailCalls        int
	removeCalls, familyRemoveCalls   int
	openData                         []byte
	openErr                          error
	openKey                          string
	openCalls, closeCalls            int
}

func (s *imageStoreDouble) Open(_ context.Context, key string) (storage.OpenedImage, error) {
	s.openCalls++
	s.openKey = key
	if s.openErr != nil {
		return storage.OpenedImage{}, s.openErr
	}
	content := &testReadSeekCloser{Reader: *bytes.NewReader(s.openData), closed: &s.closeCalls}
	return storage.OpenedImage{Content: content, Size: int64(len(s.openData))}, nil
}

type testReadSeekCloser struct {
	bytes.Reader
	closed *int
}

func (r *testReadSeekCloser) Close() error { (*r.closed)++; return nil }

func (s *imageStoreDouble) Save(_ context.Context, _ int64, extension string, source io.Reader) (string, error) {
	s.saveCalls++
	s.extension = extension
	s.data, _ = io.ReadAll(source)
	return s.key, s.saveErr
}
func (s *imageStoreDouble) Remove(_ context.Context, key string) error {
	s.removeCalls++
	s.key = key
	return s.removeErr
}
func (s *imageStoreDouble) SaveProductThumbnail(_ context.Context, key string, source io.Reader) (string, error) {
	s.thumbnailCalls++
	s.thumbnailData, _ = io.ReadAll(source)
	thumbnailKey, err := storage.ProductThumbnailKey(key)
	if err != nil {
		return "", err
	}
	return thumbnailKey, s.thumbnailErr
}
func (s *imageStoreDouble) OpenProductThumbnail(context.Context, string) (storage.OpenedImage, error) {
	return storage.OpenedImage{}, errors.New("not implemented")
}
func (s *imageStoreDouble) RemoveProductThumbnail(context.Context, string) error {
	return errors.New("not implemented")
}
func (s *imageStoreDouble) RemoveProductImageFamily(_ context.Context, key string) error {
	s.familyRemoveCalls++
	s.key = key
	return s.removeErr
}

func imageService(repository *imageRepositoryDouble, store *imageStoreDouble) *products.Service {
	return products.NewProductService(repository, categoryReader{}, subcategoryReader{}, store)
}

func encodedImage(t *testing.T, format string) []byte {
	t.Helper()
	value := image.NewRGBA(image.Rect(0, 0, 2, 2))
	value.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buffer bytes.Buffer
	var err error
	switch format {
	case "jpeg":
		err = jpeg.Encode(&buffer, value, nil)
	case "png":
		err = png.Encode(&buffer, value)
	case "gif":
		err = gif.Encode(&buffer, value, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestServiceReplaceImageJPEGAndPNG(t *testing.T) {
	for _, format := range []string{"jpeg", "png"} {
		t.Run(format, func(t *testing.T) {
			data := encodedImage(t, format)
			extension := "." + format
			if format == "jpeg" {
				extension = ".jpg"
			}
			repo := &imageRepositoryDouble{replaceOut: products.AdminProduct{Product: products.Product{ID: 7, Active: format == "jpeg"}}}
			store := &imageStoreDouble{key: "products/7/0123456789abcdef0123456789abcdef" + extension}
			got, err := imageService(repo, store).ReplaceImage(context.Background(), 7, bytes.NewReader(data))
			if err != nil || got.ID != 7 || store.saveCalls != 1 || store.thumbnailCalls != 1 || len(store.thumbnailData) == 0 ||
				store.extension != extension || !bytes.Equal(store.data, data) || repo.replaceKey != store.key || repo.replaceCalls != 1 || store.familyRemoveCalls != 0 {
				t.Fatal("ReplaceImage valide incorrect")
			}
			_, thumbnailFormat, decodeErr := image.Decode(bytes.NewReader(store.thumbnailData))
			if decodeErr != nil || thumbnailFormat != format {
				t.Fatalf("thumbnail %s invalide: format=%q err=%v", format, thumbnailFormat, decodeErr)
			}
		})
	}
}

func TestServiceReplaceImageOpaquePNGCreatesJPEGThumbnail(t *testing.T) {
	value := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for y := range 2 {
		for x := range 3 {
			value.SetNRGBA(x, y, color.NRGBA{R: 20, G: 80, B: 140, A: 255})
		}
	}
	var source bytes.Buffer
	if err := png.Encode(&source, value); err != nil {
		t.Fatal(err)
	}
	repo := &imageRepositoryDouble{replaceOut: products.AdminProduct{Product: products.Product{ID: 7}}}
	store := &imageStoreDouble{key: "products/7/0123456789abcdef0123456789abcdef.png"}
	if _, err := imageService(repo, store).ReplaceImage(context.Background(), 7, bytes.NewReader(source.Bytes())); err != nil {
		t.Fatal(err)
	}
	_, format, err := image.Decode(bytes.NewReader(store.thumbnailData))
	if err != nil || format != "jpeg" {
		t.Fatalf("PNG opaque non converti en JPEG: format=%q err=%v", format, err)
	}
}

func TestServiceReplaceImagePersistsOriginalAndExpectedThumbnailFormat(t *testing.T) {
	opaque := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	for y := range 3 {
		for x := range 4 {
			opaque.SetNRGBA(x, y, color.NRGBA{R: 20, G: 80, B: 140, A: 255})
		}
	}
	alpha := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	for y := range 3 {
		for x := range 4 {
			alpha.SetNRGBA(x, y, color.NRGBA{R: 20, G: 80, B: 140, A: 255})
		}
	}
	alpha.SetNRGBA(0, 0, color.NRGBA{R: 20, G: 80, B: 140, A: 100})
	encode := func(value image.Image) []byte {
		var output bytes.Buffer
		if err := png.Encode(&output, value); err != nil {
			t.Fatal(err)
		}
		return output.Bytes()
	}
	for _, tc := range []struct {
		name, thumbnailFormat string
		data                  []byte
	}{
		{"jpeg", "jpeg", encodedImage(t, "jpeg")},
		{"opaque_png", "jpeg", encode(opaque)},
		{"alpha_png", "png", encode(alpha)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := storage.NewLocalImageStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			repo := &imageRepositoryDouble{replaceOut: products.AdminProduct{Product: products.Product{ID: 7}}}
			if _, err = products.NewProductService(repo, categoryReader{}, subcategoryReader{}, store).
				ReplaceImage(context.Background(), 7, bytes.NewReader(tc.data)); err != nil {
				t.Fatal(err)
			}
			original, err := store.Open(context.Background(), repo.replaceKey)
			if err != nil {
				t.Fatal(err)
			}
			originalData, readErr := io.ReadAll(original.Content)
			closeErr := original.Content.Close()
			if readErr != nil || closeErr != nil || !bytes.Equal(originalData, tc.data) {
				t.Fatal("original non conservé exactement")
			}
			thumbnail, err := store.OpenProductThumbnail(context.Background(), repo.replaceKey)
			if err != nil {
				t.Fatal(err)
			}
			_, format, decodeErr := image.Decode(thumbnail.Content)
			closeErr = thumbnail.Content.Close()
			if decodeErr != nil || closeErr != nil || format != tc.thumbnailFormat {
				t.Fatalf("thumbnail stocké invalide: format=%q err=%v close=%v", format, decodeErr, closeErr)
			}
		})
	}
}

func TestServiceReplaceImageValidation(t *testing.T) {
	pngData := encodedImage(t, "png")
	tests := []struct {
		name string
		id   int64
		data []byte
	}{
		{"id", 0, pngData}, {"empty", 1, nil}, {"too_large", 1, make([]byte, 5*1024*1024+1)},
		{"gif", 1, encodedImage(t, "gif")}, {"webp", 1, []byte("RIFFxxxxWEBPVP8 ")}, {"arbitrary", 1, []byte("not an image")},
		{"width", 1, pngHeader(4097, 1)}, {"height", 1, pngHeader(1, 4097)}, {"pixels", 1, pngHeader(4001, 4000)},
		{"truncated", 1, pngHeader(2, 2)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &imageRepositoryDouble{}
			store := &imageStoreDouble{}
			_, err := imageService(repo, store).ReplaceImage(context.Background(), tc.id, bytes.NewReader(tc.data))
			var validation products.ValidationError
			if !errors.Is(err, products.ErrValidation) || !errors.As(err, &validation) || validation.Field != map[bool]string{true: "id", false: "file"}[tc.id == 0] || store.saveCalls+repo.replaceCalls != 0 {
				t.Fatal("image invalide acceptée ou mal classée")
			}
		})
	}
}

func TestServiceReplaceImageCompensation(t *testing.T) {
	notFound := products.ErrProductNotFound
	for _, tc := range []struct {
		name                     string
		repositoryErr, removeErr error
	}{
		{"not_found", notFound, nil}, {"technical", errors.New("DB"), nil}, {"compensation", notFound, errors.New("FS")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &imageRepositoryDouble{replaceErr: tc.repositoryErr}
			store := &imageStoreDouble{key: "products/7/0123456789abcdef0123456789abcdef.jpg", removeErr: tc.removeErr}
			_, err := imageService(repo, store).ReplaceImage(context.Background(), 7, bytes.NewReader(encodedImage(t, "jpeg")))
			if err == nil || store.familyRemoveCalls != 1 || store.key != "products/7/0123456789abcdef0123456789abcdef.jpg" {
				t.Fatal("compensation absente")
			}
			if errors.Is(tc.repositoryErr, notFound) && !errors.Is(err, notFound) {
				t.Fatal("NotFound perdu")
			}
			if tc.removeErr != nil && (!errors.Is(err, tc.removeErr) || strings.Contains(err.Error(), "DB") || strings.Contains(err.Error(), "FS")) {
				t.Fatal("erreur compensation mal enveloppée")
			}
		})
	}
}

func TestServiceReplaceImageDatabaseFailureLeavesNoNewFamilyAndPreservesOld(t *testing.T) {
	store, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldKey, err := store.Save(context.Background(), 7, ".jpg", bytes.NewReader(encodedImage(t, "jpeg")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.SaveProductThumbnail(context.Background(), oldKey, bytes.NewReader(encodedImage(t, "jpeg"))); err != nil {
		t.Fatal(err)
	}
	repo := &imageRepositoryDouble{replaceErr: errors.New("database unavailable")}
	service := products.NewProductService(repo, categoryReader{}, subcategoryReader{}, store)
	if _, err = service.ReplaceImage(context.Background(), 7, bytes.NewReader(encodedImage(t, "png"))); err == nil {
		t.Fatal("échec DB attendu")
	}
	if repo.replaceKey == "" || repo.replaceKey == oldKey {
		t.Fatal("nouvelle révision non créée")
	}
	if opened, openErr := store.Open(context.Background(), repo.replaceKey); openErr == nil {
		_ = opened.Content.Close()
		t.Fatal("original orphelin après échec DB")
	}
	if opened, openErr := store.OpenProductThumbnail(context.Background(), repo.replaceKey); openErr == nil {
		_ = opened.Content.Close()
		t.Fatal("thumbnail orphelin après échec DB")
	}
	oldOriginal, err := store.Open(context.Background(), oldKey)
	if err != nil {
		t.Fatal("ancien original supprimé")
	}
	_ = oldOriginal.Content.Close()
	oldThumbnail, err := store.OpenProductThumbnail(context.Background(), oldKey)
	if err != nil {
		t.Fatal("ancien thumbnail supprimé")
	}
	_ = oldThumbnail.Content.Close()
}

func TestServiceReplaceImageThumbnailFailureCompensatesFamily(t *testing.T) {
	repo := &imageRepositoryDouble{}
	store := &imageStoreDouble{
		key:          "products/7/0123456789abcdef0123456789abcdef.png",
		thumbnailErr: errors.New("THUMBNAIL_PATH_SECRET"),
	}
	_, err := imageService(repo, store).ReplaceImage(context.Background(), 7, bytes.NewReader(encodedImage(t, "png")))
	if err == nil || store.saveCalls != 1 || store.thumbnailCalls != 1 || store.familyRemoveCalls != 1 || repo.replaceCalls != 0 ||
		strings.Contains(err.Error(), "THUMBNAIL_PATH_SECRET") {
		t.Fatal("échec thumbnail non compensé ou détail interne exposé")
	}
}

func TestServiceReplaceImageStorageFailure(t *testing.T) {
	repo := &imageRepositoryDouble{}
	store := &imageStoreDouble{saveErr: errors.New("PATH_SECRET")}
	_, err := imageService(repo, store).ReplaceImage(context.Background(), 7, bytes.NewReader(encodedImage(t, "png")))
	if err == nil || repo.replaceCalls != 0 || store.thumbnailCalls != 0 || store.familyRemoveCalls != 0 || strings.Contains(err.Error(), "PATH_SECRET") {
		t.Fatal("erreur Storage mal traitée")
	}
}

func TestServiceRemoveImage(t *testing.T) {
	for _, tc := range []struct {
		id                  int64
		repositoryErr, want error
		calls               int
	}{{0, nil, products.ErrValidation, 0}, {7, nil, nil, 1}, {7, products.ErrProductNotFound, products.ErrProductNotFound, 1}} {
		repo := &imageRepositoryDouble{removeErr: tc.repositoryErr}
		err := imageService(repo, &imageStoreDouble{}).RemoveImage(context.Background(), tc.id)
		if !errors.Is(err, tc.want) || repo.removeCalls != tc.calls || repo.removeID != map[bool]int64{true: 7, false: 0}[tc.calls == 1] {
			t.Fatal("RemoveImage incorrect")
		}
	}
}

func TestServiceGetImageCustom(t *testing.T) {
	for _, format := range []string{"jpeg", "png"} {
		data := encodedImage(t, format)
		key := "products/7/random." + map[bool]string{true: "jpg", false: "png"}[format == "jpeg"]
		repo := &imageRepositoryDouble{productRepoDouble: productRepoDouble{getOut: products.AdminProduct{Product: products.Product{ID: 7, ImagePath: &key, Active: format == "jpeg"}}}}
		store := &imageStoreDouble{openData: data}
		got, err := imageService(repo, store).GetImage(context.Background(), 7)
		wantType := "image/" + format
		if err != nil || got.ContentType != wantType || got.Size != int64(len(data)) || got.ETag == "" || strings.Contains(got.ETag, key) || store.openKey != key {
			t.Fatal("GetImage custom incorrect")
		}
		read, err := io.ReadAll(got.Content)
		if err != nil || !bytes.Equal(read, data) || got.Close() != nil || store.closeCalls != 1 {
			t.Fatal("lecture ou Close custom incorrect")
		}
	}
}

func TestServiceGetImageDefault(t *testing.T) {
	repo := &imageRepositoryDouble{productRepoDouble: productRepoDouble{getOut: products.AdminProduct{Product: products.Product{ID: 7, ImagePath: nil, Active: false}}}}
	store := &imageStoreDouble{}
	first, err := imageService(repo, store).GetImage(context.Background(), 7)
	if err != nil || first.ContentType != "image/png" || first.Size <= 0 || first.ETag == "" || store.openCalls != 0 {
		t.Fatal("image default incorrecte")
	}
	if _, _, err = image.Decode(first.Content); err != nil {
		t.Fatal("asset default non décodable")
	}
	if first.Close() != nil {
		t.Fatal("Close default incorrect")
	}
	second, err := imageService(repo, store).GetImage(context.Background(), 7)
	if err != nil || second.ETag != first.ETag {
		t.Fatal("ETag default instable")
	}
}

func TestServiceGetImageErrors(t *testing.T) {
	key := "products/7/missing.jpg"
	for _, tc := range []struct {
		name            string
		id              int64
		getErr, openErr error
		want            error
		opens           int
	}{
		{"id", 0, nil, nil, products.ErrValidation, 0},
		{"product_absent", 7, products.ErrProductNotFound, nil, products.ErrProductNotFound, 0},
		{"storage_absent", 7, nil, errors.New("SECRET_PATH"), nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &imageRepositoryDouble{productRepoDouble: productRepoDouble{getOut: products.AdminProduct{Product: products.Product{ID: 7, ImagePath: &key}}, getErr: tc.getErr}}
			store := &imageStoreDouble{openErr: tc.openErr}
			_, err := imageService(repo, store).GetImage(context.Background(), tc.id)
			if err == nil || store.openCalls != tc.opens || (tc.want != nil && !errors.Is(err, tc.want)) || strings.Contains(err.Error(), "SECRET_PATH") {
				t.Fatal("erreur GetImage incorrecte")
			}
		})
	}

	repo := &imageRepositoryDouble{productRepoDouble: productRepoDouble{getOut: products.AdminProduct{Product: products.Product{ID: 7, ImagePath: &key}}}}
	store := &imageStoreDouble{openData: []byte("corrupt")}
	_, err := imageService(repo, store).GetImage(context.Background(), 7)
	if err == nil || store.closeCalls != 1 {
		t.Fatal("image custom corrompue acceptée ou non fermée")
	}
}

// pngHeader suffit à DecodeConfig mais ne contient pas de pixels. Il permet de
// tester les bornes avant décodage complet sans allouer une image gigantesque.
func pngHeader(width, height uint32) []byte {
	var result bytes.Buffer
	result.Write([]byte{137, 80, 78, 71, 13, 10, 26, 10})
	data := make([]byte, 13)
	binary.BigEndian.PutUint32(data, width)
	binary.BigEndian.PutUint32(data[4:], height)
	data[8] = 8
	data[9] = 6
	binary.Write(&result, binary.BigEndian, uint32(len(data)))
	result.WriteString("IHDR")
	result.Write(data)
	crc := crc32.NewIEEE()
	crc.Write([]byte("IHDR"))
	crc.Write(data)
	binary.Write(&result, binary.BigEndian, crc.Sum32())
	return result.Bytes()
}
