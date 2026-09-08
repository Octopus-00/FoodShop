import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { ClientOrdersApiService } from './client-orders-api.service';

describe('ClientOrdersApiService', () => {
  it('uses only the client list and detail GET routes', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(ClientOrdersApiService);
    const http = TestBed.inject(HttpTestingController);
    service.listOrders(2, 40).subscribe();
    const list = http.expectOne('/orders?page=2&limit=40');
    expect(list.request.method).toBe('GET');
    list.flush({ items: [], page: 2, limit: 40, total: '0' });
    service.getOrder('9223372036854775807').subscribe({ error: () => undefined });
    const detail = http.expectOne('/orders/9223372036854775807');
    expect(detail.request.method).toBe('GET');
    detail.flush({}, { status: 404, statusText: 'Not Found' });
    http.verify();
  });
});
