import {
  AdminOrderDetail,
  AdminOrderDetailDto,
  AdminOrderEvent,
  AdminOrderEventDto,
  AdminOrderEventItemChange,
  AdminOrderEventItemChangeDto,
  AdminOrderEventType,
} from './admin-order-detail-api.models';
const ID = /^[1-9][0-9]*$/;
const MONEY = /^(0|[1-9][0-9]*)$/;
const QUANTITY = /^(0|[1-9][0-9]*)\.[0-9]{3}$/;
const CASH_ROUNDING = /^-?[0-2]$/;

/** Valide à l'exécution le snapshot Order imbriqué, ses montants, lignes et événements. */
export function mapAdminOrderDetail(dto: AdminOrderDetailDto): AdminOrderDetail {
  const createdAt = new Date(dto.created_at);
  const updatedAt = new Date(dto.updated_at);
  if (
    !ID.test(dto.id) ||
    !ID.test(dto.customer_user_id) ||
    !ID.test(dto.created_by_user_id) ||
    (dto.company_id !== null && !ID.test(dto.company_id)) ||
    !MONEY.test(dto.totals.total_ht_cents) ||
    !MONEY.test(dto.totals.total_vat_cents) ||
    !CASH_ROUNDING.test(dto.totals.cash_rounding_cents) ||
    !MONEY.test(dto.totals.total_ttc_cents) ||
    !isTTCRoundingPolicy(dto.totals.total_ttc_rounding_policy) ||
    (dto.totals.total_ttc_rounding_policy === 'CENT' && dto.totals.cash_rounding_cents !== '0') ||
    Number.isNaN(createdAt.getTime()) ||
    Number.isNaN(updatedAt.getTime()) ||
    !Array.isArray(dto.items) ||
    !Array.isArray(dto.events)
  ) {
    throw new Error('Invalid admin order detail response');
  }
  dto.items.forEach((item) => {
    if (
      !ID.test(item.id) ||
      (item.product_id !== null && !ID.test(item.product_id)) ||
      !QUANTITY.test(item.quantity) ||
      !MONEY.test(item.line_total_cents) ||
      !Number.isSafeInteger(item.unit_price_cents)
    )
      throw new Error('Invalid admin order item response');
  });
  const events = dto.events.map(mapAdminOrderEvent);
  return Object.freeze({
    id: dto.id,
    orderNumber: dto.order_number,
    customerUserId: dto.customer_user_id,
    companyId: dto.company_id,
    createdByUserId: dto.created_by_user_id,
    customerType: dto.customer_type,
    status: dto.status,
    paymentMode: dto.payment_mode,
    paymentStatus: dto.payment_status,
    plannedDeliveryDate: dto.planned_delivery_date,
    customer: Object.freeze(dto.customer),
    deliveryAddress: Object.freeze(dto.delivery_address),
    totals: Object.freeze(dto.totals),
    createdAt,
    updatedAt: dto.updated_at,
    items: Object.freeze([...dto.items]),
    events: Object.freeze(events),
  });
}

function isTTCRoundingPolicy(value: string): value is 'CENT' | 'CASH_0_05' {
  return value === 'CENT' || value === 'CASH_0_05';
}

function mapAdminOrderEvent(event: AdminOrderEventDto): AdminOrderEvent {
  if (
    !ID.test(event.id) ||
    !isAdminOrderEventType(event.event_type) ||
    (event.created_by_user_id !== null && !ID.test(event.created_by_user_id)) ||
    Number.isNaN(new Date(event.created_at).getTime())
  ) {
    throw new Error('Invalid admin order event response');
  }
  const item = mapAdminOrderEventItem(event.event_type, event.item);
  return Object.freeze({
    id: event.id,
    event_type: event.event_type,
    created_by_user_id: event.created_by_user_id,
    created_at: event.created_at,
    item,
  });
}

// Les formes before/after dépendent de l'événement et préservent l'historique des mutations de ligne.
function mapAdminOrderEventItem(
  eventType: AdminOrderEventType,
  item: AdminOrderEventItemChangeDto | null,
): AdminOrderEventItemChange | null {
  const itemEvent =
    eventType === 'ITEM_ADDED' || eventType === 'ITEM_UPDATED' || eventType === 'ITEM_REMOVED';
  if (!itemEvent) {
    if (item !== null) throw new Error('Invalid admin order event response');
    return null;
  }
  if (
    item === null ||
    !ID.test(item.order_item_id) ||
    !ID.test(item.product_id) ||
    item.reference.trim() === '' ||
    item.name.trim() === '' ||
    item.reference.length > 50 ||
    item.name.length > 255 ||
    (item.quantity_before !== null && !isPositiveQuantity(item.quantity_before)) ||
    (item.quantity_after !== null && !isPositiveQuantity(item.quantity_after)) ||
    (eventType === 'ITEM_ADDED' &&
      (item.quantity_before !== null || item.quantity_after === null)) ||
    (eventType === 'ITEM_UPDATED' &&
      (item.quantity_before === null ||
        item.quantity_after === null ||
        item.quantity_before === item.quantity_after)) ||
    (eventType === 'ITEM_REMOVED' &&
      (item.quantity_before === null || item.quantity_after !== null))
  ) {
    throw new Error('Invalid admin order event response');
  }
  return Object.freeze({
    orderItemId: item.order_item_id,
    productId: item.product_id,
    reference: item.reference,
    name: item.name,
    quantityBefore: item.quantity_before,
    quantityAfter: item.quantity_after,
  });
}

function isPositiveQuantity(value: string): boolean {
  return QUANTITY.test(value) && value !== '0.000';
}

function isAdminOrderEventType(value: string): value is AdminOrderEventType {
  switch (value) {
    case 'CREATED':
    case 'VALIDATED':
    case 'PREPARATION_STARTED':
    case 'DELIVERY_STARTED':
    case 'DELIVERED':
    case 'CANCELLED':
    case 'ITEM_ADDED':
    case 'ITEM_UPDATED':
    case 'ITEM_REMOVED':
    case 'PAYMENT_RECEIVED':
    case 'PAYMENT_SETTLED_BY_CREDIT':
      return true;
    default:
      return false;
  }
}
