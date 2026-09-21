package products

import (
	"context"
	"errors"
)

type productImportMutationRepository interface {
	ApplyProductImport(context.Context, ProductImportDocument) (ProductImportPlan, error)
}

// ImportProducts partage le document et le moteur de planification du dry-run.
// La couche repository ajoute seulement les verrous, les écritures et le commit.
func (s *Service) ImportProducts(ctx context.Context, document ProductImportDocument) (ProductImportPlan, error) {
	repository, ok := s.repository.(productImportMutationRepository)
	if !ok {
		return ProductImportPlan{}, serviceError("import products dependencies", errors.New("product import mutation repository unavailable"))
	}
	plan, err := repository.ApplyProductImport(ctx, document)
	if err != nil {
		return ProductImportPlan{}, mapServiceError("import products", err)
	}
	return plan, nil
}
