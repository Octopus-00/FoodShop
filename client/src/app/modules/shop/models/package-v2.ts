import { CatalogProductUnit } from './catalog.models';

const PACKAGE_V2_UNITS: ReadonlySet<CatalogProductUnit> = new Set([
  'PIECE',
  'COLIS',
  'BOUTEILLE',
  'KG',
]);
const POSITIVE_DECIMAL = /^(0|[1-9][0-9]*)(?:\.([0-9]{1,3}))?$/;

// Package V2 limite les nouvelles quantités à quatre unités de vente, tout en
// laissant le modèle Catalogue représenter les unités historiques G/L/ML.
export function isPackageV2Unit(unit: CatalogProductUnit): boolean {
  return PACKAGE_V2_UNITS.has(unit);
}

export function packageWeightMilliKg(weightKg: string | null): bigint | null {
  // Le milli-kg conserve exactement trois décimales sans passer par un float.
  if (weightKg === null) return null;
  const match = POSITIVE_DECIMAL.exec(weightKg);
  if (match === null) return null;
  const whole = BigInt(match[1] ?? '0');
  const fraction = BigInt((match[2] ?? '').padEnd(3, '0') || '0');
  const value = whole * 1000n + fraction;
  return value > 0n ? value : null;
}

export function isOrderablePackage(unit: CatalogProductUnit, weightKg: string | null): boolean {
  // Pour KG, la quantité compte des conditionnements : leur poids doit donc être connu.
  return isPackageV2Unit(unit) && (unit !== 'KG' || packageWeightMilliKg(weightKg) !== null);
}

export function formatMilliValue(value: bigint): string {
  const whole = value / 1000n;
  const fraction = (value % 1000n).toString().padStart(3, '0').replace(/0+$/, '');
  return fraction === '' ? whole.toString() : `${whole}.${fraction}`;
}

export function priceUnitLabel(unit: CatalogProductUnit): string {
  // Le prix KG reste exprimé par kilogramme, même si la quantité saisie compte des colisages.
  switch (unit) {
    case 'KG':
      return 'kg';
    case 'PIECE':
      return 'pièce';
    case 'COLIS':
      return 'colis';
    case 'BOUTEILLE':
      return 'bouteille';
    default:
      return unit.toLowerCase();
  }
}

export function packageQuantityLabel(unit: CatalogProductUnit, quantity: string): string {
  const plural = quantity !== '1';
  switch (unit) {
    case 'KG':
      return `${quantity} conditionnement${plural ? 's' : ''}`;
    case 'PIECE':
      return `${quantity} pièce${plural ? 's' : ''}`;
    case 'BOUTEILLE':
      return `${quantity} bouteille${plural ? 's' : ''}`;
    case 'COLIS':
      return `${quantity} colis`;
    default:
      return quantity;
  }
}
