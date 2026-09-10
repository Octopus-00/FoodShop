import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminCompanyPackagingApiService } from './admin-company-packaging-api.service';

describe('AdminCompanyPackagingApiService', () => {
  let service: AdminCompanyPackagingApiService;
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    service = TestBed.inject(AdminCompanyPackagingApiService);
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());

  it('loads the Company balance', () => {
    service.getBalance('9007199254740993').subscribe((items) => expect(items[0].balance).toBe(0n));
    const request = http.expectOne('/admin/companies/9007199254740993/packaging-balance');
    expect(request.request.method).toBe('GET');
    request.flush({ items: [{ packaging_type_id: '1', name: 'G1', unit_value_cents: 1000, active: true, sort_order: 1, balance: '0' }] });
  });

  it('loads movement history', () => {
    service.getMovements('8').subscribe((items) => expect(items).toEqual([]));
    const request = http.expectOne('/admin/companies/8/packaging-movements');
    expect(request.request.method).toBe('GET'); request.flush({ items: [] });
  });

  it('posts a manual movement without inventing an Order', () => {
    const body = { packaging_type_id: '1', movement_type: 'RETURN' as const, quantity: 5, occurred_at: '2026-09-10T08:00:00Z', reason: 'Retour' };
    service.createMovement('8', body).subscribe((result) => expect(result.balance).toBe(-5n));
    const request = http.expectOne('/admin/companies/8/packaging-movements');
    expect(request.request.method).toBe('POST'); expect(request.request.body).toEqual(body); expect(request.request.body.order_id).toBeUndefined();
    request.flush({ movement: { id: '2', packaging_type_id: '1', packaging_type_name: 'G1', movement_type: 'RETURN', quantity_delta: '-5', occurred_at: body.occurred_at, order_id: null, reason: 'Retour', created_by_user_id: '7', created_at: body.occurred_at }, balance: '-5' });
  });
});
