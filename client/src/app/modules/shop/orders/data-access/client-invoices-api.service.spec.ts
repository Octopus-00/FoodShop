import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { ClientInvoicesApiService } from './client-invoices-api.service';

describe('ClientInvoicesApiService', () => {
  it('loads through the client boundary and keeps URL identifiers encoded', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(ClientInvoicesApiService);
    const http = TestBed.inject(HttpTestingController);
    let id = '';
    service.getInvoice('9007199254740993').subscribe((invoice) => (id = invoice.id));
    http.expectOne('/orders/9007199254740993/invoice').flush(invoiceDTO());
    expect(id).toBe('9223372036854775807');
    expect(service.invoiceLogoUrl('9/../2')).toBe('/api/orders/9%2F..%2F2/invoice/logo');
    expect(service.invoicePdfUrl('9/../2')).toBe('/api/orders/9%2F..%2F2/invoice/pdf');
    http.verify();
  });
});

function invoiceDTO() {
  return {
    id: '9223372036854775807', invoice_number: 'INV-20260908-A1B2C3', invoice_date: '2026-09-08', issued_at: '2026-09-08T10:00:00Z', order_number: 'FS-48C',
    seller: { legal_name: 'FoodShop', address: 'Rue 1', postal_code: '1000', locality: 'Lausanne', country: 'CH', uid: null, vat_number: null, email: 'seller@example.invalid', phone: '+41000', has_logo: false },
    customer: { number: null, name: 'Client', email: null, phone: null }, billing_address: { address: 'Rue 2', postal_code: '2000', locality: 'Neuchâtel', country: 'CH' },
    payment_mode: 'INVOICE', payment_status: 'PENDING', items: [], vat_summaries: [], totals: { total_ht_cents: '0', total_vat_cents: '0', cash_rounding_cents: '0', total_ttc_cents: '0', credit_applied_cents: '0', amount_due_cents: '0', total_ttc_rounding_policy: 'CENT' }, has_pdf: false,
  };
}
