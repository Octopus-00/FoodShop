package catalog

import (
	"context"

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
	paths VisibleImagePathFinder
	store storage.ImageStore
}

func NewImageService(paths VisibleImagePathFinder, store storage.ImageStore) *ImageService {
	return &ImageService{paths: paths, store: store}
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
