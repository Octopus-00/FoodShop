import {
  ClientLinePricingModel,
  ClientOrderStatus,
  ClientPaymentMode,
  ClientPaymentStatus,
  HistoricalProductUnit,
  PublicOrderEventType,
} from './client-orders.models';
import { formatBigIntCHF } from '../../shared/shop-formatters';

export function clientOrderStatusLabel(status: ClientOrderStatus): string {
  return {
    PENDING: 'Commande reçue', VALIDATED: 'Commande validée', PREPARATION: 'En préparation',
    DELIVERY: 'En livraison', DELIVERED: 'Livrée', CANCELLED: 'Annulée',
  }[status];
}

export function clientPaymentLabel(mode: ClientPaymentMode, status: ClientPaymentStatus, orderStatus: ClientOrderStatus): string {
  if (orderStatus === 'CANCELLED') return 'Sans paiement — commande annulée';
  const modeLabel = mode === 'INVOICE' ? 'Facture' : 'À la livraison';
  const statusLabel = status === 'PENDING' ? 'en attente' : status === 'PAID' ? 'payé' : 'en retard';
  return `${modeLabel} · ${statusLabel}`;
}

export function publicOrderEventLabel(event: PublicOrderEventType): string {
  return {
    CREATED: 'Commande reçue', VALIDATED: 'Commande validée', PREPARATION_STARTED: 'Préparation commencée',
    DELIVERY_STARTED: 'Livraison commencée', DELIVERED: 'Commande livrée', CANCELLED: 'Commande annulée',
  }[event];
}

export function clientMoney(cents: string): string { return formatBigIntCHF(BigInt(cents)); }

export function clientCivilDate(value: string): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (match === null) throw new TypeError('civil date is invalid');
  const [, year, monthText, dayText] = match;
  const month = Number(monthText);
  const day = Number(dayText);
  const leap = Number(year) % 4 === 0 && (Number(year) % 100 !== 0 || Number(year) % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  if (month < 1 || month > 12 || day < 1 || day > days[month - 1]) throw new TypeError('civil date is invalid');
  return `${dayText}.${monthText}.${year}`;
}

export function clientCashRounding(cents: string): string {
  const value = BigInt(cents);
  const absolute = value < 0n ? -value : value;
  const sign = value > 0n ? '+' : value < 0n ? '-' : '';
  const francs = absolute / 100n;
  const centimes = (absolute % 100n).toString().padStart(2, '0');
  return `${sign}${francs}.${centimes} CHF`;
}

export function clientQuantity(value: string): string {
  const [whole, fraction = ''] = value.split('.');
  const trimmed = fraction.replace(/0+$/, '');
  return trimmed === '' ? whole : `${whole}.${trimmed}`;
}

export interface ClientLineSnapshot {
  readonly pricingModel: ClientLinePricingModel;
  readonly productUnit: HistoricalProductUnit;
  readonly quantity: string;
  readonly unitPriceCents: string | number;
  readonly packageWeightKg: string | null;
}

export function clientLineQuantity(item: ClientLineSnapshot): string {
  const quantity = clientQuantity(item.quantity);
  return item.pricingModel === 'PACKAGE_V2' ? quantity : `${quantity} ${clientProductUnit(item.productUnit)}`;
}

export function clientLinePrice(item: ClientLineSnapshot): string {
  const money = clientMoney(item.unitPriceCents.toString());
  if (item.pricingModel !== 'PACKAGE_V2') return money;
  return `${money}/${clientProductUnit(item.productUnit)}`;
}

export function clientPackageWeight(item: ClientLineSnapshot): string | null {
  return isPackageV2KG(item) ? `${clientQuantity(item.packageWeightKg)} kg` : null;
}

export function clientTotalWeight(item: ClientLineSnapshot): string | null {
  if (!isPackageV2KG(item)) return null;
  const quantity = decimalMilliUnits(item.quantity);
  const weight = decimalMilliUnits(item.packageWeightKg);
  return `${formatMilliUnits(quantity * weight / 1000n)} kg`;
}

function isPackageV2KG(item: ClientLineSnapshot): item is ClientLineSnapshot & { packageWeightKg: string } {
  return item.pricingModel === 'PACKAGE_V2' && item.productUnit === 'KG' && item.packageWeightKg !== null;
}

function clientProductUnit(unit: HistoricalProductUnit): string {
  return { KG: 'kg', G: 'g', L: 'l', ML: 'ml', PIECE: 'pièce', COLIS: 'colis', BOUTEILLE: 'bouteille' }[unit];
}

function decimalMilliUnits(value: string): bigint {
  const [whole, fraction = ''] = value.split('.');
  return BigInt(whole) * 1000n + BigInt((fraction + '000').slice(0, 3));
}

function formatMilliUnits(value: bigint): string {
  const whole = value / 1000n;
  const fraction = (value % 1000n).toString().padStart(3, '0').replace(/0+$/, '');
  return fraction === '' ? whole.toString() : `${whole}.${fraction}`;
}
