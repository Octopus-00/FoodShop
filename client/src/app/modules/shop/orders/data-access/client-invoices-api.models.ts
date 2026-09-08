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
  readonly totals: unknown;
  readonly has_pdf: boolean;
}
