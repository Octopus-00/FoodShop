// Une Invoice possède son propre contrat financier ; elle n'est pas une projection recalculée
// du panier ni une simple vue de l'Order.
export interface ClientInvoiceWireDTO {
  readonly id: string;
  readonly invoice_number: string;
  readonly invoice_date: string;
  readonly issued_at: string;
  readonly order_number: string;
  readonly seller: unknown;
  readonly customer: unknown;
  readonly billing_address: unknown;
  readonly payment_mode: string;
  readonly payment_status: string;
  readonly items: readonly unknown[];
  readonly vat_summaries: readonly unknown[];
  readonly totals: ClientInvoiceTotalsWireDTO;
  readonly has_pdf: boolean;
}

export interface ClientInvoiceTotalsWireDTO {
  readonly total_ht_cents: string;
  readonly total_vat_cents: string;
  readonly cash_rounding_cents: string;
  readonly total_ttc_cents: string;
  readonly credit_applied_cents: string;
  readonly amount_due_cents: string;
  readonly total_ttc_rounding_policy: 'CENT' | 'CASH_0_05';
}
