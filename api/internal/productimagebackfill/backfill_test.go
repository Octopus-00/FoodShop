package productimagebackfill

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"foodshop/api/internal/productimage"
	"foodshop/api/internal/storage"
)

type repositoryDouble struct {
	products []Product
	err      error
}

func (r repositoryDouble) ListProductImages(context.Context) ([]Product, error) {
	return r.products, r.err
}

func TestBackfillEmptyRepositoryAndRepositoryFailure(t *testing.T) {
	store, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	result, err := New(repositoryDouble{products: []Product{}}, store).Run(context.Background(), true)
	if err != nil || result.Total != 0 || result.Entries == nil || result.Failed != 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	result, err = New(repositoryDouble{err: errors.New("database secret")}, store).Run(context.Background(), false)
	if err == nil || strings.Contains(err.Error(), "secret") || result.Total != 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestBackfillTemporaryStorageDryRunRepairIdempotenceAndOriginalIntegrity(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewLocalImageStore(root)
	if err != nil {
		t.Fatal(err)
	}
	originals := [][]byte{
		encodedJPEG(t, 800, 600),
		encodedPNG(t, 600, 900, true),
		encodedJPEG(t, 120, 80),
	}
	products := make([]Product, 0, len(originals))
	hashes := make(map[string][32]byte)
	for index, original := range originals {
		key, err := store.Save(context.Background(), int64(index+1), imageExtension(original), bytes.NewReader(original))
		if err != nil {
			t.Fatal(err)
		}
		products = append(products, Product{ID: int64(index + 1), Reference: "REF-" + string(rune('A'+index)), ImagePath: key})
		hashes[key] = sha256.Sum256(original)
	}
	valid, err := renderForTest(originals[2])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveProductThumbnail(context.Background(), products[2].ImagePath, bytes.NewReader(valid)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveProductThumbnail(context.Background(), products[1].ImagePath, strings.NewReader("corrupt thumbnail")); err != nil {
		t.Fatal(err)
	}

	backfill := New(repositoryDouble{products: products}, store)
	dry, err := backfill.Run(context.Background(), true)
	if err != nil || dry.Total != 3 || dry.WouldGenerate != 2 || dry.WouldSkip != 1 || dry.Failed != 0 || dry.Generated != 0 {
		t.Fatalf("dry result=%+v err=%v", dry, err)
	}
	if _, err := store.OpenProductThumbnail(context.Background(), products[0].ImagePath); !errors.Is(err, storage.ErrImageNotFound) {
		t.Fatal("dry-run wrote missing thumbnail")
	}
	corrupt := readThumbnail(t, store, products[1].ImagePath)
	if string(corrupt) != "corrupt thumbnail" {
		t.Fatal("dry-run repaired corrupt thumbnail")
	}

	first, err := backfill.Run(context.Background(), false)
	if err != nil || first.Generated != 2 || first.Skipped != 1 || first.Failed != 0 {
		t.Fatalf("first result=%+v err=%v", first, err)
	}
	for _, product := range products {
		opened, err := store.Open(context.Background(), product.ImagePath)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(opened.Content)
		_ = opened.Content.Close()
		if sha256.Sum256(data) != hashes[product.ImagePath] {
			t.Fatalf("original changed: %s", product.Reference)
		}
		thumbnail := readThumbnail(t, store, product.ImagePath)
		configuration, _, err := image.DecodeConfig(bytes.NewReader(thumbnail))
		if err != nil || configuration.Width > 320 || configuration.Height > 320 {
			t.Fatalf("invalid thumbnail %s: %+v %v", product.Reference, configuration, err)
		}
	}
	assertNoTemporaryFiles(t, root)

	second, err := backfill.Run(context.Background(), false)
	if err != nil || second.Generated != 0 || second.Skipped != 3 || second.Failed != 0 {
		t.Fatalf("second result=%+v err=%v", second, err)
	}
}

func TestBackfillIsolatesFailuresAndContinues(t *testing.T) {
	valid := encodedJPEG(t, 640, 480)
	store := newMemoryStore()
	missingKey, invalidKey := testOriginalKey(1, "1", ".png"), testOriginalKey(2, "2", ".png")
	saveKey, postKey, okKey := testOriginalKey(3, "3", ".jpg"), testOriginalKey(4, "4", ".jpg"), testOriginalKey(5, "5", ".jpg")
	store.originals[invalidKey] = []byte("invalid")
	store.originals[saveKey] = valid
	store.originals[postKey] = valid
	store.originals[okKey] = valid
	store.saveFailures[saveKey] = 1
	store.corruptAfterSave[postKey] = true
	products := []Product{
		{ID: 1, Reference: "MISSING", ImagePath: missingKey},
		{ID: 2, Reference: "INVALID", ImagePath: invalidKey},
		{ID: 3, Reference: "SAVE", ImagePath: saveKey},
		{ID: 4, Reference: "POST", ImagePath: postKey},
		{ID: 5, Reference: "OK", ImagePath: okKey},
		{ID: 6, Reference: "EMPTY"},
		{ID: 7, Reference: "INVALID-KEY", ImagePath: "products/7/not-canonical.jpg"},
	}
	result, err := New(repositoryDouble{products: products}, store).Run(context.Background(), false)
	if err != nil || result.Total != 7 || result.Generated != 1 || result.Failed != 6 || len(result.Entries) != 7 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	wantErrors := []string{"original_not_found", "original_invalid", "thumbnail_write_failed", "thumbnail_validation_failed", "", "invalid_product_image_record", "invalid_product_image_record"}
	for index, want := range wantErrors {
		if result.Entries[index].Error != want {
			t.Fatalf("entry %d=%+v want error %q", index, result.Entries[index], want)
		}
	}
}

func TestBackfillRetryRepairsOnlyFailedProduct(t *testing.T) {
	store := newMemoryStore()
	key := testOriginalKey(7, "7", ".png")
	store.originals[key] = encodedPNG(t, 700, 500, false)
	store.saveFailures[key] = 1
	backfill := New(repositoryDouble{products: []Product{{ID: 7, Reference: "RETRY", ImagePath: key}}}, store)
	first, _ := backfill.Run(context.Background(), false)
	second, _ := backfill.Run(context.Background(), false)
	third, _ := backfill.Run(context.Background(), false)
	if first.Failed != 1 || second.Generated != 1 || third.Skipped != 1 || store.saveCalls[key] != 2 {
		t.Fatalf("first=%+v second=%+v third=%+v saves=%v", first, second, third, store.saveCalls)
	}
}

func TestBackfillDoesNotTreatThumbnailStorageFailureAsAbsence(t *testing.T) {
	store := newMemoryStore()
	key := testOriginalKey(8, "8", ".jpg")
	store.originals[key] = encodedJPEG(t, 500, 400)
	store.thumbnailOpenFailures[key] = errors.New("storage unavailable")
	result, err := New(repositoryDouble{products: []Product{{ID: 8, Reference: "OPEN", ImagePath: key}}}, store).Run(context.Background(), false)
	if err != nil || result.Failed != 1 || result.Entries[0].Error != "thumbnail_open_failed" || store.saveCalls[key] != 0 {
		t.Fatalf("result=%+v err=%v saves=%v", result, err, store.saveCalls)
	}
}

func TestBackfillStopsBeforeNextProductAfterCancellation(t *testing.T) {
	store := newMemoryStore()
	firstKey, secondKey := testOriginalKey(1, "a", ".png"), testOriginalKey(2, "b", ".png")
	store.originals[firstKey], store.originals[secondKey] = encodedJPEG(t, 500, 400), encodedJPEG(t, 500, 400)
	ctx, cancel := context.WithCancel(context.Background())
	backfill := New(repositoryDouble{products: []Product{{ID: 1, ImagePath: firstKey}, {ID: 2, ImagePath: secondKey}}}, store)
	originalRenderer := backfill.render
	backfill.render = func(source []byte) (thumbnail productimage.Thumbnail, err error) {
		thumbnail, err = originalRenderer(source)
		cancel()
		return thumbnail, err
	}
	result, err := backfill.Run(ctx, true)
	if !errors.Is(err, context.Canceled) || len(result.Entries) != 1 || store.openCalls[secondKey] != 0 {
		t.Fatalf("result=%+v err=%v opens=%v", result, err, store.openCalls)
	}
}

func TestWriteReportIsDeterministicAndDoesNotExposeStorageKey(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "report.json")
	result := Result{DryRun: true, Total: 1, WouldGenerate: 1, Entries: []Entry{{ProductID: 1, Reference: "REF", ImageRevision: "opaque", Status: StatusWouldGenerate, Format: "jpeg", Width: 320, Height: 240, SizeBytes: 123}}}
	if err := WriteReport(path, result); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasSuffix(data, []byte("\n")) || bytes.Contains(data, []byte("products/")) {
		t.Fatalf("report=%q err=%v", data, err)
	}
	var decoded reportDocument
	if err := json.Unmarshal(data, &decoded); err != nil || decoded.Total != 1 || len(decoded.Entries) != 1 || decoded.Entries[0].Status != StatusWouldGenerate {
		t.Fatalf("decoded=%+v err=%v", decoded, err)
	}
	assertNoReportTemporary(t, directory)
}

func TestBackfillLocalBatchMeasure(t *testing.T) {
	store, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const count = 12
	products := make([]Product, 0, count)
	for index := 0; index < count; index++ {
		original := encodedJPEG(t, 640+(index%3)*40, 480+(index%2)*40)
		key, err := store.Save(context.Background(), int64(index+1), ".jpg", bytes.NewReader(original))
		if err != nil {
			t.Fatal(err)
		}
		products = append(products, Product{ID: int64(index + 1), Reference: fmt.Sprintf("PERF-%02d", index+1), ImagePath: key})
	}
	result, err := New(repositoryDouble{products: products}, store).Run(context.Background(), false)
	if err != nil || result.Generated != count || result.Failed != 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	var totalBytes int64
	for _, entry := range result.Entries {
		totalBytes += entry.SizeBytes
	}
	t.Logf("local batch: images=%d duration=%s average=%s thumbnail_bytes=%d", count, result.Duration, result.Duration/count, totalBytes)
}

func encodedJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
		}
	}
	var output bytes.Buffer
	if err := jpeg.Encode(&output, canvas, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func encodedPNG(t *testing.T, width, height int, transparent bool) []byte {
	t.Helper()
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	alpha := uint8(255)
	if transparent {
		alpha = 128
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: 120, B: uint8(y), A: alpha})
		}
	}
	var output bytes.Buffer
	if err := png.Encode(&output, canvas); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func imageExtension(data []byte) string {
	if bytes.HasPrefix(data, []byte("\x89PNG")) {
		return ".png"
	}
	return ".jpg"
}

