import { TestBed } from '@angular/core/testing';

import { CartLine } from '../models/cart.models';
import { CART_LOCAL_STORAGE, CartStorage } from './cart-storage';

// A fresh in-memory Storage instance prevents persisted cart keys and malformed payload cleanup from leaking between examples.
describe('CartStorage', () => {
  let browserStorage: MemoryStorage;
  let storage: CartStorage;

  beforeEach(() => {
    browserStorage = new MemoryStorage();
    TestBed.configureTestingModule({
      providers: [{ provide: CART_LOCAL_STORAGE, useValue: browserStorage }],
    });
    storage = TestBed.inject(CartStorage);
  });

  it('uses a versioned key with the exact BIGINT user ID', () => {
    storage.save('9007199254740993', null, [line('7', '3')]);

    expect(browserStorage.key(0)).toBe('foodshop_cart:v1:9007199254740993');
    expect(storage.load('9007199254740993')).toEqual([line('7', '3')]);
  });

  it('does not construct storage keys for invalid user IDs', () => {
    for (const userId of ['', '-1', 'abc', '1.5']) {
      storage.save(userId, null, [line('7', '3')]);
      expect(storage.load(userId)).toEqual([]);
    }
    expect(browserStorage.length).toBe(0);
  });

  it('removes the user key when an empty cart is saved', () => {
    storage.save('42', null, [line('7', '3')]);
    storage.save('42', null, []);

    expect(browserStorage.getItem('foodshop_cart:v1:42')).toBeNull();
    expect(storage.load('42')).toEqual([]);
  });

  it('loads immutable snapshots instead of mutable parsed objects', () => {
    storage.save('42', null, [line('7', '3')]);
    const restored = storage.load('42');

    expect(Object.isFrozen(restored)).toBeTrue();
    expect(Object.isFrozen(restored[0])).toBeTrue();
  });

  it('migrates a legacy backend image path to the public API namespace on load', () => {
    const key = 'foodshop_cart:v1:42';
    browserStorage.setItem(
      key,
      JSON.stringify({ lines: [{ ...line('7', '3'), imageUrl: '/catalog/products/7/image' }] }),
    );

    expect(storage.load('42')[0].imageUrl).toBe('/api/catalog/products/7/image');
  });

  it('loads a historical line without thumbnailUrl and keeps the original fallback', () => {
    const key = 'foodshop_cart:v1:42';
    const { thumbnailUrl: _thumbnailUrl, ...historicalLine } = line('7', '3');
    browserStorage.setItem(key, JSON.stringify({ lines: [historicalLine] }));

    expect(storage.load('42')).toEqual([
      jasmine.objectContaining({
        productId: '7',
        imageUrl: '/api/catalog/products/7/image',
        thumbnailUrl: null,
      }),
    ]);
  });

  it('persists and restores the thumbnail URL without rebuilding its revision', () => {
    const source = {
      ...line('7', '3'),
      imageUrl: '/api/catalog/products/7/image?v=Original_A-1',
      thumbnailUrl: '/api/catalog/products/7/image/320?v=Thumbnail_B-2',
    };

    storage.save('42', null, [source]);

    expect(storage.load('42')[0]).toEqual(source);
  });

  it('fails closed and removes invalid JSON or schema', () => {
    const key = 'foodshop_cart:v1:42';
    for (const value of ['{', '[]', '{"lines":"wrong"}']) {
      browserStorage.setItem(key, value);
      expect(storage.load('42')).toEqual([]);
      expect(browserStorage.getItem(key)).toBeNull();
    }
  });

  it('rejects the whole cart when any persisted line is invalid', () => {
    const key = 'foodshop_cart:v1:42';
    const invalidLines: readonly Record<string, unknown>[] = [
      { ...line('7', '3'), productId: 7 },
      { ...line('7', '3'), productId: '' },
      { ...line('7', '3'), productId: 'abc' },
      { ...line('7', '3'), productId: '-1' },
      { ...line('7', '3'), productId: '01' },
      { ...line('7', '3'), unit: 'UNKNOWN' },
      { ...line('7', '3'), quantity: '1.2500' },
      { ...line('7', '3'), quantity: '0' },
      { ...line('7', '3'), quantity: '1000000000' },
      { ...line('7', '3'), effectiveNetCents: -1 },
      { ...line('7', '3'), effectiveGrossCents: 1.5 },
      { ...line('7', '3'), isPromotional: 'yes' },
      { ...line('7', '3'), thumbnailUrl: 42 },
      { ...line('1', '1') },
    ];

    for (const invalid of invalidLines) {
      browserStorage.setItem(key, JSON.stringify({ lines: [line('1', '1'), invalid] }));
      expect(storage.load('42')).toEqual([]);
      expect(browserStorage.getItem(key)).toBeNull();
    }
  });

  it('removes persisted fractional KG and legacy unit carts instead of reinterpreting them', () => {
    const key = 'foodshop_cart:v1:42';
    for (const invalid of [
      { ...line('7', '1'), quantity: '1.5' },
      { ...line('7', '1'), unit: 'G' },
      { ...line('7', '1'), unit: 'L' },
      { ...line('7', '1'), unit: 'ML' },
      { ...line('7', '1'), weightKg: null },
    ]) {
      browserStorage.setItem(key, JSON.stringify({ lines: [invalid] }));
      expect(storage.load('42')).toEqual([]);
      expect(browserStorage.getItem(key)).toBeNull();
    }
  });

  it('continues safely when browser storage throws on load or save', () => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [{ provide: CART_LOCAL_STORAGE, useValue: new ThrowingStorage() }],
    });
    storage = TestBed.inject(CartStorage);

    expect(storage.load('42')).toEqual([]);
    expect(() => storage.save('42', null, [line('7', '3')])).not.toThrow();
    expect(() => storage.save('42', null, [])).not.toThrow();
  });

  it('isolates Employee carts by exact BIGINT Company ID', () => {
    storage.save('42', '9007199254740993', [line('7', '3')]);
    storage.save('42', '9223372036854775807', [line('8', '4')]);

    expect(browserStorage.key(0)).toBe(
      'foodshop_cart:v1:42:company:9007199254740993',
    );
    expect(storage.load('42', '9007199254740993')).toEqual([line('7', '3')]);
    expect(storage.load('42', '9223372036854775807')).toEqual([line('8', '4')]);
    expect(storage.load('42')).toEqual([]);
  });

  it('rejects invalid Company IDs without creating an ambiguous key', () => {
    for (const companyId of ['', '0', '01', '-1', 'abc']) {
      storage.save('42', companyId, [line('7', '3')]);
      expect(storage.load('42', companyId)).toEqual([]);
    }
    expect(browserStorage.length).toBe(0);
  });
});

