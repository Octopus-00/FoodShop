// Projection financière rattachée à l'Order ; ses lignes conservent leur modèle de pricing historique.
export interface AdminInvoice {
  readonly id: string;
  readonly invoice_number: string;
  readonly order_id: string;
  readonly order_number: string;
  readonly invoice_date: string;
  readonly issued_at: string;
  readonly seller: { readonly legal_name:string; readonly address:string; readonly postal_code:string; readonly locality:string; readonly country:string; readonly uid:string|null; readonly vat_number:string|null; readonly email:string; readonly phone:string; readonly has_logo:boolean; readonly logo_url:string|null };
  readonly customer: { readonly number:string|null; readonly name:string|null; readonly email:string|null; readonly phone:string|null };
  readonly billing_address: { readonly address:string; readonly postal_code:string; readonly locality:string; readonly country:string };
  readonly payment_mode: string;
  readonly payment_status: string;
  readonly items: readonly AdminInvoiceItem[];
  readonly vat_summaries: readonly AdminInvoiceVAT[];
  readonly totals: { readonly total_ht_cents:string; readonly total_vat_cents:string; readonly cash_rounding_cents:string; readonly total_ttc_cents:string; readonly credit_applied_cents:string; readonly amount_due_cents:string; readonly total_ttc_rounding_policy:'CENT'|'CASH_0_05' };
  readonly has_pdf: boolean;
  readonly pdf_status: 'AVAILABLE' | 'READY_TO_GENERATE' | 'NOT_READY';
}
// LEGACY et PACKAGE_V2 coexistent pour afficher chaque facture selon le contrat utilisé lors de son émission.
export type AdminInvoicePricingModel = 'LEGACY' | 'PACKAGE_V2';
export interface AdminInvoiceItem { readonly id:string; readonly product_id:string|null; readonly product_reference:string; readonly product_name:string; readonly product_detail:string|null; readonly product_origin:string|null; readonly product_unit:string; readonly quantity:string; readonly unit_price_cents:string; readonly vat_rate:string; readonly line_ht_exact_cents:string; readonly total_ht_cents:string; readonly total_vat_cents:string; readonly total_ttc_cents:string; readonly pricing_model:AdminInvoicePricingModel }
export interface AdminInvoiceVAT { readonly vat_rate:string; readonly taxable_base_exact_cents:string; readonly taxable_base_cents:string; readonly vat_amount_cents:string }
