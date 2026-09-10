import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { AdminPackagingTypesApiService } from './admin-packaging-types-api.service';

describe('AdminPackagingTypesApiService', () => {
  it('reads the relative Admin endpoint', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(AdminPackagingTypesApiService);
    const http = TestBed.inject(HttpTestingController);
    service.listActive().subscribe((items) => expect(items[0].id).toBe('1'));
    const request = http.expectOne('/admin/packaging-types');
    expect(request.request.method).toBe('GET');
    request.flush({ items: [{ id: '1', name: 'IFCO LL', unit_value_cents: 320, active: true, sort_order: 1 }] });
    http.verify();
  });
});
