import { CartLine } from '../models/cart.models';
import {
  cartValidationRequestFromLines,
  cartValidationResultFromDto,
} from './cart-validation-api.mapper';

describe('Cart validation API mapper', () => {
  it('sends only exact product IDs and quantity strings', () => {
    const line = cartLine('9007199254740993', '2');
    expect(cartValidationRequestFromLines([line])).toEqual({
      items: [{ product_id: '9007199254740993', quantity: '2' }],
    });
  });

  it('maps current prices without converting BIGINT IDs', () => {
    const result = cartValidationResultFromDto({
      items: [wireProduct('9007199254740993', 800, true)],
      unavailable_product_ids: ['9223372036854775807'],
    });
    expect(result.products[0].id).toBe('9007199254740993');
    expect(result.products[0].price.effectiveNetCents).toBe(800);
    expect(result.products[0].price.isPromotional).toBeTrue();
    expect(result.products[0].imageUrl).toBe('/api/catalog/products/9007199254740993/image');
    expect(result.products[0].thumbnailUrl).toBeNull();
    expect(result.unavailableProductIds).toEqual(['9223372036854775807']);
  });

  it('accepts and maps the production cart product shape with thumbnail_url', () => {
    const result = cartValidationResultFromDto({
      items: [wireProduct('70', 595, false, {
        reference: 'P000070',
        name: 'BASHAN HARICOTS BLANC SECS 1KG',
        price: {
          normal_net_cents: 595, effective_net_cents: 595,
          normal_gross_cents: 610, effective_gross_cents: 610,
          vat_rate: '2.60', is_promotional: false,
        },
        unit: 'PIECE', unit_quantity: '1.000', unit_content_value: '1.000',
        unit_content_unit: 'KG', weight_kg: '1.000', available: true,
        image_url: '/catalog/products/70/image?v=Original_Revision-1',
        thumbnail_url: '/catalog/products/70/image/320?v=Thumbnail_Revision-1',
      })],
      unavailable_product_ids: [],
    });

    expect(result.products[0].reference).toBe('P000070');
    expect(result.products[0].price.effectiveNetCents).toBe(595);
    expect(result.products[0].price.vatRate).toBe('2.60');
    expect(result.products[0].available).toBeTrue();
    expect(result.products[0].imageUrl).toBe(
      '/api/catalog/products/70/image?v=Original_Revision-1',
    );
    expect(result.products[0].thumbnailUrl).toBe(
      '/api/catalog/products/70/image/320?v=Thumbnail_Revision-1',
    );
  });

  it('accepts an explicit null thumbnail_url', () => {
    const result = cartValidationResultFromDto({
      items: [wireProduct('1', 800, true, { thumbnail_url: null })],
      unavailable_product_ids: [],
    });

    expect(result.products[0].thumbnailUrl).toBeNull();
  });

  for (const thumbnail_url of [42, true, {}, []]) {
    it(`rejects invalid thumbnail_url ${JSON.stringify(thumbnail_url)}`, () => {
      expect(() => cartValidationResultFromDto({
        items: [wireProduct('1', 800, true, { thumbnail_url })],
        unavailable_product_ids: [],
      })).toThrowError(TypeError, 'Invalid cart product fields');
    });
  }

  for (const invalid of [
    null,
    { items: [], unavailable_product_ids: [1] },
    { items: [wireProduct('01', 800, true)], unavailable_product_ids: [] },
    { items: [wireProduct('1', 800, true)], unavailable_product_ids: ['1'] },
    { items: [{ ...wireProduct('1', 800, true), unexpected_field: true }], unavailable_product_ids: [] },
		{ items: [{ ...wireProduct('1', 800, true), promotion_offer: { minimum_quantity: 0, final_net_cents: 700, final_gross_cents: 757 } }], unavailable_product_ids: [] },
  ]) {
    it('rejects a malformed or ambiguous response', () => {
      expect(() => cartValidationResultFromDto(invalid)).toThrowError(TypeError);
    });
  }
});

function cartLine(productId: string, quantity: string): CartLine {
  return {
    productId, reference: 'P000001', name: 'Produit', unit: 'KG', weightKg: '1.000', quantity,
    imageUrl: `/catalog/products/${productId}/image`, effectiveNetCents: 1000,
    effectiveGrossCents: 1081, isPromotional: false,
  };
}

function wireProduct(
  id: string,
  effectiveNetCents: number,
  promotional: boolean,
  overrides: Record<string, unknown> = {},
): object {
  return {
    id, reference: 'P000001', name: 'Produit', detail: null, category_id: '2',
    subcategory_id: '3',
    price: {
      normal_net_cents: 1000, effective_net_cents: effectiveNetCents,
      normal_gross_cents: 1081, effective_gross_cents: 865,
      vat_rate: '8.10', is_promotional: promotional,
    },
		promotion_offer: null,
    unit: 'KG', unit_quantity: null, unit_content_value: null, unit_content_unit: null,
    weight_kg: null, origin: null, available: true,
    image_url: `/catalog/products/${id}/image`,
    has_image: true,
    ...overrides,
  };
}
