import { CatalogProductUnit } from './catalog.models';

const QUANTITY = /^([0-9]+)(?:\.([0-9]{1,3}))?$/;
const DECIMAL_UNITS: ReadonlySet<CatalogProductUnit> = new Set(['KG', 'G', 'L', 'ML']);

export interface ExactCartQuantity {
  readonly canonical: string;
  readonly milliUnits: bigint;
}

export function parseCartQuantity(
  value: string,
  unit: CatalogProductUnit,
): ExactCartQuantity | null {
  const match = QUANTITY.exec(value);
  if (match === null) {
    return null;
  }

  const wholeText = (match[1] ?? '').replace(/^0+/, '') || '0';
  if (wholeText.length > 9) {
    return null;
  }
  const fractionText = match[2] ?? '';
  if (!DECIMAL_UNITS.has(unit) && fractionText.replace(/0/g, '') !== '') {
    return null;
  }

  const canonicalFraction = fractionText.replace(/0+$/, '');
  const canonical = canonicalFraction === '' ? wholeText : `${wholeText}.${canonicalFraction}`;
  const milliUnits = BigInt(wholeText) * 1000n + BigInt(fractionText.padEnd(3, '0') || '0');
  return { canonical: milliUnits === 0n ? '0' : canonical, milliUnits };
}

export function unitAcceptsDecimalQuantity(unit: CatalogProductUnit): boolean {
  return DECIMAL_UNITS.has(unit);
}
