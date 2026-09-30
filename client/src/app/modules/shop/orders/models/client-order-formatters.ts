import {
  ClientLinePricingModel,
  HistoricalProductUnit,
} from './client-orders.models';
import { formatBigIntCHF } from '../../shared/shop-formatters';
import { formatCivilDate } from '../../../../shared/civil-date';

export function clientOrderStatusKey(status: string): string {
  return {
    PENDING: 'shop.orders.status.pending', VALIDATED: 'shop.orders.status.validated',
    PREPARATION: 'shop.orders.status.preparation', DELIVERY: 'shop.orders.status.delivery',
    DELIVERED: 'shop.orders.status.delivered', CANCELLED: 'shop.orders.status.cancelled',
  }[status] ?? 'shop.orders.status.unknown';
}

export function clientPaymentModeKey(mode: string): string {
  return mode === 'INVOICE' ? 'shop.orders.payment.mode.invoice'
    : mode === 'DELIVERY' ? 'shop.orders.payment.mode.delivery'
    : 'shop.orders.payment.mode.unknown';
}

export function clientPaymentStatusKey(status: string): string {
  return status === 'PENDING' ? 'shop.orders.payment.status.pending'
    : status === 'PAID' ? 'shop.orders.payment.status.paid'
    : status === 'OVERDUE' ? 'shop.orders.payment.status.overdue'
    : 'shop.orders.payment.status.unknown';
}

export function publicOrderEventKey(event: string): string {
  return {
    CREATED: 'shop.orders.event.created', VALIDATED: 'shop.orders.event.validated',
    PREPARATION_STARTED: 'shop.orders.event.preparationStarted',
    DELIVERY_STARTED: 'shop.orders.event.deliveryStarted', DELIVERED: 'shop.orders.event.delivered',
    CANCELLED: 'shop.orders.event.cancelled',
  }[event] ?? 'shop.orders.event.unknown';
}

export function clientMoney(cents: string): string { return formatBigIntCHF(BigInt(cents)); }

export function clientCivilDate(value: string): string {
  // Une date civile est affichée sans conversion de fuseau, contrairement à un timestamp.
  return formatCivilDate(value);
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
  // Le formatage distingue les deux contrats historiques sans modifier la valeur persistée.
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
  const value = clientTotalWeightValue(item);
  return value === null ? null : `${value} kg`;
}

export function clientTotalWeightValue(item: ClientLineSnapshot): string | null {
  if (!isPackageV2KG(item)) return null;
  // L'arithmétique entière en milli-unités conserve exactement quantité et poids du snapshot.
  const quantity = decimalMilliUnits(item.quantity);
  const weight = decimalMilliUnits(item.packageWeightKg);
  return formatMilliUnits(quantity * weight / 1000n);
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
