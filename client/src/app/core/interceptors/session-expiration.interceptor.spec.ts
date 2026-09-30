import { DOCUMENT } from '@angular/common';
import {
  HttpClient,
  HttpErrorResponse,
  HttpRequest,
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { throwError } from 'rxjs';

import { SessionExpirationCoordinator } from '../auth/session-expiration-coordinator';
import { AuthIdentity } from '../auth/auth.models';
import { SessionState } from '../session/session-state';
import { sessionExpirationInterceptor } from './session-expiration.interceptor';

const IDENTITY: AuthIdentity = {
  userId: '42',
  email: 'client@example.invalid',
  role: 'USER',
  customerType: 'INDIVIDUAL',
};

// The interceptor is exercised through HttpClient and direct handler errors to prove eligible 401 handling, exclusions and propagation of the original error.
describe('sessionExpirationInterceptor', () => {
  let client: HttpClient;
  let http: HttpTestingController;
  let session: SessionState;
  let expiration: jasmine.SpyObj<SessionExpirationCoordinator>;
  let document: Document;

  beforeEach(() => {
    expiration = jasmine.createSpyObj<SessionExpirationCoordinator>(
      'SessionExpirationCoordinator',
      ['expire'],
    );
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([sessionExpirationInterceptor])),
        provideHttpClientTesting(),
        { provide: SessionExpirationCoordinator, useValue: expiration },
      ],
    });
    client = TestBed.inject(HttpClient);
    http = TestBed.inject(HttpTestingController);
    session = TestBed.inject(SessionState);
    document = TestBed.inject(DOCUMENT);
  });

  afterEach(() => http.verify());

  for (const url of ['/catalog/products', '/orders', '/admin/products']) {
    it(`expires an authenticated session for an internal 401 from ${url}`, () => {
      session.setAuthenticated(IDENTITY);
      let received: unknown;

      client.get(url).subscribe({ error: (error: unknown) => (received = error) });
      const response = http.expectOne(url);
      response.flush(
        { error: { code: 'unauthorized' } },
        { status: 401, statusText: 'Unauthorized' },
      );

      expect(expiration.expire).toHaveBeenCalledOnceWith();
      expect(received).toBeInstanceOf(HttpErrorResponse);
      expect((received as HttpErrorResponse).status).toBe(401);
    });
  }

  it('handles an absolute URL on the current origin', () => {
    session.setAuthenticated(IDENTITY);
    const url = `${document.location.origin}/orders`;

    client.get(url).subscribe({ error: () => undefined });
    http.expectOne(url).flush(null, { status: 401, statusText: 'Unauthorized' });

    expect(expiration.expire).toHaveBeenCalledOnceWith();
  });

  it('ignores a cross-origin 401 and propagates the original error', () => {
    session.setAuthenticated(IDENTITY);
    const url = 'https://example.invalid/orders';
    let received: unknown;

    client.get(url).subscribe({ error: (error: unknown) => (received = error) });
    const response = http.expectOne(url);
    response.flush(null, { status: 401, statusText: 'Unauthorized' });

    expect(expiration.expire).not.toHaveBeenCalled();
    expect(received).toEqual(jasmine.objectContaining({ status: 401, url }));
  });

  it('rethrows the exact original error after handling an eligible 401', () => {
    session.setAuthenticated(IDENTITY);
    const original = new HttpErrorResponse({ status: 401, statusText: 'Unauthorized' });
    let received: unknown;

    TestBed.runInInjectionContext(() =>
      sessionExpirationInterceptor(new HttpRequest('GET', '/orders'), () =>
        throwError(() => original),
      ),
    ).subscribe({ error: (error: unknown) => (received = error) });

    expect(expiration.expire).toHaveBeenCalledOnceWith();
    expect(received).toBe(original);
  });

  for (const status of [403, 500]) {
    it(`ignores an internal HTTP ${status}`, () => {
      session.setAuthenticated(IDENTITY);

      client.get('/orders').subscribe({ error: () => undefined });
      http.expectOne('/orders').flush(null, { status, statusText: 'Failure' });

      expect(expiration.expire).not.toHaveBeenCalled();
    });
  }

  for (const url of ['/auth/login', '/auth/logout']) {
    it(`ignores a 401 from POST ${url}`, () => {
      session.setAuthenticated(IDENTITY);

      client.post(url, {}).subscribe({ error: () => undefined });
      http.expectOne(url).flush(null, { status: 401, statusText: 'Unauthorized' });

      expect(expiration.expire).not.toHaveBeenCalled();
    });
  }

  for (const url of ['/api/auth/login', '/api/auth/logout']) {
    it(`ignores a 401 from prefixed POST ${url}`, () => {
      session.setAuthenticated(IDENTITY);

      client.post(url, {}).subscribe({ error: () => undefined });
      http.expectOne(url).flush(null, { status: 401, statusText: 'Unauthorized' });

      expect(expiration.expire).not.toHaveBeenCalled();
    });
  }

  it('leaves the bootstrap /auth/me 401 to the initializer while the session is unknown', () => {
    client.get('/auth/me').subscribe({ error: () => undefined });
    http.expectOne('/auth/me').flush(null, { status: 401, statusText: 'Unauthorized' });

    expect(session.status()).toBe('unknown');
    expect(expiration.expire).not.toHaveBeenCalled();
  });

  it('ignores a 401 when the session is already anonymous', () => {
    session.setAnonymous();

    client.get('/orders').subscribe({ error: () => undefined });
    http.expectOne('/orders').flush(null, { status: 401, statusText: 'Unauthorized' });

    expect(expiration.expire).not.toHaveBeenCalled();
  });

  it('allows the real coordinator to deduplicate concurrent 401 responses', () => {
    TestBed.resetTestingModule();
    const router = jasmine.createSpyObj<Router>('Router', ['navigate']);
    router.navigate.and.resolveTo(true);
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([sessionExpirationInterceptor])),
        provideHttpClientTesting(),
        { provide: Router, useValue: router },
      ],
    });
    client = TestBed.inject(HttpClient);
    http = TestBed.inject(HttpTestingController);
    session = TestBed.inject(SessionState);
    session.setAuthenticated(IDENTITY);

    for (let index = 0; index < 5; index += 1) {
      client.get(`/orders/${index}`).subscribe({ error: () => undefined });
    }
    for (let index = 0; index < 5; index += 1) {
      http.expectOne(`/orders/${index}`).flush(null, { status: 401, statusText: 'Unauthorized' });
    }

    expect(session.status()).toBe('anonymous');
    expect(router.navigate).toHaveBeenCalledOnceWith(['/login'], { replaceUrl: true });
  });
});
