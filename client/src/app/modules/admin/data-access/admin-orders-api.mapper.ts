import { AdminOrder, AdminOrdersCursorPage, AdminOrdersCursorPageDto, AdminOrdersPage, AdminOrdersPageDto } from './admin-orders-api.models';

const POSITIVE_ID = /^[1-9][0-9]*$/;
const NON_NEGATIVE_INTEGER = /^(0|[1-9][0-9]*)$/;

/** Valide les projections de liste avant de les exposer aux pages Admin. */
export function mapAdminOrdersPage(dto: AdminOrdersPageDto): AdminOrdersPage {
  if (
    !Number.isSafeInteger(dto.page) ||
    dto.page < 1 ||
    !Number.isSafeInteger(dto.limit) ||
    dto.limit < 1 ||
    !NON_NEGATIVE_INTEGER.test(dto.total) ||
    !Array.isArray(dto.items)
  ) {
    throw new Error('Invalid admin orders response');
  }
  return Object.freeze({
    items: Object.freeze(dto.items.map(mapAdminOrder)),
    page: dto.page,
    limit: dto.limit,
    total: dto.total,
  });
}

// La présence des curseurs doit rester cohérente avec les indicateurs de navigation retournés.
export function mapAdminOrdersCursorPage(dto: AdminOrdersCursorPageDto): AdminOrdersCursorPage {
  if (
    !Number.isSafeInteger(dto.limit) || dto.limit < 1 || dto.limit > 100 ||
    !Array.isArray(dto.items) ||
    (dto.next_cursor !== null && (typeof dto.next_cursor !== 'string' || dto.next_cursor === '')) ||
    (dto.previous_cursor !== null && (typeof dto.previous_cursor !== 'string' || dto.previous_cursor === '')) ||
    typeof dto.has_next !== 'boolean' || typeof dto.has_previous !== 'boolean' ||
    dto.has_next !== (dto.next_cursor !== null) ||
    dto.has_previous !== (dto.previous_cursor !== null)
  ) {
    throw new Error('Invalid admin orders cursor response');
  }
  return Object.freeze({
    items: Object.freeze(dto.items.map(mapAdminOrder)),
    limit: dto.limit,
    nextCursor: dto.next_cursor,
    previousCursor: dto.previous_cursor,
    hasNext: dto.has_next,
    hasPrevious: dto.has_previous,
  });
}

function mapAdminOrder(dto: AdminOrdersPageDto['items'][number]): AdminOrder {
  const createdAt = new Date(dto.created_at);
  if (
    !POSITIVE_ID.test(dto.id) ||
    !NON_NEGATIVE_INTEGER.test(dto.total_ttc_cents) ||
    Number.isNaN(createdAt.getTime()) ||
    (dto.customer_type !== 'INDIVIDUAL' && dto.customer_type !== 'COMPANY')
  ) {
    throw new Error('Invalid admin order response');
  }
  return Object.freeze({
    id: dto.id,
    orderNumber: dto.order_number,
    customerType: dto.customer_type,
    customerDisplayName: dto.customer_display_name,
    companyName: dto.company_name,
    status: dto.status,
    paymentMode: dto.payment_mode,
    paymentStatus: dto.payment_status,
    totalTtcCents: dto.total_ttc_cents,
    createdAt,
    plannedDeliveryDate: dto.planned_delivery_date,
  });
}
