import {
  AdminClaim,
  AdminClaimDetail,
  AdminClaimDetailDto,
  AdminClaimDetailItem,
  AdminClaimDetailItemDto,
  AdminClaimDto,
  AdminClaimEvent,
  AdminClaimEventDto,
  AdminClaimEventType,
  AdminClaimOrder,
  AdminClaimOrderDto,
  AdminClaimOutcome,
  AdminClaimOutcomeDto,
  AdminClaimOutcomeType,
  AdminClaimReason,
  AdminClaimsPage,
  AdminClaimsPageDto,
  AdminClaimStatus,
  AdminClaimSummary,
  AdminClaimSummaryDto,
  AdminClaimSummaryItem,
  AdminClaimSummaryItemDto,
  AdminCreditNote,
  AdminCreditNoteDto,
} from './admin-claims-api.models';

const ID = /^[1-9][0-9]*$/;
const QUANTITY = /^(0|[1-9][0-9]*)\.[0-9]{3}$/;
const MONEY = /^(0|[1-9][0-9]*)$/;
const EXACT_MONEY = /^(0|[1-9][0-9]*)\.[0-9]{3}$/;
const VAT = /^(0|[1-9][0-9]*)\.[0-9]{2}$/;
const REASONS = new Set<AdminClaimReason>([
  'MISSING_PRODUCT', 'WRONG_PRODUCT', 'QUALITY_PROBLEM', 'WEIGHT_PROBLEM', 'DAMAGED_PRODUCT', 'OTHER',
]);
const STATUSES = new Set<AdminClaimStatus>(['OPEN', 'ACCEPTED', 'REFUSED']);
const EVENTS = new Set<AdminClaimEventType>(['CREATED', 'ACCEPTED', 'REFUSED']);
const OUTCOMES = new Set<AdminClaimOutcomeType>(['CREDIT_NOTE', 'REPLACEMENT']);
const invalid = (): never => { throw new Error('Invalid admin claims response'); };

export function mapAdminClaim(dto: AdminClaimDto): AdminClaim {
  if (!isObject(dto) || !ID.test(dto.id) || !ID.test(dto.order_id) || !ID.test(dto.order_item_id) ||
      !ID.test(dto.created_by_admin_user_id) || !REASONS.has(dto.reason) || !STATUSES.has(dto.status) ||
      !isPositiveQuantity(dto.claimed_quantity) || !isNullableString(dto.description) ||
      !isNullableString(dto.decision_comment) ||
      (dto.resolved_by_admin_user_id !== null && !ID.test(dto.resolved_by_admin_user_id))) invalid();
  const createdAt = date(dto.created_at), updatedAt = date(dto.updated_at);
  const resolvedAt = dto.resolved_at === null ? null : date(dto.resolved_at);
  if ((dto.resolved_at === null) !== (dto.resolved_by_admin_user_id === null)) invalid();
  return Object.freeze({
    id: dto.id, order_id: dto.order_id, order_item_id: dto.order_item_id,
    reason: dto.reason, description: dto.description, status: dto.status,
    claimed_quantity: dto.claimed_quantity, created_by_admin_user_id: dto.created_by_admin_user_id,
    resolved_by_admin_user_id: dto.resolved_by_admin_user_id, decision_comment: dto.decision_comment,
    createdAt, updatedAt, resolvedAt,
  });
}

export function mapAdminClaimsPage(dto: AdminClaimsPageDto): AdminClaimsPage {
  if (!isObject(dto) || !Array.isArray(dto.items) || !Number.isSafeInteger(dto.page) || dto.page < 1 ||
      !Number.isSafeInteger(dto.limit) || dto.limit < 1 || !MONEY.test(dto.total)) invalid();
  return Object.freeze({
    items: Object.freeze(dto.items.map(mapSummary)), page: dto.page, limit: dto.limit, total: dto.total,
  });
}

export function mapAdminClaimDetail(dto: AdminClaimDetailDto): AdminClaimDetail {
  if (!isObject(dto) || !Array.isArray(dto.events)) invalid();
  const claim = mapAdminClaim(dto.claim);
  const events = dto.events.map(mapEvent);
  const outcome = dto.outcome === null ? null : mapOutcome(dto.outcome);
  const creditNote = dto.credit_note === null ? null : mapCreditNote(dto.credit_note);
  if (events.some((event) => event.claimId !== claim.id)) invalid();
  const unresolved = claim.resolvedAt === null && claim.resolved_by_admin_user_id === null;
  const resolved = claim.resolvedAt !== null && claim.resolved_by_admin_user_id !== null;
  if (claim.status === 'OPEN' && (!unresolved || outcome !== null || creditNote !== null)) invalid();
  if (claim.status === 'REFUSED' && (!resolved || outcome !== null || creditNote !== null)) invalid();
  if (claim.status === 'ACCEPTED' && (!resolved || outcome === null || outcome.claimId !== claim.id)) invalid();
  if (claim.status === 'ACCEPTED' && outcome?.type === 'REPLACEMENT' && creditNote !== null) invalid();
  if (claim.status === 'ACCEPTED' && outcome?.type === 'CREDIT_NOTE' &&
      (creditNote === null || creditNote.claimOutcomeId !== outcome.id)) invalid();
  return Object.freeze({
    claim, order: mapOrder(dto.order), item: mapDetailItem(dto.item), events: Object.freeze(events), outcome, creditNote,
  });
}

