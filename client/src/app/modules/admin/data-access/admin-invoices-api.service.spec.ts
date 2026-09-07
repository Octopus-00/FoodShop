import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminInvoicesApiService } from './admin-invoices-api.service';

describe('AdminInvoicesApiService', () => {
  it('loads an invoice by its order without changing string identifiers', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminInvoicesApiService), http = TestBed.inject(HttpTestingController);
    service.getByOrder('9007199254740993').subscribe(value => expect(value.id).toBe('9007199254740995'));
    const request = http.expectOne('/admin/orders/9007199254740993/invoice');
    expect(request.request.method).toBe('GET');
    request.flush({ id:'9007199254740995' });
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
    expect(service.pdfUrl('9007199254740993')).toBe('/admin/orders/9007199254740993/invoice/pdf');
    http.verify();
  });
});
