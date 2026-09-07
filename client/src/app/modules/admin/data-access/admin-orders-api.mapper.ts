import { AdminOrder, AdminOrdersPage, AdminOrdersPageDto } from './admin-orders-api.models';

const POSITIVE_ID = /^[1-9][0-9]*$/;
const NON_NEGATIVE_INTEGER = /^(0|[1-9][0-9]*)$/;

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
