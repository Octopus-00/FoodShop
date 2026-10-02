// Package productimagebackfill orchestre la génération hors ligne des
// miniatures Product sans modifier PostgreSQL ni les images originales.
package productimagebackfill

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"image"
	"io"
	"time"

	"foodshop/api/internal/productimage"
	"foodshop/api/internal/storage"
)

type Product struct {
	ID        int64
	Reference string
	ImagePath string
}

type Repository interface {
	ListProductImages(context.Context) ([]Product, error)
}

type Renderer func([]byte) (productimage.Thumbnail, error)

type Status string

const (
	StatusGenerated     Status = "generated"
	StatusSkipped       Status = "skipped"
	StatusFailed        Status = "failed"
	StatusWouldGenerate Status = "would_generate"
	StatusWouldSkip     Status = "would_skip"
)

type Entry struct {
	ProductID     int64  `json:"product_id"`
	Reference     string `json:"reference"`
	ImageRevision string `json:"image_revision"`
	Status        Status `json:"status"`
	Format        string `json:"thumbnail_format,omitempty"`
	Width         int    `json:"width,omitempty"`
	Height        int    `json:"height,omitempty"`
	SizeBytes     int64  `json:"size_bytes,omitempty"`
	Error         string `json:"error,omitempty"`
}

type Result struct {
	DryRun        bool          `json:"dry_run"`
	Total         int           `json:"total"`
	Generated     int           `json:"generated"`
	Skipped       int           `json:"skipped"`
	WouldGenerate int           `json:"would_generate"`
	WouldSkip     int           `json:"would_skip"`
	Failed        int           `json:"failed"`
	Duration      time.Duration `json:"-"`
	Entries       []Entry       `json:"entries"`
}

type Backfill struct {
	repository Repository
	store      storage.ProductImageFamilyStore
	render     Renderer
	now        func() time.Time
}

func New(repository Repository, store storage.ProductImageFamilyStore) *Backfill {
	return &Backfill{repository: repository, store: store, render: productimage.RenderThumbnail, now: time.Now}
}

func (b *Backfill) Run(ctx context.Context, dryRun bool) (Result, error) {
	started := b.now()
	result := Result{DryRun: dryRun, Entries: make([]Entry, 0)}
	products, err := b.repository.ListProductImages(ctx)
	if err != nil {
		result.Duration = b.now().Sub(started)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return result, ctxErr
		}
		return result, errors.New("list product images")
	}
	result.Total = len(products)
	result.Entries = make([]Entry, 0, len(products))
	for _, product := range products {
		if err := ctx.Err(); err != nil {
			result.Duration = b.now().Sub(started)
			return result, err
		}
		entry := b.process(ctx, product, dryRun)
		result.Entries = append(result.Entries, entry)
		switch entry.Status {
		case StatusGenerated:
			result.Generated++
		case StatusSkipped:
			result.Skipped++
		case StatusWouldGenerate:
			result.WouldGenerate++
		case StatusWouldSkip:
			result.WouldSkip++
		case StatusFailed:
			result.Failed++
		}
	}
	result.Duration = b.now().Sub(started)
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}

func (b *Backfill) process(ctx context.Context, product Product, dryRun bool) Entry {
	entry := Entry{ProductID: product.ID, Reference: product.Reference}
	if product.ImagePath != "" {
		entry.ImageRevision = opaqueImageRevision(product.ImagePath)
	}
	if product.ID <= 0 || product.ImagePath == "" {
		entry.Status, entry.Error = StatusFailed, "invalid_product_image_record"
		return entry
	}
	if _, err := storage.ProductThumbnailKey(product.ImagePath); err != nil {
		entry.Status, entry.Error = StatusFailed, "invalid_product_image_record"
		return entry
	}
	original, err := b.readOriginal(ctx, product.ImagePath)
	if err != nil {
		entry.Status, entry.Error = StatusFailed, err.Error()
		return entry
	}
	originalConfig, _, err := validateImage(original)
	if err != nil {
		entry.Status, entry.Error = StatusFailed, "original_invalid"
		return entry
	}

	metadata, state, inspectError := b.inspectThumbnail(ctx, product.ImagePath, originalConfig)
	if inspectError != "" {
		entry.Status, entry.Error = StatusFailed, inspectError
		return entry
	}
	if state == thumbnailValid {
		entry.withMetadata(metadata)
		if dryRun {
			entry.Status = StatusWouldSkip
		} else {
			entry.Status = StatusSkipped
		}
		return entry
	}

	thumbnail, err := b.render(original)
	if err != nil {
		entry.Status, entry.Error = StatusFailed, "thumbnail_render_failed"
		return entry
	}
	entry.withMetadata(thumbnailMetadata{Format: string(thumbnail.Format), Width: thumbnail.Width, Height: thumbnail.Height, Size: int64(len(thumbnail.Data))})
	if dryRun {
		entry.Status = StatusWouldGenerate
		return entry
	}
	if _, err := b.store.SaveProductThumbnail(ctx, product.ImagePath, bytes.NewReader(thumbnail.Data)); err != nil {
		entry.Status, entry.Error = StatusFailed, "thumbnail_write_failed"
		return entry
	}
	metadata, state, inspectError = b.inspectThumbnail(ctx, product.ImagePath, originalConfig)
	if inspectError != "" || state != thumbnailValid {
		entry.Status, entry.Error = StatusFailed, "thumbnail_validation_failed"
		return entry
	}
	entry.withMetadata(metadata)
	entry.Status = StatusGenerated
	return entry
}

