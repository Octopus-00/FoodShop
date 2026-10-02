import { CatalogProductUnit } from '../models/catalog.models';

// Les DTO reproduisent la forme JSON et son snake_case. Le mapper les traduit en
// modèles camelCase adaptés aux composants sans modifier les valeurs exactes reçues.
export interface CatalogSubcategoryDto {
  readonly id: string;
  readonly name: string;
}

export interface CatalogCategoryDto {
  readonly id: string;
  readonly name: string;
  readonly icon_key: string;
  readonly subcategories: readonly CatalogSubcategoryDto[];
}

export interface CatalogCategoriesResponseDto {
  readonly categories: readonly CatalogCategoryDto[];
}

export interface CatalogPriceDto {
  readonly normal_net_cents: number;
  readonly effective_net_cents: number;
  readonly normal_gross_cents: number;
  readonly effective_gross_cents: number;
  readonly vat_rate: string;
  readonly is_promotional: boolean;
}

export interface CatalogPromotionOfferDto {
  readonly minimum_quantity: number;
  readonly final_net_cents: number;
  readonly final_gross_cents: number;
}

export interface CatalogProductDto {
  readonly id: string;
  readonly reference: string;
  readonly name: string;
  readonly detail: string | null;
  readonly category_id: string;
  readonly subcategory_id: string;
  readonly price: CatalogPriceDto;
  readonly promotion_offer: CatalogPromotionOfferDto | null;
  readonly unit: CatalogProductUnit;
  readonly unit_quantity: string | null;
  readonly unit_content_value: string | null;
  readonly unit_content_unit: CatalogProductUnit | null;
  readonly weight_kg: string | null;
  readonly origin: string | null;
  readonly available: boolean;
  readonly image_url: string;
  readonly thumbnail_url: string | null;
  readonly has_image: boolean;
}

export interface CatalogProductsResponseDto {
  readonly items: readonly CatalogProductDto[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}