function line(productId: string, quantity: string): CartLine {
  return {
    productId,
    reference: `REF-${productId}`,
    name: `Produit ${productId}`,
    unit: 'KG',
    weightKg: '1.000',
    quantity,
    imageUrl: `/api/catalog/products/${productId}/image`,
    thumbnailUrl: `/api/catalog/products/${productId}/image/320`,
    effectiveNetCents: 450,
    effectiveGrossCents: 486,
    isPromotional: true,
  };
}

class MemoryStorage implements Storage {
  private readonly values = new Map<string, string>();

  get length(): number {
    return this.values.size;
  }

  clear(): void {
    this.values.clear();
  }

  getItem(key: string): string | null {
    return this.values.get(key) ?? null;
  }

  key(index: number): string | null {
    return [...this.values.keys()][index] ?? null;
  }

  removeItem(key: string): void {
    this.values.delete(key);
  }

  setItem(key: string, value: string): void {
    this.values.set(key, value);
  }
}

class ThrowingStorage implements Storage {
  get length(): number {
    throw new DOMException('indisponible', 'SecurityError');
  }

  clear(): void {
    throw new DOMException('indisponible', 'SecurityError');
  }

  getItem(): string | null {
    throw new DOMException('indisponible', 'SecurityError');
  }

  key(): string | null {
    throw new DOMException('indisponible', 'SecurityError');
  }

  removeItem(): void {
    throw new DOMException('indisponible', 'SecurityError');
  }

  setItem(): void {
    throw new DOMException('quota dépassé', 'QuotaExceededError');
  }
}
