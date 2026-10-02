import {
  catalogCategoriesFromDto,
  catalogProductPageFromDto,
} from './catalog-api.mapper';
import { CatalogCategoriesResponseDto, CatalogProductsResponseDto } from './catalog-api.models';

describe('Catalog API mapper', () => {
  it('maps categories into new structures without converting BIGINT IDs', () => {
    const source: CatalogCategoriesResponseDto = Object.freeze({
      categories: Object.freeze([
        Object.freeze({
          id: '9007199254740993',
          name: 'Épicerie',
          icon_key: 'grocery',
          subcategories: Object.freeze([
            Object.freeze({ id: '9223372036854775807', name: 'Produits frais' }),
          ]),
        }),
      ]),
    });

    const result = catalogCategoriesFromDto(source);

    expect(result).toEqual([
      {
        id: '9007199254740993',
        name: 'Épicerie',
        iconKey: 'grocery',
        subcategories: [{ id: '9223372036854775807', name: 'Produits frais' }],
      },
    ]);
    expect(result as unknown).not.toBe(source.categories as unknown);
    expect(result[0].subcategories).not.toBe(source.categories[0].subcategories);
    expect(source.categories[0].id).toBe('9007199254740993');
  });

  it('maps the complete product wire contract without losing exact values', () => {
    const source: CatalogProductsResponseDto = Object.freeze({
      items: Object.freeze([
        Object.freeze({
          id: '9007199254740993',
          reference: 'REF-ÉTÉ',
          name: 'Produit',
          detail: 'Détail',
          category_id: '9223372036854775806',
          subcategory_id: '9223372036854775807',
          price: Object.freeze({
            normal_net_cents: 2147483000,
            effective_net_cents: 2000000000,
            normal_gross_cents: 23622105369,
            effective_gross_cents: 22000000000,
            vat_rate: '8.10',
            is_promotional: true,
          }),
					promotion_offer: null,
          unit: 'KG',
          unit_quantity: '1.250',
          unit_content_value: '0.375',
          unit_content_unit: 'KG',
          weight_kg: '2.125',
          origin: 'Suisse',
          available: true,
          image_url: '/catalog/products/9007199254740993/image?v=Original_A-1',
          thumbnail_url: '/catalog/products/9007199254740993/image/320?v=Thumb_B-2',
          has_image: true,
        }),
      ]),
      page: 2,
      limit: 40,
      total: '9223372036854775807',
    });

    const result = catalogProductPageFromDto(source);

    expect(result).toEqual({
      items: [
        {
          id: '9007199254740993',
          reference: 'REF-ÉTÉ',
          name: 'Produit',
          detail: 'Détail',
          categoryId: '9223372036854775806',
          subcategoryId: '9223372036854775807',
          price: {
            normalNetCents: 2147483000,
            effectiveNetCents: 2000000000,
            normalGrossCents: 23622105369,
            effectiveGrossCents: 22000000000,
            vatRate: '8.10',
            isPromotional: true,
          },
					promotionOffer: null,
          unit: 'KG',
          unitQuantity: '1.250',
          unitContentValue: '0.375',
          unitContentUnit: 'KG',
          weightKg: '2.125',
          origin: 'Suisse',
          available: true,
          imageUrl: '/api/catalog/products/9007199254740993/image?v=Original_A-1',
          thumbnailUrl: '/api/catalog/products/9007199254740993/image/320?v=Thumb_B-2',
          hasImage: true,
        },
      ],
      page: 2,
      limit: 40,
      total: '9223372036854775807',
    });
    expect(source.total).toBe('9223372036854775807');
    expect(Object.is(result.items, source.items)).toBeFalse();
  });

  it('preserves empty arrays, null fields, and a total above Number.MAX_SAFE_INTEGER', () => {
    const empty = catalogCategoriesFromDto({ categories: [] });
    expect(empty).toEqual([]);

    const result = catalogProductPageFromDto({
      items: [
        {
          id: '1', reference: 'NULL', name: 'Nullable', detail: null,
          category_id: '2', subcategory_id: '3',
          price: { normal_net_cents: 1, effective_net_cents: 1, normal_gross_cents: 1,
            effective_gross_cents: 1, vat_rate: '2.60', is_promotional: false },
					promotion_offer: null,
          unit: 'PIECE', unit_quantity: null, unit_content_value: null,
          unit_content_unit: null, weight_kg: null, origin: null, available: false,
          image_url: '/catalog/products/1/image',
          thumbnail_url: null,
          has_image: false,
        },
      ],
      page: 1,
      limit: 40,
      total: '9007199254740993',
    });

    expect(result.total).toBe('9007199254740993');
    expect(result.items[0].detail).toBeNull();
    expect(result.items[0].unitQuantity).toBeNull();
    expect(result.items[0].unitContentUnit).toBeNull();
    expect(result.items[0].origin).toBeNull();
    expect(result.items[0].thumbnailUrl).toBeNull();
    expect(result.items[0].hasImage).toBeFalse();
  });

  for (const has_image of [undefined, null, 0, 1, 'true']) {
    it(`rejects invalid has_image ${String(has_image)}`, () => {
      const source = productDto({
        has_image,
      } as Partial<CatalogProductsResponseDto['items'][number]>);
      expect(() =>
        catalogProductPageFromDto({ items: [source], page: 1, limit: 40, total: '1' }),
      ).toThrowError(TypeError, 'Invalid catalog product image availability');
    });
  }

	it('maps a threshold offer separately from the currently applicable price', () => {
		const source = productDto({
			unit: 'KG',
			price: { normal_net_cents: 3500, effective_net_cents: 3500, normal_gross_cents: 3784,
				effective_gross_cents: 3784, vat_rate: '8.10', is_promotional: false },
			promotion_offer: { minimum_quantity: 3, final_net_cents: 3150, final_gross_cents: 3405 },
		});
		const product = catalogProductPageFromDto({ items: [source], page: 1, limit: 40, total: '1' }).items[0];
		expect(product.price.effectiveNetCents).toBe(3500);
		expect(product.price.isPromotional).toBeFalse();
		expect(product.promotionOffer).toEqual({ minimumQuantity: 3, finalNetCents: 3150, finalGrossCents: 3405 });
	});

	for (const promotion_offer of [
		{ minimum_quantity: 0, final_net_cents: 3150, final_gross_cents: 3405 },
		{ minimum_quantity: 1.5, final_net_cents: 3150, final_gross_cents: 3405 },
		{ minimum_quantity: 3, final_net_cents: 0, final_gross_cents: 3405 },
		{ minimum_quantity: 3, final_net_cents: 3500, final_gross_cents: 3784 },
	]) {
		it('rejects an incoherent threshold offer', () => {
			expect(() => catalogProductPageFromDto({
				items: [productDto({ promotion_offer })], page: 1, limit: 40, total: '1',
			})).toThrowError(TypeError);
		});
	}
});

function productDto(overrides: Partial<CatalogProductsResponseDto['items'][number]> = {}): CatalogProductsResponseDto['items'][number] {
	return {
		id: '1', reference: 'REF', name: 'Produit', detail: null, category_id: '2', subcategory_id: '3',
		price: { normal_net_cents: 3500, effective_net_cents: 3500, normal_gross_cents: 3784,
			effective_gross_cents: 3784, vat_rate: '8.10', is_promotional: false },
		promotion_offer: null, unit: 'KG', unit_quantity: null, unit_content_value: null,
		unit_content_unit: null, weight_kg: '1.500', origin: null, available: true,
		image_url: '/catalog/products/1/image', thumbnail_url: '/catalog/products/1/image/320',
		has_image: true, ...overrides,
	};
}
