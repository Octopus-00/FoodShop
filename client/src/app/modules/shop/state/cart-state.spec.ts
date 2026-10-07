import { TestBed } from '@angular/core/testing';

import { CatalogProduct, CatalogProductUnit } from '../models/catalog.models';
import { roundExactToFiveCents } from '../models/cart-money';
import { CART_LOCAL_STORAGE } from '../data-access/cart-storage';
import { CartState } from './cart-state';

// MemoryStorage isolates every example, while binding keys prove that persisted carts never leak between users, catalogues or Companies.
describe('CartState', () => {
  let cart: CartState;
  let browserStorage: MemoryStorage;

  beforeEach(() => {
    browserStorage = new MemoryStorage();
    TestBed.configureTestingModule({
      providers: [{ provide: CART_LOCAL_STORAGE, useValue: browserStorage }],
    });
    cart = TestBed.inject(CartState);
    cart.attachUser('42');
  });

  it('starts empty', () => {
    expect(cart.lines()).toEqual([]);
    expect(cart.lineCount()).toBe(0);
    expect(cart.isEmpty()).toBeTrue();
    expect(cart.totalNetCents()).toBe(0n);
  });

  it('computes one exact HT line total', () => {
    cart.setQuantity(withNetPrice(product('1'), 415), '3');
    expect(cart.totalNetCents()).toBe(1245n);
  });

  it('sums several HT line bases before one cash rounding', () => {
    cart.setQuantity(withNetPrice(product('1'), 415), '2');
    cart.setQuantity(withNetPrice(product('2'), 495), '2');
    cart.setQuantity(withNetPrice(product('3'), 2295), '3');
    expect(cart.totalNetCents()).toBe(8705n);
  });

  it('keeps totals above Number.MAX_SAFE_INTEGER exact', () => {
    const netCents = Number.MAX_SAFE_INTEGER;
    cart.setQuantity(withNetPrice(product('1'), netCents), '999999999');
    expect(cart.totalNetCents()).toBe(
      roundExactToFiveCents(BigInt(netCents) * 999999999n * 1000n),
    );
  });

  it('recomputes the total after update, remove and clear', () => {
    cart.setQuantity(withNetPrice(product('1'), 415), '2');
    cart.setQuantity(withNetPrice(product('2'), 495), '1');
    expect(cart.totalNetCents()).toBe(1325n);

    cart.setExistingQuantity('1', '5');
    expect(cart.totalNetCents()).toBe(2570n);

    cart.remove('2');
    expect(cart.totalNetCents()).toBe(2075n);

    cart.clear();
    expect(cart.totalNetCents()).toBe(0n);
  });

  it('adds an exact minimal snapshot without storing the complete product', () => {
    const source = product('9007199254740993', 'KG', true);

    expect(cart.setQuantity(source, '12')).toEqual({ ok: true });

    expect(cart.lines()).toEqual([
      {
        productId: '9007199254740993',
        reference: 'REF-9007199254740993',
        name: 'Produit 9007199254740993',
        unit: 'KG',
        weightKg: '1.000',
        quantity: '12',
        imageUrl: '/catalog/products/9007199254740993/image',
        thumbnailUrl: '/catalog/products/9007199254740993/image/320',
        effectiveNetCents: 450,
        effectiveGrossCents: 486,
        isPromotional: true,
      },
    ]);
    expect(cart.lineCount()).toBe(1);
    expect(cart.isEmpty()).toBeFalse();
  });

  it('updates the same product in place and keeps its original order', () => {
    const first = product('1');
    const second = product('2');
    const third = product('3');
    cart.setQuantity(first, '1');
    cart.setQuantity(second, '1');
    cart.setQuantity(third, '1');

    expect(cart.setQuantity({ ...second, name: 'Produit actualisé' }, '2')).toEqual({ ok: true });

    expect(cart.lines().map((line) => line.productId)).toEqual(['1', '2', '3']);
    expect(cart.lineFor('2')?.quantity).toBe('2');
    expect(cart.lineFor('2')?.name).toBe('Produit actualisé');
    expect(cart.lineCount()).toBe(3);
  });

  it('removes a present product and treats an absent product as a no-op', () => {
    cart.setQuantity(product('1'), '1');
    cart.setQuantity(product('2'), '1');
    cart.setQuantity(product('3'), '1');
    cart.remove('2');
    const afterRemoval = cart.lines();

    cart.remove('absent');

    expect(cart.lines()).toBe(afterRemoval);
    expect(cart.lines().map((line) => line.productId)).toEqual(['1', '3']);
    expect(cart.lineFor('2')).toBeNull();
  });

  for (const zero of ['0', '00', '000']) {
    it(`uses the valid zero ${zero} as a removal`, () => {
      const source = product('1');
      cart.setQuantity(source, '1');

      expect(cart.setQuantity(source, zero)).toEqual({ ok: true });
      expect(cart.lines()).toEqual([]);
    });
  }

  it('removes an existing line with zero without persisting a zero quantity', () => {
    cart.setQuantity(product('1'), '2');
    cart.setQuantity(product('2'), '4');

    expect(cart.setExistingQuantity('1', '0')).toEqual({ ok: true });
    expect(cart.lineFor('1')).toBeNull();
    expect(cart.lineFor('2')?.quantity).toBe('4');
    expect(storedLines(browserStorage, '42')).toEqual([
      jasmine.objectContaining({ productId: '2', quantity: '4' }),
    ]);

    expect(cart.setExistingQuantity('2', '000')).toEqual({ ok: true });
    expect(cart.isEmpty()).toBeTrue();
    expect(browserStorage.getItem('foodshop_cart:v1:42')).toBeNull();
  });

  it('accepts the integer maximum and canonicalizes leading zeros exactly', () => {
    expect(cart.setQuantity(product('1', 'KG'), '001')).toEqual({ ok: true });
    expect(cart.lineFor('1')?.quantity).toBe('1');
    expect(cart.setQuantity(product('1', 'KG'), '000999999999')).toEqual({ ok: true });
    expect(cart.lineFor('1')?.quantity).toBe('999999999');
  });

  it('rejects invalid decimal syntax and values above the compatible bound without mutation', () => {
    const source = product('1', 'KG');
    cart.setQuantity(source, '3');
    const unchanged = cart.lines();
    const invalid = [
      '',
      ' ',
      ' 1',
      '1 ',
      '-1',
      '+1',
      '.1',
      '1.',
      '3,5',
      '1e3',
      '1E3',
      'NaN',
      'Inf',
      'abc',
      '1.2.3',
      '1000000000',
      '999999999.9999',
    ];

    for (const quantity of invalid) {
      expect(cart.setQuantity(source, quantity)).toEqual({ ok: false, reason: 'invalid_quantity' });
      expect(cart.lines()).toBe(unchanged);
      expect(cart.lineFor('1')?.quantity).toBe('3');
    }
  });

  it('accepts integers for every PACKAGE_V2 product unit', () => {
    for (const unit of ['KG', 'PIECE', 'BOUTEILLE', 'COLIS'] as const) {
      expect(cart.setQuantity(product(unit, unit), '3')).toEqual({ ok: true });
      expect(cart.lineFor(unit)?.quantity).toBe('3');
    }
  });

  it('rejects fractional quantities for every PACKAGE_V2 unit', () => {
    for (const unit of ['KG', 'PIECE', 'BOUTEILLE', 'COLIS'] as const) {
      expect(cart.setQuantity(product(unit, unit), '3.5')).toEqual({
        ok: false,
        reason: 'invalid_quantity',
      });
      expect(cart.lineFor(unit)).toBeNull();
    }
  });

  it('rejects legacy units and KG products without a package weight', () => {
    for (const unit of ['G', 'L', 'ML'] as const) {
      expect(cart.setQuantity(product(unit, unit), '1')).toEqual({
        ok: false,
        reason: 'invalid_quantity',
      });
    }
    expect(cart.setQuantity({ ...product('KG'), weightKg: null }, '1')).toEqual({
      ok: false,
      reason: 'unavailable_product',
    });
  });

  it('refuses a positive quantity for an unavailable product without throwing', () => {
    expect(cart.setQuantity(product('1', 'KG', false), '1')).toEqual({
      ok: false,
      reason: 'unavailable_product',
    });
    expect(cart.lines()).toEqual([]);
  });

  it('allows zero to remove an existing line even if the product is now unavailable', () => {
    cart.setQuantity(product('1'), '1');
    expect(cart.setQuantity(product('1', 'KG', false), '000')).toEqual({ ok: true });
    expect(cart.isEmpty()).toBeTrue();
  });

  it('uses effective promotional prices without recalculation', () => {
    cart.setQuantity(product('1', 'KG', true), '2');
    expect(cart.lineFor('1')?.effectiveNetCents).toBe(450);
    expect(cart.lineFor('1')?.effectiveGrossCents).toBe(486);
    expect(cart.lineFor('1')?.isPromotional).toBeTrue();
  });

  it('refreshes stale KG package weight from the authoritative validation product', () => {
    const stale = { ...product('1'), weightKg: '1.400' };
    cart.setQuantity(stale, '2');
    const fingerprint = cart.validationFingerprint();

    expect(cart.applyValidation([{ ...stale, weightKg: '1.500' }], fingerprint)).toBeTrue();
    expect(cart.lineFor('1')?.weightKg).toBe('1.500');
    expect(cart.totalNetCents()).toBe(1350n);
  });

  it('stores both image URLs and refreshes them from authoritative validation', () => {
    const source = product('1');
    cart.setQuantity(source, '2');

    expect(cart.lineFor('1')?.imageUrl).toBe('/catalog/products/1/image');
    expect(cart.lineFor('1')?.thumbnailUrl).toBe('/catalog/products/1/image/320');
    const fingerprint = cart.validationFingerprint();

    expect(
      cart.applyValidation(
        [
          {
            ...source,
            imageUrl: '/catalog/products/1/image?v=original-current',
            thumbnailUrl: '/catalog/products/1/image/320?v=thumbnail-current',
          },
        ],
        fingerprint,
      ),
    ).toBeTrue();
    expect(cart.lineFor('1')?.imageUrl).toBe(
      '/catalog/products/1/image?v=original-current',
    );
    expect(cart.lineFor('1')?.thumbnailUrl).toBe(
      '/catalog/products/1/image/320?v=thumbnail-current',
    );
  });

  it('keeps a snapshot independent from later source-object mutations', () => {
    const source = product('1');
    cart.setQuantity(source, '1');

    Object.defineProperty(source, 'name', { value: 'Nom modifié' });
    Object.defineProperty(source.price, 'effectiveGrossCents', { value: 99999 });

    expect(cart.lineFor('1')?.name).toBe('Produit 1');
    expect(cart.lineFor('1')?.effectiveGrossCents).toBe(486);
  });

  it('clears multiple lines idempotently and updates computed values', () => {
    cart.setQuantity(product('1'), '1');
    cart.setQuantity(product('2'), '1');

    cart.clear();
    cart.clear();

    expect(cart.lines()).toEqual([]);
    expect(cart.lineCount()).toBe(0);
    expect(cart.isEmpty()).toBeTrue();
  });

  it('persists set, remove and clear immediately for the attached user', () => {
    cart.setQuantity(product('1'), '1');
    cart.setQuantity(product('2'), '2');
    expect(storedLines(browserStorage, '42').map((line) => line['productId'])).toEqual(['1', '2']);

    cart.remove('1');
    expect(storedLines(browserStorage, '42').map((line) => line['productId'])).toEqual(['2']);

    cart.clear();
    expect(browserStorage.getItem('foodshop_cart:v1:42')).toBeNull();
    cart.detachUser();
    cart.attachUser('42');
    expect(cart.isEmpty()).toBeTrue();
  });

  it('keeps storage unchanged after invalid or unavailable mutations', () => {
    cart.setQuantity(product('1'), '3');
    const before = browserStorage.getItem('foodshop_cart:v1:42');

    expect(cart.setQuantity(product('1'), '3.5000')).toEqual({
      ok: false,
      reason: 'invalid_quantity',
    });
    expect(cart.setQuantity(product('2', 'KG', false), '4')).toEqual({
      ok: false,
      reason: 'unavailable_product',
    });
    expect(browserStorage.getItem('foodshop_cart:v1:42')).toBe(before);
  });

  it('detaches without deleting and restores the same user cart', () => {
    cart.setQuantity(product('1'), '1');
    cart.setQuantity(product('2'), '2');
    cart.setQuantity(product('3'), '3');
    const saved = browserStorage.getItem('foodshop_cart:v1:42');

    cart.detachUser();
    expect(cart.isEmpty()).toBeTrue();
    expect(browserStorage.getItem('foodshop_cart:v1:42')).toBe(saved);

    cart.attachUser('42');
    expect(cart.lines().map((line) => line.quantity)).toEqual(['1', '2', '3']);
  });

  it('keeps two user carts isolated across repeated switches', () => {
    cart.setQuantity(product('1'), '1');
    cart.attachUser('84');
    expect(cart.isEmpty()).toBeTrue();
    cart.setQuantity(product('2'), '4');

    cart.attachUser('42');
    expect(cart.lines().map((line) => `${line.productId}:${line.quantity}`)).toEqual(['1:1']);
    cart.attachUser('84');
    expect(cart.lines().map((line) => `${line.productId}:${line.quantity}`)).toEqual(['2:4']);
  });

  it('keeps separate carts when one Employee switches between Companies', () => {
    cart.attachUser('42', '9007199254740993');
    cart.setQuantity(product('1'), '2');

    cart.attachUser('42', '9223372036854775807');
    expect(cart.isEmpty()).toBeTrue();
    cart.setQuantity(product('2'), '4');

    cart.attachUser('42', '9007199254740993');
    expect(cart.activeCompanyId()).toBe('9007199254740993');
    expect(cart.lines().map((line) => `${line.productId}:${line.quantity}`)).toEqual(['1:2']);

    cart.attachUser('42', '9223372036854775807');
    expect(cart.lines().map((line) => `${line.productId}:${line.quantity}`)).toEqual(['2:4']);
  });

  it('detaches on an invalid Company context without altering saved carts', () => {
    cart.attachUser('42', '9007199254740993');
    cart.setQuantity(product('1'), '2');

    cart.attachUser('42', '01');

    expect(cart.isEmpty()).toBeTrue();
    expect(cart.activeCompanyId()).toBeNull();
    cart.attachUser('42', '9007199254740993');
    expect(cart.lineFor('1')?.quantity).toBe('2');
  });

  it('detaches instead of creating an ambiguous cart for an invalid user ID', () => {
    cart.setQuantity(product('1'), '1');

    cart.attachUser('abc');
    cart.setQuantity(product('2'), '2');

    expect(cart.lines().map((line) => line.productId)).toEqual(['2']);
    expect(browserStorage.length).toBe(1);
    cart.attachUser('42');
    expect(cart.lines().map((line) => line.productId)).toEqual(['1']);
  });

  it('restores a cart in a new CartState instance using the same storage', () => {
    cart.setQuantity(product('1'), '1');
    cart.setQuantity(product('2'), '2');

    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [{ provide: CART_LOCAL_STORAGE, useValue: browserStorage }],
    });
    const restored = TestBed.inject(CartState);
    restored.attachUser('42');

    expect(restored.lines().map((line) => line.quantity)).toEqual(['1', '2']);
    expect(restored.totalNetCents()).toBe(1350n);
  });
});

