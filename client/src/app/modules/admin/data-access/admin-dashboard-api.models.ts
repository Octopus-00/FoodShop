// Le DTO reflète la projection agrégée fournie par le backend ; le modèle rend ses valeurs utilisables par la page.
export const ADMIN_ORDER_STATUSES = [
  'PENDING', 'VALIDATED', 'PREPARATION', 'DELIVERY', 'DELIVERED', 'CANCELLED',
] as const;
export type AdminDashboardStatus = (typeof ADMIN_ORDER_STATUSES)[number];

export interface AdminDashboardDto {
  readonly summary: { readonly pending_orders: string; readonly active_products: string; readonly critical_stock_products: string; readonly active_promotions: string; readonly active_users: string };
  readonly recent_orders: readonly { readonly id: string; readonly order_number: string; readonly customer_display_name: string; readonly customer_type: 'INDIVIDUAL' | 'COMPANY'; readonly total_ttc_cents: string; readonly status: AdminDashboardStatus; readonly created_at: string }[];
  readonly orders_by_status: readonly { readonly status: AdminDashboardStatus; readonly count: string }[];
  readonly critical_stock: readonly { readonly id: string; readonly reference: string; readonly name: string; readonly unit: string; readonly quantity: string | null; readonly minimum_stock: string }[];
}

export interface AdminDashboard {
  readonly summary: { readonly pendingOrders: string; readonly activeProducts: string; readonly criticalStockProducts: string; readonly activePromotions: string; readonly activeUsers: string };
  readonly recentOrders: readonly { readonly id: string; readonly orderNumber: string; readonly customerDisplayName: string; readonly customerType: 'INDIVIDUAL' | 'COMPANY'; readonly totalTtcCents: string; readonly status: AdminDashboardStatus; readonly createdAt: Date }[];
  readonly ordersByStatus: readonly { readonly status: AdminDashboardStatus; readonly count: string }[];
  readonly criticalStock: readonly { readonly id: string; readonly reference: string; readonly name: string; readonly unit: string; readonly quantity: string | null; readonly minimumStock: string }[];
}
