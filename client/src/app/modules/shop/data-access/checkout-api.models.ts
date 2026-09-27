// La requête exprime l'intention minimale du panier ; la réponse porte la commande et les
// montants que le backend a effectivement validés et persistés.
export interface CheckoutRequestDto {
  readonly company_id: string | null;
  readonly items: readonly CheckoutItemRequestDto[];
}

export interface CheckoutItemRequestDto {
  readonly product_id: string;
  readonly quantity: string;
}

export interface CheckoutResponseDto {
  readonly order: CheckoutOrderDto;
  readonly items: readonly CheckoutOrderItemDto[];
  readonly events: readonly CheckoutEventDto[];
}

export interface CheckoutOrderDto {
  readonly id: string;
  readonly order_number: string;
  readonly customer_user_id: string;
  readonly company_id: string | null;
  readonly created_by_user_id: string;
  readonly status: string;
  readonly payment_mode: string;
  readonly payment_status: string;
  readonly customer: CheckoutCustomerDto;
  readonly delivery_address: CheckoutDeliveryAddressDto;
  readonly totals: CheckoutTotalsDto;
  readonly created_at: string;
  readonly updated_at: string;
}

export interface CheckoutCustomerDto {
  readonly number: string | null;
  readonly name: string | null;
  readonly email: string | null;
  readonly phone: string | null;
}

export interface CheckoutDeliveryAddressDto {
  readonly address: string;
  readonly postal_code: string;
  readonly locality: string;
  readonly country: string;
}

export interface CheckoutTotalsDto {
  readonly total_ht_exact_cents: string;
  readonly total_ht_cents: string;
  readonly total_vat_cents: string;
  readonly cash_rounding_cents: string;
  readonly total_ttc_cents: string;
  readonly total_ttc_rounding_policy: 'CENT' | 'CASH_0_05';
}

export interface CheckoutOrderItemDto {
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

export interface CheckoutEventDto {
  readonly id: string;
  readonly event_type: string;
  readonly created_by_user_id: string | null;
  readonly created_at: string;
}

export interface CheckoutResult {
  readonly orderId: string;
  readonly orderNumber: string;
  readonly status: string;
  readonly paymentStatus: string;
  readonly totalTtcCents: string;
}
