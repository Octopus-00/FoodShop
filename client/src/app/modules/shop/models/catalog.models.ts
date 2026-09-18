export type CatalogProductUnit =
  | 'KG'
  | 'G'
  | 'L'
  | 'ML'
  | 'PIECE'
  | 'BOUTEILLE'
  | 'COLIS';

export interface CatalogSubcategory {
  readonly id: string;
  readonly name: string;
}

export interface CatalogCategory {
  readonly id: string;
  readonly name: string;
  readonly subcategories: readonly CatalogSubcategory[];
}

export interface CatalogPrice {
  readonly normalNetCents: number;
  readonly effectiveNetCents: number;
  readonly normalGrossCents: number;
  readonly effectiveGrossCents: number;
  readonly vatRate: string;
  readonly isPromotional: boolean;
}

export interface CatalogPromotionOffer {
  readonly minimumQuantity: number;
  readonly finalNetCents: number;
  readonly finalGrossCents: number;
}

export interface CatalogProduct {
  readonly id: string;
  readonly reference: string;
  readonly name: string;
  readonly detail: string | null;
  readonly categoryId: string;
  readonly subcategoryId: string;
  readonly price: CatalogPrice;
  readonly promotionOffer?: CatalogPromotionOffer | null;
  readonly unit: CatalogProductUnit;
  readonly unitQuantity: string | null;
  readonly unitContentValue: string | null;
  readonly unitContentUnit: CatalogProductUnit | null;
  readonly weightKg: string | null;
  readonly origin: string | null;
  readonly available: boolean;
  readonly imageUrl: string;
  readonly hasImage: boolean;
}

export interface CatalogProductPage {
  readonly items: readonly CatalogProduct[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}

export interface CatalogProductQuery {
	readonly companyId?: string;
  readonly categoryId?: string;
  readonly subcategoryId?: string;
  readonly query?: string;
  readonly page?: number;
  readonly limit?: number;
}
