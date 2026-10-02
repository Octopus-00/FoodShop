package catalog

import (
	"context"
	"errors"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/products"
	"foodshop/api/internal/storage"
)

type VisibleImagePathFinder interface {
	FindVisibleProductImagePath(context.Context, catalogaudience.Audience, int64) (*string, error)
}

// ImageService vérifie d'abord la visibilité via le Service Catalogue, puis
// ouvre l'image avec la primitive partagée du domaine Products.
type ImageService struct {
	paths       VisibleImagePathFinder
	store       storage.ImageStore
	familyStore storage.ProductImageFamilyStore
	logger      Logger
}

type Logger interface {
	Printf(string, ...any)
}

func NewImageService(paths VisibleImagePathFinder, store storage.ImageStore, logger ...Logger) *ImageService {
	service := &ImageService{paths: paths, store: store}
	service.familyStore, _ = store.(storage.ProductImageFamilyStore)
	if len(logger) > 0 {
		service.logger = logger[0]
	}
	return service
}

func (s *ImageService) GetThumbnail(ctx context.Context, audience catalogaudience.Audience, productID int64) (products.ProductImage, error) {
	path, err := s.paths.FindVisibleProductImagePath(ctx, audience, productID)
	if err != nil {
		return products.ProductImage{}, err
	}
	if path == nil {
		return products.OpenProductImage(ctx, s.store, nil)
	}
	if s.familyStore == nil {
		return products.ProductImage{}, serviceError("open product thumbnail", errors.New("product image family store unavailable"))
	}
	image, err := products.OpenProductThumbnail(ctx, s.familyStore, *path)
	if errors.Is(err, storage.ErrImageNotFound) {
		if s.logger != nil {
			s.logger.Printf("catalog_thumbnail_fallback product_id=%d reason=thumbnail_not_found", productID)
		}
		image, err = products.OpenProductThumbnailFallback(ctx, s.store, *path)
	}
	if err != nil {
		return products.ProductImage{}, serviceError("open product thumbnail", err)
	}
	return image, nil
}

func (s *ImageService) GetImage(ctx context.Context, audience catalogaudience.Audience, productID int64) (products.ProductImage, error) {
	path, err := s.paths.FindVisibleProductImagePath(ctx, audience, productID)
	if err != nil {
		return products.ProductImage{}, err
	}
	image, err := products.OpenProductImage(ctx, s.store, path)
	if err != nil {
		return products.ProductImage{}, serviceError("open product image", err)
	}
	return image, nil
}
