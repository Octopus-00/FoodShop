import {
  ClientOrderDetail,
  ClientOrderItem,
  ClientOrderPage,
  ClientOrderStatus,
  ClientOrderSummary,
  ClientLinePricingModel,
  ClientPaymentMode,
  ClientPaymentStatus,
  PublicOrderEvent,
  PublicOrderEventType,
} from '../models/client-orders.models';

const POSITIVE_ID = /^[1-9][0-9]*$/;
const CENTS = /^(0|[1-9][0-9]*)$/;
const DECIMAL = /^(0|[1-9][0-9]*)(\.[0-9]+)?$/;
const PACKAGE_WEIGHT = /^(0|[1-9][0-9]*)(\.[0-9]{1,3})?$/;
const TIMESTAMP = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/;
const STATUSES: readonly ClientOrderStatus[] = ['PENDING', 'VALIDATED', 'PREPARATION', 'DELIVERY', 'DELIVERED', 'CANCELLED'];
const PAYMENT_MODES: readonly ClientPaymentMode[] = ['INVOICE', 'DELIVERY'];
const PAYMENT_STATUSES: readonly ClientPaymentStatus[] = ['PENDING', 'PAID', 'OVERDUE'];
const EVENT_TYPES: readonly PublicOrderEventType[] = ['CREATED', 'VALIDATED', 'PREPARATION_STARTED', 'DELIVERY_STARTED', 'DELIVERED', 'CANCELLED'];
const PRODUCT_UNITS = ['KG', 'G', 'L', 'ML', 'PIECE', 'BOUTEILLE', 'COLIS'] as const;
const PRICING_MODELS: readonly ClientLinePricingModel[] = ['LEGACY', 'PACKAGE_V2'];
const CASH_ROUNDING = /^-?[0-2]$/;
const TTC_POLICIES = ['CENT', 'CASH_0_05'] as const;

export function mapClientOrderPage(value: unknown): ClientOrderPage {
  // La réponse HTTP reste inconnue jusqu'à cette validation runtime : identifiants BIGINT,
  // total et montants restent des chaînes exactes pour éviter toute perte de précision.
  const dto = record(value, 'orders page');
  if (!Array.isArray(dto['items'])) throw new TypeError('orders page items are invalid');
  return {
    items: dto['items'].map(mapClientOrderSummary),
    page: safePositiveNumber(dto['page'], 'page'),
    limit: safePositiveNumber(dto['limit'], 'limit'),
    total: decimal(dto['total'], CENTS, 'total'),
  };
}

export function mapClientOrderDetail(value: unknown): ClientOrderDetail {
  // Le détail est transformé comme un historique autonome : lignes, totaux et timeline viennent
  // de l'Order persistée, sans reconstruction depuis le Product ou le prix courants.
  const dto = record(value, 'order detail');
  const customer = record(dto['customer'], 'customer');
  const address = record(dto['delivery_address'], 'delivery address');
  const totals = record(dto['totals'], 'totals');
  if (!Array.isArray(dto['items']) || !Array.isArray(dto['timeline'])) {
    throw new TypeError('order detail collections are invalid');
  }
  const cashRounding = decimal(totals['cash_rounding_cents'], CASH_ROUNDING, 'totals.cash_rounding_cents');
  const ttcPolicy = enumValue(totals['total_ttc_rounding_policy'], TTC_POLICIES, 'totals.total_ttc_rounding_policy');
  const totalTtcCents = decimal(totals['total_ttc_cents'], CENTS, 'totals.total_ttc_cents');
  const summary = mapClientOrderSummary({ ...dto, total_ttc_cents: totalTtcCents });
  if (ttcPolicy === 'CENT' && cashRounding !== '0') throw new TypeError('totals cash rounding is invalid');
  return {
    ...summary,
    customer: {
      number: nullableString(customer['number'], 'customer.number'),
      name: nullableString(customer['name'], 'customer.name'),
      email: nullableString(customer['email'], 'customer.email'),
      phone: nullableString(customer['phone'], 'customer.phone'),
    },
    deliveryAddress: {
      address: nonEmptyString(address['address'], 'delivery_address.address'),
      postalCode: nonEmptyString(address['postal_code'], 'delivery_address.postal_code'),
      locality: nonEmptyString(address['locality'], 'delivery_address.locality'),
      country: nonEmptyString(address['country'], 'delivery_address.country'),
    },
    items: dto['items'].map(mapClientOrderItem),
    totals: {
      totalHtExactCents: decimal(totals['total_ht_exact_cents'], DECIMAL, 'totals.total_ht_exact_cents'),
      totalHtCents: decimal(totals['total_ht_cents'], CENTS, 'totals.total_ht_cents'),
      totalVatCents: decimal(totals['total_vat_cents'], CENTS, 'totals.total_vat_cents'),
      cashRoundingCents: cashRounding,
      totalTtcCents,
      totalTtcRoundingPolicy: ttcPolicy,
    },
    timeline: dto['timeline'].map(mapPublicOrderEvent),
  };
}

