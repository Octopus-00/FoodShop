import { CatalogProductUnit } from './catalog.models';

// CartLine est un instantané minimal destiné aux futures vues du panier.
// Les prix viennent du Catalogue pour l'affichage : Checkout les revalidera.
export interface CartLine {
  readonly productId: string;
  readonly reference: string;
  readonly name: string;
  readonly unit: CatalogProductUnit;
  readonly weightKg: string | null;
  readonly quantity: string;
  readonly imageUrl: string;
  readonly thumbnailUrl?: string | null;
  readonly effectiveNetCents: number;
  readonly effectiveGrossCents: number;
  readonly isPromotional: boolean;
}

export interface QuantityTarget {
  readonly id: string;
  readonly name: string;
  readonly unit: CatalogProductUnit;
  readonly enabled: boolean;
}

export type CartMutationResult =
  | { readonly ok: true }
  | {
      readonly ok: false;
      readonly reason: 'invalid_quantity' | 'unavailable_product';
    };