function mapSummary(dto: AdminClaimSummaryDto): AdminClaimSummary {
  if (!isObject(dto)) invalid();
  return Object.freeze({ claim: mapAdminClaim(dto.claim), order: mapOrder(dto.order), item: mapSummaryItem(dto.item) });
}

function mapOrder(dto: AdminClaimOrderDto): AdminClaimOrder {
  if (!isObject(dto) || !nonEmpty(dto.number) || !ID.test(dto.customer_user_id) ||
      (dto.company_id !== null && !ID.test(dto.company_id)) || !ID.test(dto.created_by_user_id) ||
      !isNullableString(dto.customer_number) || !isNullableString(dto.customer_name) ||
      !isNullableString(dto.customer_email) || !isNullableString(dto.customer_phone)) invalid();
  return Object.freeze({
    number: dto.number, customerUserId: dto.customer_user_id, companyId: dto.company_id,
    createdByUserId: dto.created_by_user_id, customerNumber: dto.customer_number,
    customerName: dto.customer_name, customerEmail: dto.customer_email, customerPhone: dto.customer_phone,
  });
}

function mapSummaryItem(dto: AdminClaimSummaryItemDto): AdminClaimSummaryItem {
  if (!isObject(dto) || !nonEmpty(dto.product_reference) || !nonEmpty(dto.product_name) ||
      !nonEmpty(dto.product_unit) || !isPositiveQuantity(dto.ordered_quantity)) invalid();
  return Object.freeze({ productReference: dto.product_reference, productName: dto.product_name,
    productUnit: dto.product_unit, orderedQuantity: dto.ordered_quantity });
}

function mapDetailItem(dto: AdminClaimDetailItemDto): AdminClaimDetailItem {
  const summary = mapSummaryItem(dto);
  if (!isNullableString(dto.product_detail) || !isNullableString(dto.product_origin) ||
      !Number.isSafeInteger(dto.unit_price_cents) || dto.unit_price_cents < 0 || !VAT.test(dto.vat_rate) ||
      !EXACT_MONEY.test(dto.line_ht_exact_cents) || !MONEY.test(dto.line_total_cents)) invalid();
  return Object.freeze({ ...summary, productDetail: dto.product_detail, productOrigin: dto.product_origin,
    unitPriceCents: dto.unit_price_cents, vatRate: dto.vat_rate,
    lineHTExactCents: dto.line_ht_exact_cents, lineTotalCents: dto.line_total_cents });
}

function mapEvent(dto: AdminClaimEventDto): AdminClaimEvent {
  if (!isObject(dto) || !ID.test(dto.id) || !ID.test(dto.claim_id) || !EVENTS.has(dto.event_type) ||
      !ID.test(dto.created_by_admin_user_id)) invalid();
  return Object.freeze({ id: dto.id, claimId: dto.claim_id, eventType: dto.event_type,
    createdByAdminUserId: dto.created_by_admin_user_id, createdAt: date(dto.created_at) });
}

function mapOutcome(dto: AdminClaimOutcomeDto): AdminClaimOutcome {
  if (!isObject(dto) || !ID.test(dto.id) || !ID.test(dto.claim_id) || !OUTCOMES.has(dto.type) ||
      !ID.test(dto.created_by_admin_user_id)) invalid();
  return Object.freeze({ id: dto.id, claimId: dto.claim_id, type: dto.type,
    createdByAdminUserId: dto.created_by_admin_user_id, createdAt: date(dto.created_at) });
}

function mapCreditNote(dto: AdminCreditNoteDto): AdminCreditNote {
  if (!isObject(dto) || !ID.test(dto.id) || !ID.test(dto.claim_outcome_id) || !ID.test(dto.source_invoice_id) ||
      !ID.test(dto.created_by_admin_user_id) || (dto.owner_user_id !== null && !ID.test(dto.owner_user_id)) ||
      (dto.owner_company_id !== null && !ID.test(dto.owner_company_id)) ||
      (dto.owner_user_id === null) === (dto.owner_company_id === null) ||
      !MONEY.test(dto.initial_amount_cents) || dto.initial_amount_cents === '0' ||
      !MONEY.test(dto.remaining_amount_cents) || BigInt(dto.remaining_amount_cents) > BigInt(dto.initial_amount_cents)) invalid();
  return Object.freeze({
    id: dto.id, claimOutcomeId: dto.claim_outcome_id, sourceInvoiceId: dto.source_invoice_id,
    ownerUserId: dto.owner_user_id, ownerCompanyId: dto.owner_company_id,
    initialAmountCents: dto.initial_amount_cents, remainingAmountCents: dto.remaining_amount_cents,
    createdByAdminUserId: dto.created_by_admin_user_id, createdAt: date(dto.created_at),
  });
}

function date(value: unknown): Date {
  if (typeof value !== 'string') return invalid();
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) invalid();
  return parsed;
}
function isPositiveQuantity(value: unknown): value is string { return typeof value === 'string' && QUANTITY.test(value) && value !== '0.000'; }
function isNullableString(value: unknown): value is string | null { return value === null || typeof value === 'string'; }
function nonEmpty(value: unknown): value is string { return typeof value === 'string' && value.trim() !== ''; }
function isObject(value: unknown): value is Record<string, unknown> { return typeof value === 'object' && value !== null; }
