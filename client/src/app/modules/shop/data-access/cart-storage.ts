import { inject, Injectable, InjectionToken } from '@angular/core';

import { CartLine } from '../models/cart.models';
import { parseCartQuantity } from '../models/cart-quantity';
import { CatalogProductUnit } from '../models/catalog.models';
import { apiUrl } from '../../../core/http/api-url';
import { isOrderablePackage, isPackageV2Unit } from '../models/package-v2';

const CART_KEY_PREFIX = 'foodshop_cart:v1:';
const USER_ID = /^[1-9][0-9]*$/;

export const CART_LOCAL_STORAGE = new InjectionToken<Storage | null>('CART_LOCAL_STORAGE', {
  providedIn: 'root',
  factory: () => {
    try {
      return localStorage;
    } catch {
      return null;
    }
  },
});

@Injectable({ providedIn: 'root' })
/** Persiste les paniers par binding utilisateur/Company, indépendamment de la session Auth. */
export class CartStorage {
  private readonly storage = inject(CART_LOCAL_STORAGE);

  load(userId: string, companyId: string | null = null): readonly CartLine[] {
    const key = storageKey(userId, companyId);
    if (key === null) {
      return Object.freeze([]);
    }

    try {
      const serialized = this.storage?.getItem(key) ?? null;
      if (serialized === null) {
        return Object.freeze([]);
      }

      // localStorage est modifiable hors de l'application : sa forme complète est revalidée
      // avant de devenir l'état du panier.
      const lines = parseStoredCart(JSON.parse(serialized));
      if (lines === null) {
        this.removeSafely(key);
        return Object.freeze([]);
      }
      return lines;
    } catch {
      this.removeSafely(key);
      return Object.freeze([]);
    }
  }

  save(userId: string, companyId: string | null, lines: readonly CartLine[]): void {
    const key = storageKey(userId, companyId);
    if (key === null) {
      return;
    }

    try {
      if (lines.length === 0) {
        this.storage?.removeItem(key);
        return;
      }
      this.storage?.setItem(key, JSON.stringify({ lines }));
    } catch {
      // Le panier mémoire reste utilisable si le stockage est indisponible ou plein.
    }
  }

  private removeSafely(key: string): void {
    try {
      this.storage?.removeItem(key);
    } catch {
      // Une entrée corrompue peut être ignorée même si le navigateur refuse sa suppression.
    }
  }
}

function storageKey(userId: string, companyId: string | null): string | null {
  if (!isValidCartUserId(userId) || (companyId !== null && !isValidCartUserId(companyId))) {
    return null;
  }
  // La Company fait partie de la propriété du panier Employee, pas de son autorisation :
  // l'appartenance reste vérifiée par l'API.
  return companyId === null
    ? `${CART_KEY_PREFIX}${userId}`
    : `${CART_KEY_PREFIX}${userId}:company:${companyId}`;
}

export function isValidCartUserId(userId: string): boolean {
  return USER_ID.test(userId);
}

function parseStoredCart(value: unknown): readonly CartLine[] | null {
  if (!isRecord(value) || !Array.isArray(value['lines'])) {
    return null;
  }

  const lines: CartLine[] = [];
  const productIds = new Set<string>();
  for (const candidate of value['lines']) {
    const line = parseStoredLine(candidate);
    if (line === null || productIds.has(line.productId)) {
      return null;
    }
    productIds.add(line.productId);
    lines.push(line);
  }
  return Object.freeze(lines);
}

function parseStoredLine(value: unknown): CartLine | null {
  if (
    !isRecord(value) ||
    typeof value['productId'] !== 'string' ||
    !isValidCartUserId(value['productId']) ||
    typeof value['reference'] !== 'string' ||
    typeof value['name'] !== 'string' ||
    !isProductUnit(value['unit']) ||
    typeof value['quantity'] !== 'string' ||
    !(
      typeof value['weightKg'] === 'string' ||
      value['weightKg'] === null ||
      value['weightKg'] === undefined
    ) ||
    typeof value['imageUrl'] !== 'string' ||
    !(
      typeof value['thumbnailUrl'] === 'string' ||
      value['thumbnailUrl'] === null ||
      value['thumbnailUrl'] === undefined
    ) ||
    !isValidCents(value['effectiveNetCents']) ||
    !isValidCents(value['effectiveGrossCents']) ||
    typeof value['isPromotional'] !== 'boolean'
  ) {
    return null;
  }

  const quantity = parseCartQuantity(value['quantity'], value['unit']);
  const weightKg = typeof value['weightKg'] === 'string' ? value['weightKg'] : null;
  if (
    quantity === null ||
    quantity.milliUnits === 0n ||
    quantity.canonical !== value['quantity'] ||
    !isOrderablePackage(value['unit'], weightKg)
  ) {
    return null;
  }

  return Object.freeze({
    productId: value['productId'],
    reference: value['reference'],
    name: value['name'],
    unit: value['unit'],
    weightKg,
    quantity: value['quantity'],
    imageUrl: apiUrl(value['imageUrl']),
    thumbnailUrl:
      typeof value['thumbnailUrl'] === 'string' ? apiUrl(value['thumbnailUrl']) : null,
    effectiveNetCents: value['effectiveNetCents'],
    effectiveGrossCents: value['effectiveGrossCents'],
    isPromotional: value['isPromotional'],
  });
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isProductUnit(value: unknown): value is CatalogProductUnit {
  return typeof value === 'string' && isPackageV2Unit(value as CatalogProductUnit);
}

function isValidCents(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}
