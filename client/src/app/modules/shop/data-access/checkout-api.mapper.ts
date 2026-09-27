import { CheckoutRequestDto, CheckoutResult } from './checkout-api.models';
import { CartLine } from '../models/cart.models';

const POSITIVE_ID = /^[1-9][0-9]*$/;
const CENTS = /^(0|[1-9][0-9]*)$/;

export function checkoutRequestFromCart(
  lines: readonly CartLine[],
  companyId: string | null = null,
): CheckoutRequestDto {
  // Aucun prix calculé par le navigateur ne traverse cette frontière : le serveur les revalide.
  return {
    company_id: companyId,
    items: lines.map((line) => ({
      product_id: line.productId,
      quantity: line.quantity,
    })),
  };
}

export function checkoutResultFromDto(value: unknown): CheckoutResult {
  // Le résultat réduit ne conserve que les données nécessaires à la confirmation immédiate.
  const response = record(value, 'checkout response');
  const order = record(response['order'], 'checkout order');
  const totals = record(order['totals'], 'checkout totals');

  if (!Array.isArray(response['items']) || !Array.isArray(response['events'])) {
    throw new TypeError('checkout response collections are invalid');
  }
  const cashRounding = signedCashRounding(totals['cash_rounding_cents']);
  const policy = totals['total_ttc_rounding_policy'];
  if ((policy !== 'CENT' && policy !== 'CASH_0_05') || (policy === 'CENT' && cashRounding !== '0')) {
    throw new TypeError('order.totals.total_ttc_rounding_policy is invalid');
  }

  return {
    orderId: positiveId(order['id'], 'order.id'),
    orderNumber: nonEmptyString(order['order_number'], 'order.order_number'),
    status: nonEmptyString(order['status'], 'order.status'),
    paymentStatus: nonEmptyString(order['payment_status'], 'order.payment_status'),
    totalTtcCents: cents(totals['total_ttc_cents'], 'order.totals.total_ttc_cents'),
  };
}

function signedCashRounding(value: unknown): string {
  const text = nonEmptyString(value, 'order.totals.cash_rounding_cents');
  if (!/^-?[0-2]$/.test(text)) throw new TypeError('order.totals.cash_rounding_cents is invalid');
  return text;
}

function record(value: unknown, name: string): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new TypeError(`${name} is invalid`);
  }
  return value as Record<string, unknown>;
}

function nonEmptyString(value: unknown, name: string): string {
  if (typeof value !== 'string' || value === '') {
    throw new TypeError(`${name} is invalid`);
  }
  return value;
}

function positiveId(value: unknown, name: string): string {
  const text = nonEmptyString(value, name);
  if (!POSITIVE_ID.test(text)) {
    throw new TypeError(`${name} is invalid`);
  }
  return text;
}

function cents(value: unknown, name: string): string {
  const text = nonEmptyString(value, name);
  if (!CENTS.test(text)) {
    throw new TypeError(`${name} is invalid`);
  }
  return text;
}
