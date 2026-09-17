import { checkoutRequestFromCart } from './checkout-api.mapper';
import { CartLine } from '../models/cart.models';

describe('checkoutRequestFromCart', () => {
  it('keeps the historical null Company context for Individual and Company accounts', () => {
    expect(checkoutRequestFromCart([line('7', '2')])).toEqual({
      company_id: null,
      items: [{ product_id: '7', quantity: '2' }],
    });
  });

  it('includes the exact Employee Company context in the logical payload', () => {
    expect(
      checkoutRequestFromCart([line('9007199254740993', '3')], '9223372036854775807'),
    ).toEqual({
      company_id: '9223372036854775807',
      items: [{ product_id: '9007199254740993', quantity: '3' }],
    });
  });

  it('sends an integer package quantity without weight or client financial totals', () => {
    const request = checkoutRequestFromCart([line('7', '2')]);
    expect(request).toEqual({
      company_id: null,
      items: [{ product_id: '7', quantity: '2' }],
    });
    expect('total_ht_cents' in request).toBeFalse();
    expect('total_ttc_cents' in request).toBeFalse();
    expect('weight_kg' in request.items[0]).toBeFalse();
  });
});

function line(productId: string, quantity: string): CartLine {
  return {
    productId,
    reference: `REF-${productId}`,
    name: `Produit ${productId}`,
    unit: 'KG',
    weightKg: '1.500',
    quantity,
    imageUrl: `/catalog/products/${productId}/image`,
    effectiveNetCents: 450,
    effectiveGrossCents: 486,
    isPromotional: false,
  };
}
