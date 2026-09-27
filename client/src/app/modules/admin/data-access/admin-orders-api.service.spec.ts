import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminOrdersApiService } from './admin-orders-api.service';

// HttpTestingController captures cursor, filter and mutation requests, then flushes DTOs locally; these tests never contact a backend.
describe('AdminOrdersApiService', () => {
  let service: AdminOrdersApiService;
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(AdminOrdersApiService);
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());
  it('maps exact BIGINT strings and query parameters', () => {
    service.list(2, 40, 'PENDING').subscribe((page) => {
      expect(page.total).toBe('9007199254740993');
      expect(page.items[0].id).toBe('9223372036854775807');
      expect(page.items[0].totalTtcCents).toBe('999999999999999999999');
    });
    const request = http.expectOne('/admin/orders?page=2&limit=40&status=PENDING');
    expect(request.request.method).toBe('GET');
    request.flush({
      items: [
        {
          id: '9223372036854775807',
          order_number: 'FS-20260907-ABC123',
          customer_type: 'COMPANY',
          customer_display_name: 'Entreprise',
          company_name: 'Entreprise',
          status: 'PENDING',
          payment_mode: 'INVOICE',
          payment_status: 'PENDING',
          total_ttc_cents: '999999999999999999999',
          created_at: '2026-09-07T10:00:00Z',
          planned_delivery_date: '2026-09-08',
        },
      ],
      page: 2,
      limit: 40,
      total: '9007199254740993',
    });
  });
  it('propagates HTTP errors', () => {
    let received: unknown;
    service.list(1, 40, null).subscribe({ error: (error: unknown) => (received = error) });
    http.expectOne('/admin/orders?page=1&limit=40').flush({}, { status: 500, statusText: 'Error' });
    expect(received).toBeInstanceOf(HttpErrorResponse);
  });

  it('sends cursor mode and every supported filter without page or total', () => {
    service.listCursor({
      limit: 40, cursor: 'opaque-token', status: 'PENDING', q: 'FS-2026',
      customerType: 'COMPANY', createdFrom: '2026-09-01', createdTo: '2026-09-19',
    }).subscribe((result) => {
      expect(result.items[0].customerType).toBe('COMPANY');
      expect(result.nextCursor).toBe('next-token');
      expect(result.previousCursor).toBe('previous-token');
      expect(result.hasNext).toBeTrue();
      expect(result.hasPrevious).toBeTrue();
      expect('total' in result).toBeFalse();
    });
    const request = http.expectOne((candidate) => {
      const params = candidate.params;
      return candidate.url === '/admin/orders' && params.get('mode') === 'cursor' &&
        params.get('limit') === '40' && params.get('cursor') === 'opaque-token' &&
        params.get('status') === 'PENDING' && params.get('q') === 'FS-2026' &&
        params.get('customer_type') === 'COMPANY' &&
        params.get('created_from') === '2026-09-01' &&
        params.get('created_to') === '2026-09-19' && !params.has('page');
    });
    expect(request.request.method).toBe('GET');
    request.flush(cursorDto('next-token', 'previous-token'));
  });

  it('omits absent filters and maps nullable cursors', () => {
    service.listCursor({ limit: 40 }).subscribe((result) => {
      expect(result.nextCursor).toBeNull();
      expect(result.previousCursor).toBeNull();
      expect(result.hasNext).toBeFalse();
      expect(result.hasPrevious).toBeFalse();
      expect(result.items.length).toBe(1);
    });
    const request = http.expectOne('/admin/orders?mode=cursor&limit=40');
    expect(request.request.params.keys()).toEqual(['mode', 'limit']);
    request.flush(cursorDto(null, null));
  });

  it('rejects malformed cursor envelopes', () => {
    let received: unknown;
    service.listCursor({ limit: 40 }).subscribe({ error: (error: unknown) => (received = error) });
    http.expectOne('/admin/orders?mode=cursor&limit=40').flush({
      ...cursorDto(null, null), has_next: true,
    });
    expect(received).toEqual(jasmine.any(Error));
  });

  it('gets and maps one order detail from a relative URL', () => {
    service.getOrder('9223372036854775807').subscribe((order) => {
      expect(order.id).toBe('9223372036854775807');
      expect(order.items[0].quantity).toBe('5.000');
      expect(order.totals.total_ttc_cents).toBe('6551');
    });
    http.expectOne('/admin/orders/9223372036854775807').flush(detailDto());
  });
  it('validates with an empty POST body and leaves CSRF to the interceptor', () => {
    service.validateOrder('3466').subscribe();
    const request = http.expectOne('/admin/orders/3466/validate');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toBeNull();
    request.flush(null, { status: 204, statusText: 'No Content' });
  });
  it('marks an order paid with its exact optimistic-lock version', () => {
    const updatedAt = '2026-09-07T10:00:00.123456Z';
    service.markPaid('3466', updatedAt).subscribe();
    const request = http.expectOne('/admin/orders/3466/mark-paid');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ expected_updated_at: updatedAt });
    request.flush(null, { status: 204, statusText: 'No Content' });
  });
  it('starts preparation with its exact optimistic-lock version', () => {
    const updatedAt = '2026-09-07T10:00:00.123456Z';
    service.startPreparation('3466', updatedAt).subscribe();
    const request = http.expectOne('/admin/orders/3466/start-preparation');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ expected_updated_at: updatedAt });
    request.flush(null, { status: 204, statusText: 'No Content' });
  });
  it('propagates a start preparation conflict unchanged', () => {
    let received: unknown;
    service.startPreparation('3466', '2026-09-07T10:00:00Z').subscribe({
      error: (error: unknown) => (received = error),
    });
    http
      .expectOne('/admin/orders/3466/start-preparation')
      .flush({ error: { code: 'invalid_state' } }, { status: 409, statusText: 'Conflict' });
    expect(received).toBeInstanceOf(HttpErrorResponse);
  });
  it('starts delivery with its exact optimistic-lock version', () => {
    const updatedAt = '2026-09-07T10:00:00.123456Z';
    service.startDelivery('3466', updatedAt).subscribe();
    const request = http.expectOne('/admin/orders/3466/start-delivery');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ expected_updated_at: updatedAt });
    request.flush(null, { status: 204, statusText: 'No Content' });
  });
  it('propagates a start delivery conflict unchanged', () => {
    let received: unknown;
    service.startDelivery('3466', '2026-09-07T10:00:00Z').subscribe({
      error: (error: unknown) => (received = error),
    });
    http
      .expectOne('/admin/orders/3466/start-delivery')
      .flush({ error: { code: 'invalid_state' } }, { status: 409, statusText: 'Conflict' });
    expect(received).toBeInstanceOf(HttpErrorResponse);
  });
  it('marks an order delivered with its exact optimistic-lock version', () => {
    const updatedAt = '2026-09-07T10:00:00.123456Z';
    service.markDelivered('3466', updatedAt).subscribe();
    const request = http.expectOne('/admin/orders/3466/mark-delivered');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ expected_updated_at: updatedAt });
    request.flush(null, { status: 204, statusText: 'No Content' });
  });
  it('sends every Company packaging type including zero quantities', () => {
    const updatedAt = '2026-09-07T10:00:00.123456Z';
    service.markDelivered('3466', updatedAt, [
      { packagingTypeId: '9223372036854775807', deliveredQuantity: 14, returnedQuantity: 17 },
      { packagingTypeId: '2', deliveredQuantity: 0, returnedQuantity: 0 },
    ]).subscribe();
    const request = http.expectOne('/admin/orders/3466/mark-delivered');
    expect(request.request.body).toEqual({
      expected_updated_at: updatedAt,
      packaging: [
        { packaging_type_id: '9223372036854775807', delivered_quantity: 14, returned_quantity: 17 },
        { packaging_type_id: '2', delivered_quantity: 0, returned_quantity: 0 },
      ],
    });
    request.flush(null, { status: 204, statusText: 'No Content' });
  });
  it('propagates a mark delivered conflict unchanged', () => {
    let received: unknown;
    service.markDelivered('3466', '2026-09-07T10:00:00Z').subscribe({
      error: (error: unknown) => (received = error),
    });
    http
      .expectOne('/admin/orders/3466/mark-delivered')
      .flush({ error: { code: 'invalid_state' } }, { status: 409, statusText: 'Conflict' });
    expect(received).toBeInstanceOf(HttpErrorResponse);
  });
  it('cancels an order with its exact optimistic-lock version and propagates errors', () => {
    const updatedAt = '2026-09-07T10:00:00.123456Z';
    service.cancelOrder('3466', updatedAt).subscribe();
    const request = http.expectOne('/admin/orders/3466/cancel');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ expected_updated_at: updatedAt });
    request.flush(null, { status: 204, statusText: 'No Content' });

    let received: unknown;
    service.cancelOrder('3466', updatedAt).subscribe({ error: (error) => (received = error) });
    http.expectOne('/admin/orders/3466/cancel').flush(
      { error: { code: 'invalid_state' } },
      { status: 409, statusText: 'Conflict' },
    );
    expect(received).toBeInstanceOf(HttpErrorResponse);
  });
  it('sends exact edit bodies and maps each authoritative response', () => {
    const updatedAt = '2026-09-07T10:00:00.123456Z';
    service
      .addOrderItem('3466', '77', '3', updatedAt)
      .subscribe((x) => expect(x.id).toBe('9223372036854775807'));
    const add = http.expectOne('/admin/orders/3466/items');
    expect(add.request.method).toBe('POST');
    expect(add.request.body).toEqual({
      product_id: '77',
      quantity: '3',
      expected_updated_at: updatedAt,
    });
    add.flush(detailDto());

    service.updateOrderItem('3466', '2', '5', updatedAt).subscribe();
    const update = http.expectOne('/admin/orders/3466/items/2');
    expect(update.request.method).toBe('PATCH');
    expect(update.request.body).toEqual({ quantity: '5', expected_updated_at: updatedAt });
    update.flush(detailDto());

    service.removeOrderItem('3466', '2', updatedAt).subscribe();
    const remove = http.expectOne('/admin/orders/3466/items/2');
    expect(remove.request.method).toBe('DELETE');
    expect(remove.request.body).toEqual({ expected_updated_at: updatedAt });
    remove.flush(detailDto());
  });
});

