import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { CheckoutApiService, CHECKOUT_IDEMPOTENCY_KEY_FACTORY } from './checkout-api.service';

// HttpTestingController fixes the exact checkout payload and idempotency header, then simulates the backend response without network access.
describe('CheckoutApiService', () => {
  let service: CheckoutApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: CHECKOUT_IDEMPOTENCY_KEY_FACTORY, useValue: () => 'generated-key' },
      ],
    });
    service = TestBed.inject(CheckoutApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('posts only company and product quantities with the exact idempotency header', () => {
    service
      .checkout(
        {
          company_id: null,
          items: [{ product_id: '9007199254740993', quantity: '25' }],
        },
        'attempt-key',
      )
      .subscribe();

    const pending = http.expectOne('/orders/checkout');
    expect(pending.request.method).toBe('POST');
    expect(pending.request.headers.get('Idempotency-Key')).toBe('attempt-key');
    expect(pending.request.body).toEqual({
      company_id: null,
      items: [{ product_id: '9007199254740993', quantity: '25' }],
    });
    expect(JSON.stringify(pending.request.body)).not.toContain('price');
    pending.flush(validResponse());
  });

  it('maps identifiers and definitive totals as exact strings', () => {
    let result: unknown;
    service.checkout({ company_id: null, items: [] }, 'key').subscribe((value) => (result = value));
    http.expectOne('/orders/checkout').flush(validResponse());

    expect(result).toEqual({
      orderId: '9007199254740993',
      orderNumber: 'FS-20260907-ABC',
      status: 'PENDING',
      paymentStatus: 'PENDING',
      totalTtcCents: '9223372036854775807',
    });
  });

  it('rejects a malformed success response', () => {
    let received: unknown;
    service.checkout({ company_id: null, items: [] }, 'key').subscribe({
      error: (error: unknown) => (received = error),
    });
    http.expectOne('/orders/checkout').flush({ order: { id: 12 }, items: [], events: [] });
    expect(received).toBeInstanceOf(TypeError);
  });

  it('rejects an inconsistent CENT rounding response', () => {
    let received: unknown;
    service.checkout({ company_id: null, items: [] }, 'key').subscribe({
      error: (error: unknown) => (received = error),
    });
    const response = validResponse() as { order: { totals: Record<string, string> } };
    response.order.totals['cash_rounding_cents'] = '2';
    http.expectOne('/orders/checkout').flush(response);
    expect(received).toBeInstanceOf(TypeError);
  });

  it('uses the injectable idempotency key factory', () => {
    expect(service.newIdempotencyKey()).toBe('generated-key');
  });
});

function validResponse(): object {
  return {
    order: {
      id: '9007199254740993',
      order_number: 'FS-20260907-ABC',
      status: 'PENDING',
      payment_status: 'PENDING',
      totals: {
        total_ttc_cents: '9223372036854775807',
        cash_rounding_cents: '0',
        total_ttc_rounding_policy: 'CENT',
      },
    },
    items: [],
    events: [],
  };
}
