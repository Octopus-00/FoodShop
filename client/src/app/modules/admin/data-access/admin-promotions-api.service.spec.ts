import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminPromotionsApiService } from './admin-promotions-api.service';

describe('AdminPromotionsApiService', () => {
  let api: AdminPromotionsApiService;
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    api = TestBed.inject(AdminPromotionsApiService);
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());

  it('maps products with and without promotion and preserves exact identifiers', () => {
    api.list({ page: 2, limit: 40, search: 'bio', status: '', customerType: 'COMPANY' }).subscribe((page) => {
      expect(page.total).toBe(9007199254740993n);
      expect(page.items[0].productId).toBe('9223372036854775807');
      expect(page.items[0].categoryName).toBe('Épicerie');
      expect(page.items[0].promotion?.minimumQuantity).toBe(3);
      expect(page.items[0].promotion?.startsAt?.toISOString()).toBe('2026-09-07T10:00:00.000Z');
      expect(page.items[1].promotion).toBeNull();
    });
    const request = http.expectOne((candidate) => candidate.url === '/admin/promotions');
    expect(request.request.params.get('page')).toBe('2');
    expect(request.request.params.get('q')).toBe('bio');
    expect(request.request.params.get('customer_type')).toBe('COMPANY');
    request.flush({
      items: [
        {
          promotion_id: '7', product_id: '9223372036854775807', reference: 'REF', product_name: 'Bio',
          category_name: 'Épicerie', subcategory_name: 'Bio', normal_price_net_cents: 500,
          promotional_price_net_cents: 400, minimum_quantity: 3, active: true, starts_at: '2026-09-07T10:00:00Z', ends_at: null,
          status: 'EFFECTIVE', effective: true, created_at: '2026-09-01T00:00:00Z', updated_at: '2026-09-01T00:00:00Z',
        },
        {
          promotion_id: null, product_id: '4', reference: 'SANS', product_name: 'Sans promotion',
          category_name: 'Épicerie', subcategory_name: 'Standard', normal_price_net_cents: 600,
          promotional_price_net_cents: null, minimum_quantity: null, active: null, starts_at: null, ends_at: null,
          status: 'NONE', effective: false, created_at: null, updated_at: null,
        },
      ], page: 2, limit: 40, total: '9007199254740993',
    });
  });

  it('uses Individual as the default audience', () => {
    api.list({ page: 1, limit: 40, search: '', status: '' }).subscribe();
    expect(http.expectOne('/admin/promotions?page=1&limit=40&customer_type=INDIVIDUAL').request.method).toBe('GET');
  });

  it('uses audience mutation endpoints', () => {
    api.create({ productId: '4', promotionalPriceNetCents: 400, minimumQuantity: 3, active: true, startsAt: null, endsAt: null }, 'COMPANY').subscribe();
    let request = http.expectOne('/admin/promotions?customer_type=COMPANY');
    expect(request.request.method).toBe('POST');
    expect(request.request.body.minimum_quantity).toBe(3);
    api.update('7', { promotionalPriceNetCents: 300, minimumQuantity: null, active: false, startsAt: null, endsAt: null }, 'COMPANY').subscribe();
    request = http.expectOne('/admin/promotions/7?customer_type=COMPANY');
    expect(request.request.method).toBe('PATCH');
    expect(request.request.body.minimum_quantity).toBeNull();
    api.disable('7', 'COMPANY').subscribe();
    expect(http.expectOne('/admin/promotions/7/disable?customer_type=COMPANY').request.method).toBe('POST');
  });
});
