import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminInvoicesApiService } from './admin-invoices-api.service';

// HttpTestingController supplies persisted Invoice snapshots locally while the service validates exact string totals, pricing models and PDF transport without a real backend.
describe('AdminInvoicesApiService', () => {
  it('loads an invoice by its order without changing string identifiers', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    service.getByOrder('9007199254740993').subscribe(value => expect(value.id).toBe('9007199254740995'));
    const request = http.expectOne('/admin/orders/9007199254740993/invoice');
    expect(request.request.method).toBe('GET');
    request.flush({
      id: '9007199254740995',
      items: [],
      totals: {
        total_ht_cents: '100',
        total_vat_cents: '8',
        cash_rounding_cents: '2',
        total_ttc_cents: '110',
        credit_applied_cents: '3',
        amount_due_cents: '107',
        total_ttc_rounding_policy: 'CASH_0_05',
      },
    });
    http.verify();
  });

  it('rejects an invalid persisted rounding contract', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    let received: unknown;
    service.getByOrder('7').subscribe({ error: (error: unknown) => (received = error) });
    http.expectOne('/admin/orders/7/invoice').flush({
      id: '9',
      totals: {
        total_ht_cents: '100',
        total_vat_cents: '8',
        cash_rounding_cents: '2',
        total_ttc_cents: '110',
        credit_applied_cents: '0',
        amount_due_cents: '110',
        total_ttc_rounding_policy: 'CENT',
      },
    });
    expect(received).toBeInstanceOf(TypeError);
    http.verify();
  });

  it('validates exact settlement totals, including NUMERIC(21,0)', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    const valid = [
      ['1000', '0', '1000'],
      ['1000', '103', '897'],
      ['1000', '1000', '0'],
      ['999999999999999999999', '1', '999999999999999999998'],
    ];
    for (const [total, credit, due] of valid) {
      let received: unknown;
      service.getByOrder('7').subscribe((invoice) => (received = invoice));
      http.expectOne('/admin/orders/7/invoice').flush({
        items: [],
        totals: {
          total_ht_cents: total,
          total_vat_cents: '0',
          cash_rounding_cents: '0',
          total_ttc_cents: total,
          credit_applied_cents: credit,
          amount_due_cents: due,
          total_ttc_rounding_policy: 'CENT',
        },
      });
      expect(received).toBeDefined();
    }
    http.verify();
  });

  it('accepts known pricing models and positive integer PACKAGE_V2 quantities', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    let received: unknown;
    service.getByOrder('7').subscribe((invoice) => (received = invoice));
    http.expectOne('/admin/orders/7/invoice').flush(invoiceResponse([
      { pricing_model: 'PACKAGE_V2', quantity: '3.000' },
      { pricing_model: 'LEGACY', quantity: '1.500' },
    ]));
    expect(received).toBeDefined();
    http.verify();
  });

  it('maps the persisted seller logo to the browser-facing API namespace', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    let logoUrl: string | null | undefined;
    service.getByOrder('7').subscribe((invoice) => (logoUrl = invoice.seller.logo_url));
    http.expectOne('/admin/orders/7/invoice').flush({
      ...invoiceResponse([]),
      seller: { logo_url: '/admin/orders/7/invoice/logo' },
    });
    expect(logoUrl).toBe('/api/admin/orders/7/invoice/logo');
    http.verify();
  });

  it('rejects an unknown pricing model or a fractional PACKAGE_V2 quantity', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    for (const item of [
      { pricing_model: 'UNKNOWN', quantity: '3.000' },
      { pricing_model: 'PACKAGE_V2', quantity: '3.500' },
    ]) {
      let received: unknown;
      service.getByOrder('7').subscribe({ error: (error: unknown) => (received = error) });
      http.expectOne('/admin/orders/7/invoice').flush(invoiceResponse([item]));
      expect(received).toBeInstanceOf(TypeError);
    }
    http.verify();
  });

  it('rejects malformed or inconsistent settlement totals', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    for (const [credit, due] of [
      ['-1', '1001'],
      ['1.0', '999'],
      ['1e2', '900'],
      [' 1', '999'],
      ['103', '898'],
    ]) {
      let received: unknown;
      service.getByOrder('7').subscribe({ error: (error: unknown) => (received = error) });
      http.expectOne('/admin/orders/7/invoice').flush({
        totals: {
          total_ht_cents: '1000',
          total_vat_cents: '0',
          cash_rounding_cents: '0',
          total_ttc_cents: '1000',
          credit_applied_cents: credit,
          amount_due_cents: due,
          total_ttc_rounding_policy: 'CENT',
        },
      });
      expect(received).toBeInstanceOf(TypeError);
    }
    http.verify();
  });

  it('generates and exposes the PDF URL without handling the CSRF token itself', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    service.generatePdf('9007199254740993').subscribe(value => expect(value.has_pdf).toBeTrue());
    const request = http.expectOne('/admin/orders/9007199254740993/invoice/pdf');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toBeNull();
    expect(request.request.headers.has('X-CSRF-Token')).toBeFalse();
    request.flush({ has_pdf: true });
    expect(service.pdfUrl('9007199254740993')).toBe('/api/admin/orders/9007199254740993/invoice/pdf');
    http.verify();
  });
});

function invoiceResponse(items: readonly object[]) {
  return {
    items,
    totals: {
      total_ht_cents: '1000', total_vat_cents: '0', cash_rounding_cents: '0',
      total_ttc_cents: '1000', credit_applied_cents: '0', amount_due_cents: '1000',
      total_ttc_rounding_policy: 'CENT',
    },
  };
}
