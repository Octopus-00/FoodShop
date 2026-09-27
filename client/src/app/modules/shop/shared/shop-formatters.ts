import { CatalogProductUnit } from '../models/catalog.models';

const currencyFormatter = new Intl.NumberFormat('fr-CH', {
  style: 'currency',
  currency: 'CHF',
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

// Ces formatters centralisent une présentation cohérente du Shop. Ils ne modifient
// ni les montants ni les unités métier reçus du Catalogue.
export function formatCHF(cents: number): string {
  return currencyFormatter.format(cents / 100);
}

export function formatBigIntCHF(cents: bigint): string {
  const sign = cents < 0n ? '-' : '';
  const absoluteCents = cents < 0n ? -cents : cents;
  const francs = (absoluteCents / 100n).toString().replace(/\B(?=(\d{3})+(?!\d))/g, "'");
  const centimes = (absoluteCents % 100n).toString().padStart(2, '0');
  return `${sign}CHF ${francs}.${centimes}`;
}

export function unitLabel(unit: CatalogProductUnit): string {
  const labels: Record<CatalogProductUnit, string> = {
    KG: 'kg',
    G: 'g',
    L: 'l',
    ML: 'ml',
    PIECE: 'pièce',
    BOUTEILLE: 'bouteille',
    COLIS: 'colis',
  };
  return labels[unit];
}
