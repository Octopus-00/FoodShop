import { computed, inject, Injectable, signal } from '@angular/core';

import { CartStorage, isValidCartUserId } from '../data-access/cart-storage';
import { CartLine, CartMutationResult } from '../models/cart.models';
import { CatalogProduct } from '../models/catalog.models';

const INTEGER_QUANTITY = /^[0-9]+$/;
const MAX_WHOLE_DIGITS = 9;

@Injectable({ providedIn: 'root' })
export class CartState {
  private readonly storage = inject(CartStorage);
  private readonly linesState = signal<readonly CartLine[]>([]);
  private activeUserId: string | null = null;
  private readonly activeCompanyIdState = signal<string | null>(null);

  readonly lines = this.linesState.asReadonly();
  readonly lineCount = computed(() => this.linesState().length);
  readonly isEmpty = computed(() => this.linesState().length === 0);
  readonly activeCompanyId = this.activeCompanyIdState.asReadonly();
  readonly totalGrossCents = computed(() =>
    this.linesState().reduce(
      (total, line) =>
        total + BigInt(line.quantity) * BigInt(line.effectiveGrossCents),
      0n,
    ),
  );

  attachUser(userId: string, companyId: string | null = null): void {
    if (!isValidCartUserId(userId) || (companyId !== null && !isValidCartUserId(companyId))) {
      this.detachUser();
      return;
    }
    this.activeUserId = userId;
    this.activeCompanyIdState.set(companyId);
    this.linesState.set(this.storage.load(userId, companyId));
  }

  detachUser(): void {
    this.activeUserId = null;
    this.activeCompanyIdState.set(null);
    this.linesState.set([]);
  }

  setQuantity(product: CatalogProduct, quantity: string): CartMutationResult {
    const normalizedQuantity = normalizeQuantity(quantity);
    if (normalizedQuantity === null) {
      return { ok: false, reason: 'invalid_quantity' };
    }
    if (normalizedQuantity === '0') {
      this.remove(product.id);
      return { ok: true };
    }
    if (!product.available) {
      return { ok: false, reason: 'unavailable_product' };
    }

    const line = snapshotLine(product, normalizedQuantity);
    this.linesState.update((current) => {
      const index = current.findIndex((candidate) => candidate.productId === product.id);
      if (index < 0) {
        return Object.freeze([...current, line]);
      }
      return Object.freeze(
        current.map((candidate, position) => (position === index ? line : candidate)),
      );
    });
    this.persist();
    return { ok: true };
  }

  setExistingQuantity(productId: string, quantity: string): CartMutationResult {
    const normalizedQuantity = normalizeQuantity(quantity);
    if (normalizedQuantity === null) {
      return { ok: false, reason: 'invalid_quantity' };
    }
    if (normalizedQuantity === '0') {
      this.remove(productId);
      return { ok: true };
    }

    let changed = false;
    this.linesState.update((current) =>
      Object.freeze(
        current.map((line) => {
          if (line.productId !== productId) {
            return line;
          }
          changed = true;
          return Object.freeze({ ...line, quantity: normalizedQuantity });
        }),
      ),
    );
    if (changed) {
      this.persist();
    }
    return { ok: true };
  }

  remove(productId: string): void {
    let changed = false;
    this.linesState.update((current) => {
      if (!current.some((line) => line.productId === productId)) {
        return current;
      }
      changed = true;
      return Object.freeze(current.filter((line) => line.productId !== productId));
    });
    if (changed) {
      this.persist();
    }
  }

  clear(): void {
    if (this.linesState().length > 0) {
      this.linesState.set([]);
    }
    this.persist();
  }

  lineFor(productId: string): CartLine | null {
    return this.linesState().find((line) => line.productId === productId) ?? null;
  }

  private persist(): void {
    if (this.activeUserId !== null) {
      this.storage.save(this.activeUserId, this.activeCompanyIdState(), this.linesState());
    }
  }
}

function normalizeQuantity(value: string): string | null {
  if (!INTEGER_QUANTITY.test(value)) {
    return null;
  }

  const significantDigits = value.replace(/^0+/, '');
  if (significantDigits.length > MAX_WHOLE_DIGITS) {
    return null;
  }
  return significantDigits || '0';
}

function snapshotLine(product: CatalogProduct, quantity: string): CartLine {
  return Object.freeze({
    productId: product.id,
    reference: product.reference,
    name: product.name,
    unit: product.unit,
    quantity,
    imageUrl: product.imageUrl,
    effectiveNetCents: product.price.effectiveNetCents,
    effectiveGrossCents: product.price.effectiveGrossCents,
    isPromotional: product.price.isPromotional,
  });
}
