import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { AuthApiService } from './auth-api.service';
import { LoginRequestDto } from './auth-api.models';

describe('AuthApiService', () => {
  let service: AuthApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(AuthApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('should POST the exact login request and map its common identity', () => {
    const request: LoginRequestDto = Object.freeze({
      email: 'client@example.invalid',
      password: 'fictitious-password',
    });
    let result: unknown;

    service.login(request).subscribe((identity) => (result = identity));

    const pending = http.expectOne('/auth/login');
    expect(pending.request.method).toBe('POST');
    expect(pending.request.body).toEqual(request);
    pending.flush({
      user: {
        id: '9007199254740993',
        email: 'client@example.invalid',
        first_name: 'Camille',
        last_name: 'Martin',
        role: 'USER',
        customer_type: 'INDIVIDUAL',
      },
    });

    expect(result).toEqual({
      userId: '9007199254740993',
      email: 'client@example.invalid',
      role: 'USER',
      customerType: 'INDIVIDUAL',
    });
    expect(request).toEqual({
      email: 'client@example.invalid',
      password: 'fictitious-password',
    });
  });

  it('should GET and map the current identity', () => {
    let result: unknown;

    service.me().subscribe((identity) => (result = identity));

    const pending = http.expectOne('/auth/me');
    expect(pending.request.method).toBe('GET');
    pending.flush({
      user: {
        id: '84',
        email: 'employee@example.invalid',
        role: 'EMPLOYEE',
        customer_type: 'COMPANY',
      },
    });

    expect(result).toEqual({
      userId: '84',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'COMPANY',
    });
  });

  it('should POST logout without a request body', () => {
    let completed = false;

    service.logout().subscribe({ complete: () => (completed = true) });

    const pending = http.expectOne('/auth/logout');
    expect(pending.request.method).toBe('POST');
    expect(pending.request.body).toBeNull();
    pending.flush(null, { status: 204, statusText: 'No Content' });

    expect(completed).toBeTrue();
  });

  it('posts strict forgot, set, and reset password contracts', () => {
    let forgotMessage = '';
    service.forgotPassword({ email: 'user@example.invalid' }).subscribe((message) => forgotMessage = message);
    const forgot = http.expectOne('/auth/forgot-password');
    expect(forgot.request.body).toEqual({ email: 'user@example.invalid' });
    forgot.flush({ message: 'Réponse opaque.' });
    expect(forgotMessage).toBe('Réponse opaque.');

    service.setPassword({ token: 'invitation', password: '12345678' }).subscribe();
    const set = http.expectOne('/auth/set-password');
    expect(set.request.body).toEqual({ token: 'invitation', password: '12345678' });
    set.flush(null, { status: 204, statusText: 'No Content' });

    service.resetPassword({ token: 'reset', password: 'abcdefgh' }).subscribe();
    const reset = http.expectOne('/auth/reset-password');
    expect(reset.request.body).toEqual({ token: 'reset', password: 'abcdefgh' });
    reset.flush(null, { status: 204, statusText: 'No Content' });
  });

  it('rejects malformed forgot-password responses', () => {
    let failed = false;
    service.forgotPassword({ email: 'user@example.invalid' }).subscribe({ error: () => failed = true });
    http.expectOne('/auth/forgot-password').flush({ message: 12 });
    expect(failed).toBeTrue();
  });

  it('should propagate an authentication HTTP error unchanged', () => {
    let result: HttpErrorResponse | undefined;

    service
      .login({ email: 'unknown@example.invalid', password: 'wrong-password' })
      .subscribe({ error: (error: HttpErrorResponse) => (result = error) });

    const pending = http.expectOne('/auth/login');
    pending.flush(
      { error: { code: 'invalid_credentials', message: 'Email ou mot de passe incorrect.' } },
      { status: 401, statusText: 'Unauthorized' },
    );

    expect(result).toBeInstanceOf(HttpErrorResponse);
    expect(result?.status).toBe(401);
    expect(result?.error.error.code).toBe('invalid_credentials');
  });
});
