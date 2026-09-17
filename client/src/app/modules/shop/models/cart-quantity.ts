import { CatalogProductUnit } from './catalog.models';

import { isPackageV2Unit } from './package-v2';

const QUANTITY = /^[0-9]+$/;

export interface ExactCartQuantity {
  readonly canonical: string;
  readonly milliUnits: bigint;
}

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
