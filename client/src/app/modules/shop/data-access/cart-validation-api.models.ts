import { CatalogProductDto } from './catalog-api.models';

// La validation transporte uniquement l'identité et la quantité choisies ; les produits retournés
// portent les données Catalogue autoritaires à réappliquer au panier.
export interface CartValidationItemDto {
  readonly product_id: string;
  readonly quantity: string;
}

export interface CartValidationRequestDto {
  readonly items: readonly CartValidationItemDto[];
}

export interface CartValidationResponseDto {
  readonly items: readonly CatalogProductDto[];
  readonly unavailable_product_ids: readonly string[];
}
