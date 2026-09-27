import { CatalogAudience } from '../shared/catalog-audience';

// Une promotion est une ressource distincte : le prix normal reste porté par le produit.
export type AdminPromotionStatus = 'EFFECTIVE' | 'SCHEDULED' | 'EXPIRED' | 'INACTIVE';
export type AdminPromotionListStatus = 'NONE' | AdminPromotionStatus;

export interface AdminPromotionDto {
  promotion_id: string;
  product_id: string;
  reference: string;
  product_name: string;
  normal_price_net_cents: number;
  promotional_price_net_cents: number;
  minimum_quantity: number | null;
  active: boolean;
  starts_at: string | null;
  ends_at: string | null;
  status: AdminPromotionStatus;
  effective: boolean;
  created_at: string;
  updated_at: string;
}

export interface AdminPromotion {
  id: string;
  productId: string;
  reference: string;
  productName: string;
  normalPriceCents: number;
  promotionalPriceCents: number;
  minimumQuantity: number | null;
  active: boolean;
  startsAt: Date | null;
  endsAt: Date | null;
  status: AdminPromotionStatus;
  effective: boolean;
  createdAt: Date;
  updatedAt: Date;
}

export interface AdminPromotionListItemDto {
  promotion_id: string | null;
  product_id: string;
  reference: string;
  product_name: string;
  category_name: string;
  subcategory_name: string;
  normal_price_net_cents: number;
  promotional_price_net_cents: number | null;
  minimum_quantity: number | null;
  active: boolean | null;
  starts_at: string | null;
  ends_at: string | null;
  status: AdminPromotionListStatus;
  effective: boolean;
  created_at: string | null;
  updated_at: string | null;
}

export interface AdminPromotionListItem {
  productId: string;
  reference: string;
  productName: string;
  categoryName: string;
  subcategoryName: string;
  normalPriceCents: number;
  promotion: AdminPromotion | null;
}

export interface AdminPromotionPageDto {
  items: AdminPromotionListItemDto[];
  page: number;
  limit: number;
  total: string;
}
export interface AdminPromotionPage {
  items: AdminPromotionListItem[];
  page: number;
  limit: number;
  total: bigint;
}
export interface AdminPromotionQuery {
  page: number;
  limit: number;
  search: string;
  status: '' | AdminPromotionListStatus;
  customerType?: CatalogAudience;
}
// Le serveur demeure responsable des chevauchements, des dates et de la cohérence avec le prix normal.
export interface AdminPromotionWrite {
  productId?: string;
  promotionalPriceNetCents: number;
  minimumQuantity: number | null;
  active: boolean;
  startsAt: string | null;
  endsAt: string | null;
}
