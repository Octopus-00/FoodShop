// id pilote les routes techniques ; order_number est la référence métier affichée et recherchée.
export interface AdminOrderDto {
  readonly id: string;
  readonly order_number: string;
  readonly customer_type: 'INDIVIDUAL' | 'COMPANY';
  readonly customer_display_name: string;
  readonly company_name: string | null;
  readonly status: string;
  readonly payment_mode: string;
  readonly payment_status: string;
  readonly total_ttc_cents: string;
  readonly created_at: string;
  readonly planned_delivery_date: string;
}

export interface AdminOrdersPageDto {
  readonly items: readonly AdminOrderDto[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}

export interface AdminOrder {
  readonly id: string;
  readonly orderNumber: string;
  readonly customerType: 'INDIVIDUAL' | 'COMPANY';
  readonly customerDisplayName: string;
  readonly companyName: string | null;
  readonly status: string;
  readonly paymentMode: string;
  readonly paymentStatus: string;
  readonly totalTtcCents: string;
  readonly createdAt: Date;
  readonly plannedDeliveryDate: string;
}

export interface AdminOrdersPage {
  readonly items: readonly AdminOrder[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}

export type AdminOrderStatusFilter = 'PENDING' | null;

/** Contrat de la liste scalable : filtres normalisés et curseur opaque fourni par l'API. */
export interface AdminOrdersCursorRequest {
  readonly limit: number;
  readonly cursor?: string;
  readonly status?: 'PENDING';
  readonly q?: string;
  readonly customerType?: 'INDIVIDUAL' | 'COMPANY';
  readonly createdFrom?: string;
  readonly createdTo?: string;
}

export interface AdminOrdersCursorPageDto {
  readonly items: readonly AdminOrderDto[];
  readonly limit: number;
  readonly next_cursor: string | null;
  readonly previous_cursor: string | null;
  readonly has_next: boolean;
  readonly has_previous: boolean;
}

export interface AdminOrdersCursorPage {
  readonly items: readonly AdminOrder[];
  readonly limit: number;
  readonly nextCursor: string | null;
  readonly previousCursor: string | null;
  readonly hasNext: boolean;
  readonly hasPrevious: boolean;
}
