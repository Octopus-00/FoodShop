// Le mapper constitue la frontière de confiance entre les enveloppes JSON et le modèle Admin typé.
import {
  AdminPromotion,
  AdminPromotionDto,
  AdminPromotionListItem,
  AdminPromotionListItemDto,
  AdminPromotionPage,
  AdminPromotionPageDto,
  AdminPromotionStatus,
} from './admin-promotions-api.models';

const idPattern = /^[1-9]\d*$/;
const statuses = new Set<AdminPromotionStatus>(['EFFECTIVE', 'SCHEDULED', 'EXPIRED', 'INACTIVE']);

export function mapAdminPromotion(value: AdminPromotionDto): AdminPromotion {
  return mapPromotionFields(value);
}

export function mapAdminPromotionPage(value: AdminPromotionPageDto): AdminPromotionPage {
  if (!Array.isArray(value.items) || !Number.isInteger(value.page) || value.page < 1 ||
      !Number.isInteger(value.limit) || value.limit < 1 || !/^\d+$/.test(value.total)) {
    throw new Error('Invalid promotion page');
  }
  return { items: value.items.map(mapAdminPromotionListItem), page: value.page, limit: value.limit, total: BigInt(value.total) };
}

export function mapAdminPromotionListItem(value: AdminPromotionListItemDto): AdminPromotionListItem {
  if (!idPattern.test(value.product_id) || typeof value.reference !== 'string' || typeof value.product_name !== 'string' ||
      typeof value.category_name !== 'string' || typeof value.subcategory_name !== 'string' ||
      !Number.isInteger(value.normal_price_net_cents) || value.normal_price_net_cents <= 0) {
    throw new Error('Invalid promotion product');
  }
  const common = {
    productId: value.product_id,
    reference: value.reference,
    productName: value.product_name,
    categoryName: value.category_name,
    subcategoryName: value.subcategory_name,
    normalPriceCents: value.normal_price_net_cents,
  };
  if (value.status === 'NONE') {
    if (value.promotion_id !== null || value.promotional_price_net_cents !== null || value.minimum_quantity !== null || value.active !== null ||
        value.starts_at !== null || value.ends_at !== null || value.created_at !== null || value.updated_at !== null || value.effective) {
      throw new Error('Invalid absent promotion');
    }
    return { ...common, promotion: null };
  }
  if (value.promotion_id === null || value.promotional_price_net_cents === null || value.active === null ||
      value.created_at === null || value.updated_at === null) {
    throw new Error('Invalid configured promotion');
  }
  return { ...common, promotion: mapPromotionFields({
    promotion_id: value.promotion_id,
    product_id: value.product_id,
    reference: value.reference,
    product_name: value.product_name,
    normal_price_net_cents: value.normal_price_net_cents,
    promotional_price_net_cents: value.promotional_price_net_cents,
    minimum_quantity: value.minimum_quantity,
    active: value.active,
    starts_at: value.starts_at,
    ends_at: value.ends_at,
    status: value.status,
    effective: value.effective,
    created_at: value.created_at,
    updated_at: value.updated_at,
  }) };
}

function mapPromotionFields(value: AdminPromotionDto): AdminPromotion {
  if (!idPattern.test(value.promotion_id) || !idPattern.test(value.product_id) || !statuses.has(value.status) ||
      !Number.isInteger(value.normal_price_net_cents) || value.normal_price_net_cents <= 0 ||
      !Number.isInteger(value.promotional_price_net_cents) || value.promotional_price_net_cents <= 0 ||
      value.promotional_price_net_cents >= value.normal_price_net_cents || typeof value.active !== 'boolean' ||
      !(value.minimum_quantity === null || Number.isInteger(value.minimum_quantity) && value.minimum_quantity > 0) ||
      typeof value.effective !== 'boolean') {
    throw new Error('Invalid promotion');
  }
  return {
    id: value.promotion_id,
    productId: value.product_id,
    reference: value.reference,
    productName: value.product_name,
    normalPriceCents: value.normal_price_net_cents,
    promotionalPriceCents: value.promotional_price_net_cents,
    minimumQuantity: value.minimum_quantity,
    active: value.active,
    startsAt: mapDate(value.starts_at),
    endsAt: mapDate(value.ends_at),
    status: value.status,
    effective: value.effective,
    createdAt: mapRequiredDate(value.created_at),
    updatedAt: mapRequiredDate(value.updated_at),
  };
}

function mapDate(value: string | null): Date | null {
  return value === null ? null : mapRequiredDate(value);
}

function mapRequiredDate(value: string): Date {
  const date = new Date(value);
  if (typeof value !== 'string' || Number.isNaN(date.getTime())) throw new Error('Invalid promotion date');
  return date;
}
