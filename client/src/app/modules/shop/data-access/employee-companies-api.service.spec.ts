import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { EmployeeCompaniesApiService } from './employee-companies-api.service';

describe('EmployeeCompaniesApiService', () => {
  let api: EmployeeCompaniesApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    api = TestBed.inject(EmployeeCompaniesApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('uses the self-service GET without body or query parameters', () => {
    let result: unknown;
    api.listEmployeeCompanies().subscribe((items) => (result = items));

    const request = http.expectOne('/shop/employee-companies');
    expect(request.request.method).toBe('GET');
    expect(request.request.body).toBeNull();
    expect(request.request.params.keys()).toEqual([]);
    request.flush({ items: [{ company_id: '9007199254740993', name: 'Entreprise A' }] });

    expect(result).toEqual([{ companyId: '9007199254740993', name: 'Entreprise A' }]);
  });
});
