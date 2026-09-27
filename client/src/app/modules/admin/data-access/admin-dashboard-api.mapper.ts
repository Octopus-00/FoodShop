import { ADMIN_ORDER_STATUSES, AdminDashboard, AdminDashboardDto, AdminDashboardStatus } from './admin-dashboard-api.models';

const ID = /^[1-9][0-9]*$/;
const COUNT = /^(0|[1-9][0-9]*)$/;
const QUANTITY = /^(0|[1-9][0-9]*)(\.[0-9]{1,3})?$/;

/** Convertit les agrégats de transport en valeurs d'affichage sans recalculer les métriques métier. */
export function mapAdminDashboard(dto: AdminDashboardDto): AdminDashboard {
  const counts = [dto.summary.pending_orders, dto.summary.active_products, dto.summary.critical_stock_products, dto.summary.active_promotions, dto.summary.active_users];
  if (!counts.every((value) => COUNT.test(value)) || !Array.isArray(dto.recent_orders) || !Array.isArray(dto.orders_by_status) || !Array.isArray(dto.critical_stock)) throw new Error('Invalid admin dashboard response');
  const statuses = dto.orders_by_status.map((item) => {
    if (!isStatus(item.status) || !COUNT.test(item.count)) throw new Error('Invalid dashboard status');
    return Object.freeze({ status: item.status, count: item.count });
  });
  if (statuses.length !== ADMIN_ORDER_STATUSES.length || statuses.some((item, index) => item.status !== ADMIN_ORDER_STATUSES[index])) throw new Error('Invalid dashboard status distribution');
  return Object.freeze({
    summary: Object.freeze({ pendingOrders: counts[0], activeProducts: counts[1], criticalStockProducts: counts[2], activePromotions: counts[3], activeUsers: counts[4] }),
    recentOrders: Object.freeze(dto.recent_orders.map((item) => { const createdAt = new Date(item.created_at); if (!ID.test(item.id) || !COUNT.test(item.total_ttc_cents) || !isStatus(item.status) || Number.isNaN(createdAt.getTime()) || (item.customer_type !== 'INDIVIDUAL' && item.customer_type !== 'COMPANY')) throw new Error('Invalid recent order'); return Object.freeze({ id:item.id, orderNumber:item.order_number, customerDisplayName:item.customer_display_name, customerType:item.customer_type, totalTtcCents:item.total_ttc_cents, status:item.status, createdAt }); })),
    ordersByStatus: Object.freeze(statuses),
    criticalStock: Object.freeze(dto.critical_stock.map((item) => { if (!ID.test(item.id) || !QUANTITY.test(item.minimum_stock) || (item.quantity !== null && !QUANTITY.test(item.quantity)) || item.reference === '' || item.name === '' || item.unit === '') throw new Error('Invalid critical stock'); return Object.freeze({ id:item.id, reference:item.reference, name:item.name, unit:item.unit, quantity:item.quantity, minimumStock:item.minimum_stock }); })),
  });
}

function isStatus(value: string): value is AdminDashboardStatus { return ADMIN_ORDER_STATUSES.some((status) => status === value); }