function cursorDto(next: string | null, previous: string | null) {
  return {
    items: [{
      id: '9223372036854775807', order_number: 'FS-20260919-ABC123',
      customer_type: 'COMPANY', customer_display_name: 'Entreprise', company_name: 'Entreprise',
      status: 'PENDING', payment_mode: 'INVOICE', payment_status: 'PENDING',
      total_ttc_cents: '999999999999999999999', created_at: '2026-09-19T10:00:00Z',
      planned_delivery_date: '2026-09-20',
    }],
    limit: 40, next_cursor: next, previous_cursor: previous,
    has_next: next !== null, has_previous: previous !== null,
  };
}

function detailDto() {
  return {
    id: '9223372036854775807',
    order_number: 'FS-20260907-ABC123',
    customer_user_id: '1',
    company_id: null,
    created_by_user_id: '1',
    customer_type: 'INDIVIDUAL',
    status: 'PENDING',
    payment_mode: 'DELIVERY',
    payment_status: 'PENDING',
    planned_delivery_date: '2026-09-08',
    customer: { number: null, name: 'Client Test', email: null, phone: null },
    delivery_address: {
      address: 'Rue 1',
      postal_code: '1000',
      locality: 'Lausanne',
      country: 'CH',
    },
    totals: {
      total_ht_exact_cents: '6060.000',
      total_ht_cents: '6060',
      total_vat_cents: '491',
      cash_rounding_cents: '0',
      total_ttc_cents: '6551',
      total_ttc_rounding_policy: 'CENT',
    },
    created_at: '2026-09-07T10:00:00Z',
    updated_at: '2026-09-07T10:00:00Z',
    items: [
      {
        id: '2',
        product_id: null,
        product_reference: 'REF',
        product_name: 'Produit snapshot',
        product_detail: null,
        product_origin: null,
        product_unit: 'KG',
        quantity: '5.000',
        unit_price_cents: 1212,
        vat_rate: '8.10',
        line_ht_exact_cents: '6060.000',
        line_total_cents: '6060',
        created_at: '2026-09-07T10:00:00Z',
      },
    ],
    events: [
      {
        id: '3',
        event_type: 'CREATED',
        created_by_user_id: '1',
        created_at: '2026-09-07T10:00:00Z',
        item: null,
      },
    ],
  };
}
