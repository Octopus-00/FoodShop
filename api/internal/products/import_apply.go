package products

import (
	"context"
	"crypto/sha256"
	"errors"
)

var ErrProductImportIdempotencyConflict = errors.New("product import idempotency conflict")

type ProductImportV2Command struct {
	Document       ProductImportDocument
	AdminUserID    int64
	IdempotencyKey string
	RequestSHA256  [sha256.Size]byte
}

type productImportMutationRepository interface {
	ApplyProductImport(context.Context, ProductImportDocument) (ProductImportPlan, error)
}

type productImportV2MutationRepository interface {
	ApplyProductImportV2(context.Context, ProductImportV2Command) (ProductImportPlan, error)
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

func (s *Service) ImportProductsV2(ctx context.Context, command ProductImportV2Command) (ProductImportPlan, error) {
	// Le repository revalide le plan sous transaction. L'idempotence appartient à
	// l'espace (Admin, clé) et l'empreinte distingue replay exact et conflit.
	if command.Document.SchemaVersion != 2 || validateProductImportExecutionIdentity(command.AdminUserID, command.IdempotencyKey) != nil {
		return ProductImportPlan{}, errInvalidProductImportExecution
	}
	repository, ok := s.repository.(productImportV2MutationRepository)
	if !ok {
		return ProductImportPlan{}, serviceError("import products V2 dependencies", errors.New("product import V2 mutation repository unavailable"))
	}
	plan, err := repository.ApplyProductImportV2(ctx, command)
	if err != nil {
		if errors.Is(err, ErrProductImportIdempotencyConflict) {
			return ProductImportPlan{}, ErrProductImportIdempotencyConflict
		}
		return ProductImportPlan{}, mapServiceError("import products V2", err)
	}
	return plan, nil
}