func testOriginalKey(productID int, digit, extension string) string {
	return "products/" + strconv.Itoa(productID) + "/" + strings.Repeat(digit, 32) + extension
}

func renderForTest(source []byte) ([]byte, error) {
	thumbnail, err := productimage.RenderThumbnail(source)
	return thumbnail.Data, err
}

func readThumbnail(t *testing.T, store storage.ProductImageFamilyStore, original string) []byte {
	t.Helper()
	opened, err := store.OpenProductThumbnail(context.Background(), original)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(opened.Content)
	closeErr := opened.Content.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("read thumbnail: %v / %v", err, closeErr)
	}
	return data
}

func assertNoTemporaryFiles(t *testing.T, root string) {
	t.Helper()
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && strings.HasPrefix(entry.Name(), ".upload-") {
			t.Errorf("temporary file remains: %s", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func assertNoReportTemporary(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".thumbnail-backfill-report-") {
			t.Fatalf("temporary report remains: %s", entry.Name())
		}
	}
}

type memoryReadSeekCloser struct{ *bytes.Reader }

func (memoryReadSeekCloser) Close() error { return nil }

type memoryStore struct {
	originals             map[string][]byte
	thumbnails            map[string][]byte
	openCalls             map[string]int
	saveCalls             map[string]int
	saveFailures          map[string]int
	corruptAfterSave      map[string]bool
	thumbnailOpenFailures map[string]error
}

func newMemoryStore() *memoryStore {
	return &memoryStore{originals: map[string][]byte{}, thumbnails: map[string][]byte{}, openCalls: map[string]int{}, saveCalls: map[string]int{}, saveFailures: map[string]int{}, corruptAfterSave: map[string]bool{}, thumbnailOpenFailures: map[string]error{}}
}

func (s *memoryStore) Save(context.Context, int64, string, io.Reader) (string, error) {
	return "", errors.New("unexpected original save")
}
func (s *memoryStore) Open(_ context.Context, key string) (storage.OpenedImage, error) {
	s.openCalls[key]++
	data, ok := s.originals[key]
	if !ok {
		return storage.OpenedImage{}, storage.ErrImageNotFound
	}
	return storage.OpenedImage{Content: memoryReadSeekCloser{bytes.NewReader(data)}, Size: int64(len(data))}, nil
}
func (s *memoryStore) Remove(context.Context, string) error { return errors.New("unexpected remove") }
func (s *memoryStore) SaveProductThumbnail(_ context.Context, original string, source io.Reader) (string, error) {
	s.saveCalls[original]++
	if s.saveFailures[original] > 0 {
		s.saveFailures[original]--
		return "", errors.New("save failed")
	}
	key, err := storage.ProductThumbnailKey(original)
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(source)
	if err != nil {
		return "", err
	}
	if s.corruptAfterSave[original] {
		data = []byte("corrupt")
	}
	s.thumbnails[original] = data
	return key, nil
}
func (s *memoryStore) OpenProductThumbnail(_ context.Context, original string) (storage.OpenedImage, error) {
	if err := s.thumbnailOpenFailures[original]; err != nil {
		return storage.OpenedImage{}, err
	}
	data, ok := s.thumbnails[original]
	if !ok {
		return storage.OpenedImage{}, storage.ErrImageNotFound
	}
	return storage.OpenedImage{Content: memoryReadSeekCloser{bytes.NewReader(data)}, Size: int64(len(data))}, nil
}
func (s *memoryStore) RemoveProductThumbnail(context.Context, string) error {
	return errors.New("unexpected thumbnail remove")
}
func (s *memoryStore) RemoveProductImageFamily(context.Context, string) error {
	return errors.New("unexpected family remove")
}
