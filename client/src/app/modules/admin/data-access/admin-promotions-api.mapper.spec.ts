import { mapAdminPromotionListItem } from './admin-promotions-api.mapper';
import { AdminPromotionListItemDto } from './admin-promotions-api.models';

describe('Admin promotions list mapper', () => {
  it('maps standard and threshold promotions', () => {
    const standard = configuredPromotion(null);
    const threshold = configuredPromotion(3);
    expect(mapAdminPromotionListItem(standard).promotion?.minimumQuantity).toBeNull();
    expect(mapAdminPromotionListItem(threshold).promotion?.minimumQuantity).toBe(3);
  });

  it('rejects an invalid threshold', () => {
    expect(() => mapAdminPromotionListItem(configuredPromotion(0))).toThrow();
  });

  it('maps an absent promotion only when every promotion field is null', () => {
    const result = mapAdminPromotionListItem(withoutPromotion());
    expect(result.productId).toBe('9007199254740993');
    expect(result.promotion).toBeNull();
  });

  it('rejects an inconsistent absent promotion', () => {
    expect(() => mapAdminPromotionListItem({ ...withoutPromotion(), promotion_id: '7' })).toThrow();
  });

  it('rejects an unknown status', () => {
    const value = withoutPromotion() as unknown as { status: string };
    value.status = 'UNKNOWN';
    expect(() => mapAdminPromotionListItem(value as AdminPromotionListItemDto)).toThrow();
  });
});

function configuredPromotion(minimumQuantity: number | null): AdminPromotionListItemDto {
  return {
    ...withoutPromotion(),
    promotion_id: '7',
    promotional_price_net_cents: 400,
    minimum_quantity: minimumQuantity,
    active: true,
    status: 'EFFECTIVE',
    effective: true,
    created_at: '2026-09-01T00:00:00Z',
    updated_at: '2026-09-01T00:00:00Z',
  };
}

function withoutPromotion(): AdminPromotionListItemDto {
  return {
    promotion_id: null,
    product_id: '9007199254740993',
    reference: 'P000001',
    product_name: 'Produit',
    category_name: 'Épicerie',
    subcategory_name: 'Standard',
    normal_price_net_cents: 500,
    promotional_price_net_cents: null,
    minimum_quantity: null,
    active: null,
    starts_at: null,
    ends_at: null,
    status: 'NONE',
    effective: false,
    created_at: null,
    updated_at: null,
  };
}