func (b *Backfill) readOriginal(ctx context.Context, key string) ([]byte, error) {
	opened, err := b.store.Open(ctx, key)
	if errors.Is(err, storage.ErrImageNotFound) {
		return nil, errors.New("original_not_found")
	}
	if err != nil {
		return nil, errors.New("original_open_failed")
	}
	data, readErr := readBounded(opened.Content)
	closeErr := opened.Content.Close()
	if errors.Is(readErr, errAssetTooLarge) {
		return nil, errors.New("original_too_large")
	}
	if readErr != nil || closeErr != nil {
		return nil, errors.New("original_read_failed")
	}
	return data, nil
}

type thumbnailState uint8

const (
	thumbnailMissingOrInvalid thumbnailState = iota
	thumbnailValid
)

type thumbnailMetadata struct {
	Format        string
	Width, Height int
	Size          int64
}

func (b *Backfill) inspectThumbnail(ctx context.Context, originalKey string, original image.Config) (thumbnailMetadata, thumbnailState, string) {
	opened, err := b.store.OpenProductThumbnail(ctx, originalKey)
	if errors.Is(err, storage.ErrImageNotFound) {
		return thumbnailMetadata{}, thumbnailMissingOrInvalid, ""
	}
	if err != nil {
		return thumbnailMetadata{}, thumbnailMissingOrInvalid, "thumbnail_open_failed"
	}
	data, readErr := readBounded(opened.Content)
	closeErr := opened.Content.Close()
	if errors.Is(readErr, errAssetTooLarge) {
		return thumbnailMetadata{}, thumbnailMissingOrInvalid, ""
	}
	if readErr != nil || closeErr != nil {
		return thumbnailMetadata{}, thumbnailMissingOrInvalid, "thumbnail_read_failed"
	}
	configuration, format, err := validateImage(data)
	if err != nil || !thumbnailDimensionsCoherent(original, configuration) {
		return thumbnailMetadata{}, thumbnailMissingOrInvalid, ""
	}
	return thumbnailMetadata{Format: format, Width: configuration.Width, Height: configuration.Height, Size: int64(len(data))}, thumbnailValid, ""
}

func validateImage(data []byte) (image.Config, string, error) {
	extension, err := storage.ValidateImage(data)
	if err != nil {
		return image.Config{}, "", err
	}
	configuration, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Config{}, "", err
	}
	format := "png"
	if extension == ".jpg" {
		format = "jpeg"
	}
	return configuration, format, nil
}

func thumbnailDimensionsCoherent(original, thumbnail image.Config) bool {
	if thumbnail.Width <= 0 || thumbnail.Height <= 0 || thumbnail.Width > productimage.ThumbnailMaxDimension || thumbnail.Height > productimage.ThumbnailMaxDimension ||
		thumbnail.Width > original.Width || thumbnail.Height > original.Height {
		return false
	}
	if original.Width <= productimage.ThumbnailMaxDimension && original.Height <= productimage.ThumbnailMaxDimension {
		return thumbnail.Width == original.Width && thumbnail.Height == original.Height
	}
	if thumbnail.Width != productimage.ThumbnailMaxDimension && thumbnail.Height != productimage.ThumbnailMaxDimension {
		return false
	}
	difference := abs(thumbnail.Width*original.Height - thumbnail.Height*original.Width)
	return difference <= max(original.Width, original.Height)
}

func (e *Entry) withMetadata(metadata thumbnailMetadata) {
	e.Format, e.Width, e.Height, e.SizeBytes = metadata.Format, metadata.Width, metadata.Height, metadata.Size
}

var errAssetTooLarge = errors.New("image asset too large")

func readBounded(source io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(source, storage.MaxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > storage.MaxImageBytes {
		return nil, errAssetTooLarge
	}
	return data, nil
}

func opaqueImageRevision(path string) string {
	digest := sha256.Sum256([]byte(path))
	return base64.RawURLEncoding.EncodeToString(digest[:12])
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
