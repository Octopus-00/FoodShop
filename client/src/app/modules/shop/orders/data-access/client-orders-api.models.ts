// Ces DTO décrivent le transport JSON historique. Le mapper les valide avant que les pages
// manipulent des dates, statuts et montants typés.
export interface ClientOrderSummaryDto {
  readonly id: string;
  readonly order_number: string;
  readonly created_at: string;
  readonly status: string;
  readonly payment_mode: string;
  readonly payment_status: string;
  readonly total_ttc_cents: string;
}

export interface ClientOrderPageDto {
  readonly items: readonly ClientOrderSummaryDto[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}

export interface ClientOrderDetailDto extends Omit<ClientOrderSummaryDto, 'total_ttc_cents'> {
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
  readonly items: readonly {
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
    readonly pricing_model: string;
    readonly package_weight_kg: string | null;
  }[];
  readonly totals: {
    readonly total_ht_exact_cents: string;
    readonly total_ht_cents: string;
    readonly total_vat_cents: string;
    readonly cash_rounding_cents: string;
    readonly total_ttc_cents: string;
    readonly total_ttc_rounding_policy: 'CENT' | 'CASH_0_05';
  };
  readonly timeline: readonly {
    readonly event_type: string;
    readonly created_at: string;
  }[];
}
