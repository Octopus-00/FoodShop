import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { ShopStatusApiService, shopStatusFromDto } from './shop-status-api.service';

describe('ShopStatusApiService', () => {
  let api: ShopStatusApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    api = TestBed.inject(ShopStatusApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('uses no context for the main account and one canonical string for Employee', () => {
    api.getStatus().subscribe();
    const main = http.expectOne('/shop/company-status');
    expect(main.request.params.has('company_id')).toBeFalse();
    main.flush({ open: true, timezone: 'Europe/Zurich' });
    api.getStatus('9007199254740993').subscribe();
    const employee = http.expectOne('/shop/company-status?company_id=9007199254740993');
    expect(employee.request.params.get('company_id')).toBe('9007199254740993');
    employee.flush({
      open: false,
      timezone: 'Europe/Zurich',
    });
  });

  it('maps the exact contract and rejects malformed payloads', () => {
    expect(shopStatusFromDto({ open: true, timezone: 'Europe/Zurich' })).toEqual({
      open: true,
      timezone: 'Europe/Zurich',
    });
    expect(() => shopStatusFromDto({ open: true, timezone: '' })).toThrowError(TypeError);
  });
});
