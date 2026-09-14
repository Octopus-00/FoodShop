import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminCompaniesApiService } from './admin-companies-api.service';
import { AdminCreateCompanyRequest } from './admin-companies-api.models';

describe('AdminCompaniesApiService', () => {
  let api: AdminCompaniesApiService;
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    api = TestBed.inject(AdminCompaniesApiService);
    http = TestBed.inject(HttpTestingController);
  });

  it('lists and creates Company Employee associations with exact string identifiers', () => {
    const service = TestBed.inject(AdminCompaniesApiService);
    let listedID = '';
    service.listCompanyEmployees('9007199254740993').subscribe((items) => listedID = items[0].employee.id);
    const listRequest = http.expectOne('/admin/companies/9007199254740993/employees');
    listRequest.flush({ items: [associationDto('9223372036854775807')] });
    expect(listedID).toBe('9223372036854775807');

    let createdID = '';
    service.associateCompanyEmployee('9007199254740993', '9223372036854775807').subscribe((item) => createdID = item.employee.id);
    const createRequest = http.expectOne('/admin/companies/9007199254740993/employees');
    expect(createRequest.request.method).toBe('POST');
    expect(createRequest.request.body).toEqual({ employee_user_id: '9223372036854775807' });
    createRequest.flush(associationDto('9223372036854775807'));
    expect(createdID).toBe('9223372036854775807');
  });

  it('posts exact Employee permission lifecycle requests without altering timestamp precision', () => {
    const expected = '2026-09-09T12:00:00.123456Z';
    api.deactivateCompanyEmployee('9007199254740993', '9223372036854775807', expected).subscribe();
    const deactivate = http.expectOne('/admin/companies/9007199254740993/employees/9223372036854775807/deactivate');
    expect(deactivate.request.method).toBe('POST');
    expect(deactivate.request.body).toEqual({ expected_updated_at: expected });
    deactivate.flush(null);

    api.activateCompanyEmployee('9007199254740993', '9223372036854775807', expected).subscribe();
    const activate = http.expectOne('/admin/companies/9007199254740993/employees/9223372036854775807/activate');
    expect(activate.request.method).toBe('POST');
    expect(activate.request.body).toEqual({ expected_updated_at: expected });
    activate.flush(null);
  });

  it('rejects malformed Company Employee association responses', () => {
    const service = TestBed.inject(AdminCompaniesApiService);
    let failed = false;
    service.listCompanyEmployees('1').subscribe({ error: () => failed = true });
    http.expectOne('/admin/companies/1/employees').flush({ items: [{ employee: { id: 1 } }] });
    expect(failed).toBeTrue();
  });
  afterEach(() => http.verify());

  it('maps account, nullable fields and exact counts', () => {
    api.list({ page: 2, limit: 40, search: 'Co', active: 'false' }).subscribe((x) => {
      expect(x.total).toBe(9007199254740993n);
      expect(x.items[0].id).toBe('9223372036854775807');
      expect(x.items[0].employeeCount).toBe(9007199254740993n);
      expect(x.items[0].phone).toBeNull();
    });
    const request = http.expectOne((x) => x.url === '/admin/companies');
    expect(request.request.params.get('active')).toBe('false');
    expect(request.request.params.get('q')).toBe('Co');
    request.flush({ items: [{ id: '9223372036854775807', name: 'Co', main_account: { id: '9', email: 'a@example.invalid', first_name: 'A', last_name: 'B', active: true }, employee_count: '9007199254740993', address: 'Rue', postal_code: '1', locality: 'Ville', country: 'CH', phone: null, email: null, active: false, created_at: '2026-09-07T00:00:00Z', updated_at: '2026-09-07T00:00:00Z' }], page: 2, limit: 40, total: '9007199254740993' });
  });

  it('posts the nested contract and preserves BIGINT identifiers as strings', () => {
    const input = createRequest();
    api.createCompany(input).subscribe((company) => {
      expect(company.id).toBe('9223372036854775807');
      expect(company.mainAccount.id).toBe('9007199254740993');
      expect(company.passwordSetupStatus).toBe('INVITATION_SENT');
    });
    const request = http.expectOne('/admin/companies');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual(input);
    request.flush(createdEnvelope());
  });

  it('rejects a non-canonical identifier from the untrusted response', () => {
    let failed = false;
    api.createCompany(createRequest()).subscribe({ error: () => { failed = true; } });
    const envelope = createdEnvelope();
    envelope.company.id = '01';
    http.expectOne('/admin/companies').flush(envelope);
    expect(failed).toBeTrue();
  });

  it('gets a Company detail and preserves IDs and updated_at as exact strings', () => {
    api.getCompany('9007199254740993').subscribe((company) => {
      expect(company.id).toBe('9223372036854775807');
      expect(company.mainAccount.id).toBe('9007199254740993');
      expect(company.updatedAt).toBe('2026-09-09T12:00:00.123456Z');
    });
    http.expectOne('/admin/companies/9007199254740993').flush(detailEnvelope());
  });

  it('puts the exact update contract and maps the authoritative response', () => {
    const input = { name: 'Company', email: null, phone: null, address: 'Rue', postal_code: '1000', locality: 'Lausanne', country: 'Suisse', expected_updated_at: '2026-09-09T12:00:00.123456Z' };
    api.updateCompany('9007199254740993', input).subscribe((company) => expect(company.updatedAt).toBe('2026-09-09T12:00:00.123456Z'));
    const request = http.expectOne('/admin/companies/9007199254740993');
    expect(request.request.method).toBe('PUT'); expect(request.request.body).toEqual(input);
    request.flush(detailEnvelope());
  });

  it('posts the exact optimistic-locking body for activation transitions', () => {
    const expected = '2026-09-09T12:00:00.123456Z';
    api.deactivateCompany('9007199254740993', expected).subscribe();
    const deactivate = http.expectOne('/admin/companies/9007199254740993/deactivate');
    expect(deactivate.request.method).toBe('POST');
    expect(deactivate.request.body).toEqual({ expected_updated_at: expected });
    deactivate.flush(null);

    api.activateCompany('9007199254740993', expected).subscribe();
    const activate = http.expectOne('/admin/companies/9007199254740993/activate');
    expect(activate.request.method).toBe('POST');
    expect(activate.request.body).toEqual({ expected_updated_at: expected });
    activate.flush(null);
  });
});

