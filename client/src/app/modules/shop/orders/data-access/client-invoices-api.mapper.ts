import {
  ClientInvoice,
  ClientInvoiceItem,
  ClientInvoiceProductUnit,
  ClientInvoiceVATSummary,
} from '../models/client-invoices.models';
import { ClientPaymentMode, ClientPaymentStatus } from '../models/client-orders.models';
import { ClientLinePricingModel } from '../models/client-orders.models';
import { clientCivilDate } from '../models/client-order-formatters';

const POSITIVE_ID = /^[1-9][0-9]*$/;
const CENTS = /^(0|[1-9][0-9]{0,20})$/;
const DECIMAL = /^(0|[1-9][0-9]*)(\.[0-9]+)?$/;
const PACKAGE_WEIGHT = /^(0|[1-9][0-9]*)(\.[0-9]{1,3})?$/;
const DATE_ONLY = /^\d{4}-\d{2}-\d{2}$/;
const TIMESTAMP = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/;
const PAYMENT_MODES: readonly ClientPaymentMode[] = ['INVOICE', 'DELIVERY'];
const PAYMENT_STATUSES: readonly ClientPaymentStatus[] = ['PENDING', 'PAID', 'OVERDUE'];
const PRODUCT_UNITS: readonly ClientInvoiceProductUnit[] = ['KG', 'G', 'L', 'ML', 'PIECE', 'BOUTEILLE', 'COLIS'];
const PRICING_MODELS: readonly ClientLinePricingModel[] = ['LEGACY', 'PACKAGE_V2'];
const CASH_ROUNDING = /^-?[0-2]$/;
const TTC_POLICIES = ['CENT', 'CASH_0_05'] as const;

export function mapClientInvoice(value: unknown): ClientInvoice {
  // Cette frontière valide l'intégralité du document avant affichage et conserve les montants
  // NUMERIC sous forme de chaînes exactes.
  const dto = record(value, 'invoice');
  const seller = record(dto['seller'], 'seller');
  const customer = record(dto['customer'], 'customer');
  const billing = record(dto['billing_address'], 'billing_address');
  const totals = record(dto['totals'], 'totals');
  if (!Array.isArray(dto['items']) || !Array.isArray(dto['vat_summaries'])) {
    throw new TypeError('invoice collections are invalid');
  }
  const cashRounding = decimal(totals['cash_rounding_cents'], CASH_ROUNDING, 'totals.cash_rounding_cents');
  const ttcPolicy = enumValue(totals['total_ttc_rounding_policy'], TTC_POLICIES, 'totals.total_ttc_rounding_policy');
  const totalTtcCents = decimal(totals['total_ttc_cents'], CENTS, 'totals.total_ttc_cents');
  const creditAppliedCents = decimal(totals['credit_applied_cents'], CENTS, 'totals.credit_applied_cents');
  const amountDueCents = decimal(totals['amount_due_cents'], CENTS, 'totals.amount_due_cents');
  if (ttcPolicy === 'CENT' && cashRounding !== '0') throw new TypeError('invoice cash rounding is invalid');
  // Un avoir est un règlement appliqué : il réduit le solde sans réécrire le TTC historique.
  if (BigInt(creditAppliedCents) + BigInt(amountDueCents) !== BigInt(totalTtcCents)) {
    throw new TypeError('invoice settlement totals are invalid');
  }
  return {
    id: decimal(dto['id'], POSITIVE_ID, 'id'),
    invoiceNumber: nonEmptyString(dto['invoice_number'], 'invoice_number'),
    invoiceDate: dateOnly(dto['invoice_date'], 'invoice_date'),
    issuedAt: timestamp(dto['issued_at'], 'issued_at'),
    orderNumber: nonEmptyString(dto['order_number'], 'order_number'),
    seller: {
      legalName: nonEmptyString(seller['legal_name'], 'seller.legal_name'),
      address: nonEmptyString(seller['address'], 'seller.address'),
      postalCode: nonEmptyString(seller['postal_code'], 'seller.postal_code'),
      locality: nonEmptyString(seller['locality'], 'seller.locality'),
      country: nonEmptyString(seller['country'], 'seller.country'),
      uid: nullableString(seller['uid'], 'seller.uid'),
      vatNumber: nullableString(seller['vat_number'], 'seller.vat_number'),
      email: nonEmptyString(seller['email'], 'seller.email'),
      phone: nonEmptyString(seller['phone'], 'seller.phone'),
      hasLogo: booleanValue(seller['has_logo'], 'seller.has_logo'),
    },
    customer: {
      number: nullableString(customer['number'], 'customer.number'),
      name: nullableString(customer['name'], 'customer.name'),
      email: nullableString(customer['email'], 'customer.email'),
      phone: nullableString(customer['phone'], 'customer.phone'),
    },
    billingAddress: {
      address: nonEmptyString(billing['address'], 'billing_address.address'),
      postalCode: nonEmptyString(billing['postal_code'], 'billing_address.postal_code'),
      locality: nonEmptyString(billing['locality'], 'billing_address.locality'),
      country: nonEmptyString(billing['country'], 'billing_address.country'),
    },
    paymentMode: enumValue(dto['payment_mode'], PAYMENT_MODES, 'payment_mode'),
    paymentStatus: enumValue(dto['payment_status'], PAYMENT_STATUSES, 'payment_status'),
    items: dto['items'].map(mapItem),
    vatSummaries: dto['vat_summaries'].map(mapVAT),
    totals: {
      totalHtCents: decimal(totals['total_ht_cents'], CENTS, 'totals.total_ht_cents'),
      totalVatCents: decimal(totals['total_vat_cents'], CENTS, 'totals.total_vat_cents'),
      cashRoundingCents: cashRounding,
      totalTtcCents,
      creditAppliedCents,
      amountDueCents,
      totalTtcRoundingPolicy: ttcPolicy,
    },
    hasPdf: booleanValue(dto['has_pdf'], 'has_pdf'),
  };
}