function storedLines(storage: Storage, userId: string): readonly Record<string, unknown>[] {
  const value = storage.getItem(`foodshop_cart:v1:${userId}`);
  if (value === null) {
    return [];
  }
  const parsed: unknown = JSON.parse(value);
  if (typeof parsed !== 'object' || parsed === null || !('lines' in parsed)) {
    return [];
  }
  const lines = parsed.lines;
  return Array.isArray(lines)
    ? lines.filter(
        (line): line is Record<string, unknown> => typeof line === 'object' && line !== null,
      )
    : [];
}

class MemoryStorage implements Storage {
  private readonly values = new Map<string, string>();
  get length(): number { return this.values.size; }
  clear(): void { this.values.clear(); }
  getItem(key: string): string | null { return this.values.get(key) ?? null; }
  key(index: number): string | null { return [...this.values.keys()][index] ?? null; }
  removeItem(key: string): void { this.values.delete(key); }
  setItem(key: string, value: string): void { this.values.set(key, value); }
}

function product(
  id: string,
  unit: CatalogProductUnit = 'KG',
  available = true,
  promotional = true,
): CatalogProduct {
  return {
    id,
    reference: `REF-${id}`,
    name: `Produit ${id}`,
    detail: 'Détail non stocké dans le panier',
    categoryId: '10',
    subcategoryId: '11',
    price: {
      normalNetCents: 500,
      effectiveNetCents: 450,
      normalGrossCents: 540,
      effectiveGrossCents: 486,
      vatRate: '8.10',
      isPromotional: promotional,
    },
    unit,
    unitQuantity: null,
    unitContentValue: null,
    unitContentUnit: null,
    weightKg: unit === 'KG' ? '1.000' : null,
    origin: null,
    available,
    imageUrl: `/catalog/products/${id}/image`,
    thumbnailUrl: `/catalog/products/${id}/image/320`,
    hasImage: false,
  };
}

function withNetPrice(source: CatalogProduct, effectiveNetCents: number): CatalogProduct {
  return { ...source, price: { ...source.price, effectiveNetCents } };
}
