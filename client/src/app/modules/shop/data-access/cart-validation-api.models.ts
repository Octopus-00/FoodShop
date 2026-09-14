import { CatalogProductDto } from './catalog-api.models';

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
