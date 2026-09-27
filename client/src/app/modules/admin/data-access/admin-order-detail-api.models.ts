// Ce DTO transporte l'historique de la commande, ses lignes snapshot et la chronologie de ses événements.
export interface AdminOrderDetailDto {
  readonly id: string;
  readonly order_number: string;
  readonly customer_user_id: string;
  readonly company_id: string | null;
  readonly created_by_user_id: string;
  readonly customer_type: 'INDIVIDUAL' | 'COMPANY';
  readonly status: string;
  readonly payment_mode: string;
  readonly payment_status: string;
  readonly planned_delivery_date: string;
  readonly customer: {
    readonly number: string | null;
    readonly name: string | null;
    readonly email: string | null;
    readonly phone: string | null;
  };
  readonly delivery_address: {
    readonly address: string;
    readonly postal_code: string;
    readonly locality: string;
    readonly country: string;
  };
  readonly totals: {
    readonly total_ht_exact_cents: string;
    readonly total_ht_cents: string;
    readonly total_vat_cents: string;
    readonly cash_rounding_cents: string;
    readonly total_ttc_cents: string;
    readonly total_ttc_rounding_policy: 'CENT' | 'CASH_0_05';
  };
  readonly created_at: string;
  readonly updated_at: string;
  readonly items: readonly AdminOrderItemDto[];
  readonly events: readonly AdminOrderEventDto[];
}
/** Photographie de la ligne commandée : nom, unité, prix et TVA ne sont pas relus depuis le Product courant. */
export interface AdminOrderItemDto {
  readonly id: string;
  readonly product_id: string | null;
  readonly product_reference: string;
  readonly product_name: string;
  readonly product_detail: string | null;
  readonly product_origin: string | null;
  readonly product_unit: string;
  readonly quantity: string;
  readonly unit_price_cents: number;
  readonly vat_rate: string;
  readonly line_ht_exact_cents: string;
  readonly line_total_cents: string;
  readonly created_at: string;
}
export interface AdminOrderEventDto {
  readonly id: string;
  readonly event_type: string;
  readonly created_by_user_id: string | null;
  readonly created_at: string;
  readonly item: AdminOrderEventItemChangeDto | null;
}
export interface AdminOrderEventItemChangeDto {
  readonly order_item_id: string;
  readonly product_id: string;
  readonly reference: string;
  readonly name: string;
  readonly quantity_before: string | null;
  readonly quantity_after: string | null;
}
export type AdminOrderEventType =
  | 'CREATED'
  | 'VALIDATED'
  | 'PREPARATION_STARTED'
  | 'DELIVERY_STARTED'
  | 'DELIVERED'
  | 'CANCELLED'
  | 'ITEM_ADDED'
  | 'ITEM_UPDATED'
  | 'ITEM_REMOVED'
  | 'PAYMENT_RECEIVED'
  | 'PAYMENT_SETTLED_BY_CREDIT';
export interface AdminOrderEvent {
  readonly id: string;
  readonly event_type: AdminOrderEventType;
  readonly created_by_user_id: string | null;
  readonly created_at: string;
  readonly item: AdminOrderEventItemChange | null;
}
export interface AdminOrderEventItemChange {
  readonly orderItemId: string;
  readonly productId: string;
  readonly reference: string;
  readonly name: string;
  readonly quantityBefore: string | null;
  readonly quantityAfter: string | null;
}
export interface AdminOrderDetail {
  readonly id: string;
  readonly orderNumber: string;
  readonly customerUserId: string;
  readonly companyId: string | null;
  readonly createdByUserId: string;
  readonly customerType: 'INDIVIDUAL' | 'COMPANY';
  readonly status: string;
  readonly paymentMode: string;
  readonly paymentStatus: string;
  readonly plannedDeliveryDate: string;
  readonly customer: AdminOrderDetailDto['customer'];
  readonly deliveryAddress: AdminOrderDetailDto['delivery_address'];
  readonly totals: AdminOrderDetailDto['totals'];
  readonly createdAt: Date;
  // Conserver le texte exact évite de perdre les microsecondes PostgreSQL avant
  // de le renvoyer comme jeton de concurrence optimiste.
  readonly updatedAt: string;
  readonly items: readonly AdminOrderItemDto[];
  readonly events: readonly AdminOrderEvent[];
}
