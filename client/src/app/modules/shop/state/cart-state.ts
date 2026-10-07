import { computed, inject, Injectable, signal } from '@angular/core';

import { CartStorage, isValidCartUserId } from '../data-access/cart-storage';
import { cartNetCents, lineNetCents } from '../models/cart-money';
import { CartLine, CartMutationResult } from '../models/cart.models';
import { parseCartQuantity } from '../models/cart-quantity';
import { CatalogProduct } from '../models/catalog.models';
import { isOrderablePackage } from '../models/package-v2';

@Injectable({ providedIn: 'root' })
/**
 * Détient le panier lié au contexte d'achat courant et persiste chaque mutation valide.
 * Les signaux publics restent en lecture seule afin que toutes les écritures passent par les
 * invariants de quantité, de disponibilité et de conditionnement de ce service.
 */
export class CartState {
  private readonly storage = inject(CartStorage);
  private readonly linesState = signal<readonly CartLine[]>([]);
  private activeUserId: string | null = null;
  private readonly activeCompanyIdState = signal<string | null>(null);

  readonly lines = this.linesState.asReadonly();
  readonly lineCount = computed(() => this.linesState().length);
  readonly isEmpty = computed(() => this.linesState().length === 0);
  readonly activeCompanyId = this.activeCompanyIdState.asReadonly();
  readonly totalNetCents = computed(() => cartNetCents(this.linesState()));
  readonly lineNetCents = lineNetCents;

  // Changer d'utilisateur ou de Company remplace le panier en mémoire par celui de ce binding ;
  // les paniers des autres contextes restent isolés dans leurs propres clés de stockage.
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
    const parsedQuantity = parseCartQuantity(quantity, product.unit);
    if (parsedQuantity === null) {
      return { ok: false, reason: 'invalid_quantity' };
    }
    if (parsedQuantity.milliUnits === 0n) {
      // Zéro exprime un retrait : aucune ligne de quantité nulle n'est conservée ni persistée.
      this.remove(product.id);
      return { ok: true };
    }
    if (!product.available) {
      return { ok: false, reason: 'unavailable_product' };
    }
    if (!isOrderablePackage(product.unit, product.weightKg)) {
      return { ok: false, reason: 'unavailable_product' };
    }

    const line = snapshotLine(product, parsedQuantity.canonical);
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
    const currentLine = this.lineFor(productId);
    if (currentLine === null) {
      return { ok: true };
    }
    const parsedQuantity = parseCartQuantity(quantity, currentLine.unit);
    if (parsedQuantity === null) {
      return { ok: false, reason: 'invalid_quantity' };
    }
    if (parsedQuantity.milliUnits === 0n) {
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
          return Object.freeze({ ...line, quantity: parsedQuantity.canonical });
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

  validationFingerprint(): string {
    // L'empreinte lie une réponse de validation au contenu et à la Company qui l'ont déclenchée.
    return JSON.stringify({
      companyId: this.activeCompanyIdState(),
      lines: this.linesState().map((line) => [line.productId, line.quantity]),
    });
  }

  applyValidation(products: readonly CatalogProduct[], expectedFingerprint: string): boolean {
    if (this.validationFingerprint() !== expectedFingerprint) {
      return false;
    }
    const byID = new Map(products.map((product) => [product.id, product]));
    if (byID.size !== products.length || products.some((product) => this.lineFor(product.id) === null)) {
      return false;
    }
    this.linesState.update((current) =>
      Object.freeze(
        current.flatMap((line) => {
          const product = byID.get(line.productId);
          if (product === undefined) return [line];
          return isOrderablePackage(product.unit, product.weightKg)
            ? [snapshotLine(product, line.quantity)]
            : [];
        }),
      ),
    );
    this.persist();
    return true;
  }

  private persist(): void {
    if (this.activeUserId !== null) {
      this.storage.save(this.activeUserId, this.activeCompanyIdState(), this.linesState());
    }
  }
}

function snapshotLine(product: CatalogProduct, quantity: string): CartLine {
  // Ce snapshot rend le panier affichable hors Catalogue. Il ne remplace pas le snapshot
  // historique OrderItem, que le backend construit avec les données autoritaires au Checkout.
  return Object.freeze({
    productId: product.id,
    reference: product.reference,
    name: product.name,
    unit: product.unit,
    weightKg: product.weightKg,
    quantity,
    imageUrl: product.imageUrl,
    thumbnailUrl: product.thumbnailUrl ?? null,
    effectiveNetCents: product.price.effectiveNetCents,
    effectiveGrossCents: product.price.effectiveGrossCents,
    isPromotional: product.price.isPromotional,
  });
}