function associationDto(id: string) {
  return { employee: { id, first_name: 'Alice', last_name: 'Employee', email: 'alice@example.invalid', active: false }, active: true, created_at: '2026-09-09T10:00:00Z', updated_at: '2026-09-09T10:00:00Z' };
}

function createRequest(): AdminCreateCompanyRequest {
  return { main_account: { customer_number: 'CLIENT-1', email: 'Login@Example.INVALID', first_name: 'Alice', last_name: 'Example', phone: null }, company: { name: 'Company', email: null, phone: null, address: 'Rue', postal_code: '1000', locality: 'Lausanne', country: 'Suisse' } };
}
function createdEnvelope() {
  return { company: { id: '9223372036854775807', name: 'Company', email: null, phone: null, address: 'Rue', postal_code: '1000', locality: 'Lausanne', country: 'Suisse', active: true, created_at: '2026-09-09T12:00:00Z', updated_at: '2026-09-09T12:00:00Z', main_account: { id: '9007199254740993', customer_number: 'CLIENT-1', email: 'login@example.invalid', first_name: 'Alice', last_name: 'Example', phone: null, active: true }, password_setup_status: 'INVITATION_SENT' as const } };
}
function detailEnvelope() {
  const envelope = createdEnvelope();
  envelope.company.created_at = '2026-09-09T10:00:00Z';
  envelope.company.updated_at = '2026-09-09T12:00:00.123456Z';
  return envelope;
}