function mapClientOrderSummary(value: unknown): ClientOrderSummary {
  const dto = record(value, 'order summary');
  return {
    id: decimal(dto['id'], POSITIVE_ID, 'id'),
    orderNumber: nonEmptyString(dto['order_number'], 'order_number'),
    createdAt: timestamp(dto['created_at'], 'created_at'),
    status: enumValue(dto['status'], STATUSES, 'status'),
    paymentMode: enumValue(dto['payment_mode'], PAYMENT_MODES, 'payment_mode'),
    paymentStatus: enumValue(dto['payment_status'], PAYMENT_STATUSES, 'payment_status'),
    totalTtcCents: decimal(dto['total_ttc_cents'], CENTS, 'total_ttc_cents'),
  };
}

function mapClientOrderItem(value: unknown): ClientOrderItem {
  const dto = record(value, 'order item');
  const price = dto['unit_price_cents'];
  if (typeof price !== 'number' || !Number.isSafeInteger(price) || price < 0) {
    throw new TypeError('unit_price_cents is invalid');
  }
  const productUnit = enumValue(dto['product_unit'], PRODUCT_UNITS, 'product_unit');
  const quantity = decimal(dto['quantity'], DECIMAL, 'quantity');
  const pricingModel = enumValue(dto['pricing_model'], PRICING_MODELS, 'pricing_model');
  const packageWeightKg = nullableDecimal(dto['package_weight_kg'], PACKAGE_WEIGHT, 'package_weight_kg');
  validateLinePricing(pricingModel, productUnit, quantity, packageWeightKg);
  return {
    productReference: nonEmptyString(dto['product_reference'], 'product_reference'),
    productName: nonEmptyString(dto['product_name'], 'product_name'),
    productDetail: nullableString(dto['product_detail'], 'product_detail'),
    productOrigin: nullableString(dto['product_origin'], 'product_origin'),
    productUnit,
    quantity,
    unitPriceCents: price,
    vatRate: decimal(dto['vat_rate'], DECIMAL, 'vat_rate'),
    lineHtExactCents: decimal(dto['line_ht_exact_cents'], DECIMAL, 'line_ht_exact_cents'),
    lineTotalCents: decimal(dto['line_total_cents'], CENTS, 'line_total_cents'),
    pricingModel,
    packageWeightKg,
  };
}

function nullableDecimal(value: unknown, pattern: RegExp, name: string): string | null {
  return value === null ? null : decimal(value, pattern, name);
}

function validateLinePricing(
  pricingModel: ClientLinePricingModel,
  unit: (typeof PRODUCT_UNITS)[number],
  quantity: string,
  packageWeightKg: string | null,
): void {
  // LEGACY préserve les anciennes quantités/unités ; PACKAGE_V2 impose les invariants de
  // conditionnement introduits plus tard, sans réinterpréter l'historique.
  if (pricingModel === 'LEGACY') {
    if (packageWeightKg !== null) throw new TypeError('legacy package weight is invalid');
    return;
  }
  if (!['KG', 'PIECE', 'COLIS', 'BOUTEILLE'].includes(unit)) throw new TypeError('package v2 unit is invalid');
  if (!/^([1-9][0-9]*)(?:\.0+)?$/.test(quantity)) throw new TypeError('package v2 quantity is invalid');
  if (unit === 'KG') {
    if (packageWeightKg === null || !/[1-9]/.test(packageWeightKg)) throw new TypeError('package v2 weight is invalid');
  } else if (packageWeightKg !== null) {
    throw new TypeError('discrete package weight is invalid');
  }
}

function mapPublicOrderEvent(value: unknown): PublicOrderEvent {
  // Seuls les événements publics forment la timeline client ; les événements internes restent
  // hors de ce modèle.
  const dto = record(value, 'timeline event');
  return {
    eventType: enumValue(dto['event_type'], EVENT_TYPES, 'event_type'),
    createdAt: timestamp(dto['created_at'], 'timeline.created_at'),
  };
}

function record(value: unknown, name: string): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new TypeError(`${name} is invalid`);
  return value as Record<string, unknown>;
}

function nonEmptyString(value: unknown, name: string): string {
  if (typeof value !== 'string' || value === '') throw new TypeError(`${name} is invalid`);
  return value;
}

function nullableString(value: unknown, name: string): string | null {
  if (value === null) return null;
  return nonEmptyString(value, name);
}

function decimal(value: unknown, pattern: RegExp, name: string): string {
  const text = nonEmptyString(value, name);
  if (!pattern.test(text)) throw new TypeError(`${name} is invalid`);
  return text;
}

function enumValue<T extends string>(value: unknown, allowed: readonly T[], name: string): T {
  if (typeof value !== 'string' || !allowed.includes(value as T)) throw new TypeError(`${name} is invalid`);
  return value as T;
}

function safePositiveNumber(value: unknown, name: string): number {
  if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 1) throw new TypeError(`${name} is invalid`);
  return value;
}

function timestamp(value: unknown, name: string): Date {
  const text = nonEmptyString(value, name);
  if (!TIMESTAMP.test(text)) throw new TypeError(`${name} is invalid`);
  const parsed = new Date(text);
  if (isNaN(parsed.getTime())) throw new TypeError(`${name} is invalid`);
  return parsed;
}
