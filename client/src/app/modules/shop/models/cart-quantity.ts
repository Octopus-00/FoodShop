import { CatalogProductUnit } from './catalog.models';

import { isPackageV2Unit } from './package-v2';

const QUANTITY = /^[0-9]+$/;

export interface ExactCartQuantity {
  readonly canonical: string;
  readonly milliUnits: bigint;
}

/**
 * Valide une quantité comme nombre entier de conditionnements Package V2 et
 * renvoie sa forme canonique. `milliUnits` fournit une représentation exacte aux
 * calculs du panier sans autoriser les anciennes quantités fractionnaires.
 */
export function parseCartQuantity(
  value: string,
  unit: CatalogProductUnit,
): ExactCartQuantity | null {
  if (!isPackageV2Unit(unit) || !QUANTITY.test(value)) {
    return null;
  }

  const wholeText = value.replace(/^0+/, '') || '0';
  if (wholeText.length > 9) {
    return null;
  }
  return { canonical: wholeText, milliUnits: BigInt(wholeText) * 1000n };
}
