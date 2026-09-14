import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminUsersApiService } from './admin-users-api.service';
import { AdminCreateUserRequest, AdminUpdateUserRequest } from './admin-users-api.models';

describe('AdminUsersApiService', () => {
  let api: AdminUsersApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    api = TestBed.inject(AdminUsersApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('sends combined filters and preserves BIGINT strings', () => {
    api.list({ page: 2, limit: 40, search: 'Ada', role: 'USER', customerType: 'COMPANY', active: 'true' }).subscribe((page) => {
      expect(page.total).toBe(9007199254740993n);
      expect(page.items[0].id).toBe('9223372036854775807');
      expect(page.items[0].company?.id).toBe('8');
    });
    const request = http.expectOne((candidate) => candidate.url === '/admin/users');
    expect(request.request.method).toBe('GET');
    expect(request.request.params.get('role')).toBe('USER');
    expect(request.request.params.get('customer_type')).toBe('COMPANY');
    expect(request.request.params.get('active')).toBe('true');
    expect(request.request.params.get('q')).toBe('Ada');
    request.flush({ items: [{ id: '9223372036854775807', email: 'a@example.invalid', first_name: 'Ada', last_name: 'L', role: 'USER', customer_type: 'COMPANY', active: true, company: { id: '8', name: 'Co' }, created_at: '2026-09-07T00:00:00Z', updated_at: '2026-09-07T00:00:00Z' }], page: 2, limit: 40, total: '9007199254740993' });
  });

  it('posts the exact create body and maps the safe response', () => {
    const input = createRequest();
    api.createUser(input).subscribe((user) => {
      expect(user.id).toBe('9223372036854775807');
      expect(user.email).toBe('user@example.invalid');
      expect(user.customerNumber).toBeNull();
      expect(user.active).toBeTrue();
      expect(user.passwordSetupStatus).toBe('INVITATION_SENT');
    });
    const request = http.expectOne('/admin/users');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual(input);
    expect(Object.keys(request.request.body)).not.toContain('active');
    expect(Object.keys(request.request.body)).not.toContain('company_id');
    expect(request.request.body.customer_type).toBe('INDIVIDUAL');
    request.flush(createdEnvelope());
  });

  it('propagates controlled 400, 409 and 500 HTTP failures', () => {
    for (const status of [400, 409, 500]) {
      let received = 0;
      api.createUser(createRequest()).subscribe({ error: (failure: { status: number }) => { received = failure.status; } });
      http.expectOne('/admin/users').flush({ error: { code: 'controlled', message: 'Public' } }, { status, statusText: 'Failure' });
      expect(received).toBe(status);
    }
  });

  it('gets a user and preserves BIGINT and optimistic-locking strings', () => {
    api.getUser('9007199254740993').subscribe((user) => {
      expect(user.id).toBe('9007199254740993');
      expect(user.updatedAt).toBe('2026-09-09T10:00:00.123456Z');
      expect(user.passwordSet).toBeFalse();
      expect(user.invitationStatus).toBe('PENDING');
    });
    const request = http.expectOne('/admin/users/9007199254740993');
    expect(request.request.method).toBe('GET');
    request.flush(detailEnvelope());
  });

  it('puts the exact update body including the unchanged expected timestamp', () => {
    const input: AdminUpdateUserRequest = {
      customer_number: null, email: 'User@Example.INVALID', first_name: 'Alice', last_name: 'Exemple',
      phone: null, address: 'Rue Exemple 1', postal_code: '1000', locality: 'Lausanne', country: 'Suisse',
      expected_updated_at: '2026-09-09T10:00:00.123456Z',
    };
    api.updateUser('9007199254740993', input).subscribe();
    const request = http.expectOne('/admin/users/9007199254740993');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual(input);
    request.flush(detailEnvelope());
  });

  it('posts the exact optimistic-locking body for activation transitions', () => {
    const expected = '2026-09-09T10:00:00.123456Z';
    api.deactivateUser('9007199254740993', expected).subscribe();
    const deactivate = http.expectOne('/admin/users/9007199254740993/deactivate');
    expect(deactivate.request.method).toBe('POST');
    expect(deactivate.request.body).toEqual({ expected_updated_at: expected });
    deactivate.flush(null);

    api.activateUser('9007199254740993', expected).subscribe();
    const activate = http.expectOne('/admin/users/9007199254740993/activate');
    expect(activate.request.method).toBe('POST');
    expect(activate.request.body).toEqual({ expected_updated_at: expected });
    activate.flush(null);
  });

  it('posts password invitation and reset actions without a password or token', () => {
    api.resendPasswordInvitation('9007199254740993').subscribe();
    const invitation = http.expectOne('/admin/users/9007199254740993/password-invitation');
    expect(invitation.request.method).toBe('POST');
    expect(invitation.request.body).toBeNull();
    invitation.flush(null, { status: 202, statusText: 'Accepted' });

    api.sendPasswordReset('9007199254740993').subscribe();
    const reset = http.expectOne('/admin/users/9007199254740993/password-reset');
    expect(reset.request.method).toBe('POST');
    expect(reset.request.body).toBeNull();
    reset.flush(null, { status: 202, statusText: 'Accepted' });
  });
});

function createRequest(): AdminCreateUserRequest {
  return {
    role: 'USER', customer_type: 'INDIVIDUAL', customer_number: null,
    email: 'User@Example.INVALID',
    first_name: 'Alice', last_name: 'Exemple', phone: null,
    address: 'Rue Exemple 1', postal_code: '1000', locality: 'Lausanne', country: 'Suisse',
  };
}

function detailEnvelope(): object {
  return { user: {
    id: '9007199254740993', customer_number: null, email: 'user@example.invalid', first_name: 'Alice',
    last_name: 'Exemple', phone: null, customer_type: 'INDIVIDUAL', role: 'USER', address: 'Rue Exemple 1',
    postal_code: '1000', locality: 'Lausanne', country: 'Suisse', active: true,
    created_at: '2026-09-08T12:00:00Z', updated_at: '2026-09-09T10:00:00.123456Z',
    password_set: false, invitation_status: 'PENDING',
  } };
}

function createdEnvelope(): object {
  return { user: {
    id: '9223372036854775807', customer_number: null, email: 'user@example.invalid',
    first_name: 'Alice', last_name: 'Exemple', phone: null, customer_type: 'INDIVIDUAL', role: 'USER',
    address: 'Rue Exemple 1', postal_code: '1000', locality: 'Lausanne', country: 'Suisse', active: true,
    created_at: '2026-09-08T12:00:00Z', updated_at: '2026-09-08T12:00:00Z',
    password_setup_status: 'INVITATION_SENT',
  } };
}