function mapItem(value: unknown): ClientInvoiceItem {
  const dto = record(value, 'invoice item');
  const productUnit = enumValue(dto['product_unit'], PRODUCT_UNITS, 'item.product_unit');
  const quantity = decimal(dto['quantity'], DECIMAL, 'item.quantity');
  const pricingModel = enumValue(dto['pricing_model'], PRICING_MODELS, 'item.pricing_model');
  const packageWeightKg = nullableDecimal(dto['package_weight_kg'], PACKAGE_WEIGHT, 'item.package_weight_kg');
  validateLinePricing(pricingModel, productUnit, quantity, packageWeightKg);
  return {
    id: decimal(dto['id'], POSITIVE_ID, 'item.id'),
    productId: nullableID(dto['product_id'], 'item.product_id'),
    productReference: nonEmptyString(dto['product_reference'], 'item.product_reference'),
    productName: nonEmptyString(dto['product_name'], 'item.product_name'),
    productDetail: nullableString(dto['product_detail'], 'item.product_detail'),
    productOrigin: nullableString(dto['product_origin'], 'item.product_origin'),
    productUnit,
    quantity,
    unitPriceCents: decimal(dto['unit_price_cents'], CENTS, 'item.unit_price_cents'),
    vatRate: decimal(dto['vat_rate'], DECIMAL, 'item.vat_rate'),
    lineHtExactCents: decimal(dto['line_ht_exact_cents'], DECIMAL, 'item.line_ht_exact_cents'),
    totalHtCents: decimal(dto['total_ht_cents'], CENTS, 'item.total_ht_cents'),
    totalVatCents: decimal(dto['total_vat_cents'], CENTS, 'item.total_vat_cents'),
    totalTtcCents: decimal(dto['total_ttc_cents'], CENTS, 'item.total_ttc_cents'),
    pricingModel,
    packageWeightKg,
  };
}

function nullableDecimal(value: unknown, pattern: RegExp, name: string): string | null {
  return value === null ? null : decimal(value, pattern, name);
}

function validateLinePricing(
  pricingModel: ClientLinePricingModel,
  unit: ClientInvoiceProductUnit,
  quantity: string,
  packageWeightKg: string | null,
): void {
  // La facture peut contenir des lignes LEGACY et PACKAGE_V2 : leur cohérence est contrôlée
  // selon le contrat qui existait lors de l'émission.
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

function mapVAT(value: unknown): ClientInvoiceVATSummary {
  const dto = record(value, 'vat summary');
  return {
    vatRate: decimal(dto['vat_rate'], DECIMAL, 'vat.vat_rate'),
    taxableBaseExactCents: decimal(dto['taxable_base_exact_cents'], DECIMAL, 'vat.taxable_base_exact_cents'),
    taxableBaseCents: decimal(dto['taxable_base_cents'], CENTS, 'vat.taxable_base_cents'),
    vatAmountCents: decimal(dto['vat_amount_cents'], CENTS, 'vat.vat_amount_cents'),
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
  return value === null ? null : nonEmptyString(value, name);
}

function nullableID(value: unknown, name: string): string | null {
  return value === null ? null : decimal(value, POSITIVE_ID, name);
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

function booleanValue(value: unknown, name: string): boolean {
  if (typeof value !== 'boolean') throw new TypeError(`${name} is invalid`);
  return value;
}

function timestamp(value: unknown, name: string): Date {
  const text = nonEmptyString(value, name);
  if (!TIMESTAMP.test(text)) throw new TypeError(`${name} is invalid`);
  const parsed = new Date(text);
  if (Number.isNaN(parsed.getTime())) throw new TypeError(`${name} is invalid`);
  return parsed;
}

function dateOnly(value: unknown, name: string): string {
  // invoice_date est une date civile ; la validation partagée empêche une normalisation UTC.
  const text = nonEmptyString(value, name);
  if (!DATE_ONLY.test(text)) throw new TypeError(`${name} is invalid`);
  try {
    clientCivilDate(text);
  } catch {
    throw new TypeError(`${name} is invalid`);
  }
  return text;
}
