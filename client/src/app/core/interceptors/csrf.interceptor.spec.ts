import { DOCUMENT } from '@angular/common';
import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { csrfInterceptor } from './csrf.interceptor';

// A real HttpClient interceptor chain distinguishes safe, exempt, same-origin and cross-origin requests before the test backend captures them.
describe('csrfInterceptor', () => {
  let client: HttpClient;
  let http: HttpTestingController;
  let document: Document;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([csrfInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    client = TestBed.inject(HttpClient);
    http = TestBed.inject(HttpTestingController);
    document = TestBed.inject(DOCUMENT);
    clearLocalCsrfCookie();
  });

  afterEach(() => {
    http.verify();
    clearLocalCsrfCookie();
  });

  for (const method of ['GET', 'HEAD', 'OPTIONS']) {
    it(`should not add CSRF to safe ${method} requests`, () => {
      setLocalCsrfCookie('SAFE-TOKEN');

      client.request(method, '/auth/me').subscribe();

      const pending = http.expectOne('/auth/me');
      expect(pending.request.headers.has('X-CSRF-Token')).toBeFalse();
      pending.flush(null);
    });
  }

  it('should exempt login even when an old CSRF cookie exists', () => {
    setLocalCsrfCookie('OLD-TOKEN');

    client.post('/auth/login', { email: 'client@example.invalid', password: 'fictitious' }).subscribe();

    const pending = http.expectOne('/auth/login');
    expect(pending.request.headers.has('X-CSRF-Token')).toBeFalse();
    pending.flush(null);
  });

  it('should exempt public password mutations from CSRF', () => {
    setLocalCsrfCookie('OLD-TOKEN');
    for (const url of ['/auth/forgot-password', '/auth/set-password', '/auth/reset-password']) {
      client.post(url, {}).subscribe();
      const pending = http.expectOne(url);
      expect(pending.request.headers.has('X-CSRF-Token')).toBeFalse();
      pending.flush(null);
    }
  });

  it('should preserve public auth exemptions after the public API prefix is present', () => {
    setLocalCsrfCookie('OLD-TOKEN');
    for (const url of [
      '/api/auth/login',
      '/api/auth/forgot-password',
      '/api/auth/set-password',
      '/api/auth/reset-password',
    ]) {
      client.post(url, {}).subscribe();
      const pending = http.expectOne(url);
      expect(pending.request.headers.has('X-CSRF-Token')).toBeFalse();
      pending.flush(null);
    }
  });

  it('should add the current CSRF token to logout', () => {
    setLocalCsrfCookie('LOGOUT-TOKEN');

    client.post('/auth/logout', null).subscribe();

    const pending = http.expectOne('/auth/logout');
    expect(pending.request.headers.get('X-CSRF-Token')).toBe('LOGOUT-TOKEN');
    pending.flush(null, { status: 204, statusText: 'No Content' });
  });

  it('should protect checkout and an admin mutation', () => {
    setLocalCsrfCookie('MUTATION-TOKEN');

    client.post('/orders/checkout', {}).subscribe();
    client.put('/admin/products/42', {}).subscribe();

    for (const url of ['/orders/checkout', '/admin/products/42']) {
      const pending = http.expectOne(url);
      expect(pending.request.headers.get('X-CSRF-Token')).toBe('MUTATION-TOKEN');
      pending.flush(null);
    }
  });

  for (const method of ['POST', 'PUT', 'PATCH', 'DELETE']) {
    it(`should protect internal ${method} mutations`, () => {
      setLocalCsrfCookie('METHOD-TOKEN');

      client.request(method, '/internal-mutation').subscribe();

      const pending = http.expectOne('/internal-mutation');
      expect(pending.request.headers.get('X-CSRF-Token')).toBe('METHOD-TOKEN');
      pending.flush(null);
    });
  }

  it('should continue without inventing a header when the cookie is absent', () => {
    client.delete('/admin/products/42').subscribe();

    const pending = http.expectOne('/admin/products/42');
    expect(pending.request.headers.has('X-CSRF-Token')).toBeFalse();
    pending.flush(null);
  });

  for (const url of [
    'https://example.invalid/collect',
    `${window.location.protocol}//${window.location.hostname}:4444/collect`,
    `${window.location.protocol}//sub.${window.location.hostname}:${window.location.port}/collect`,
    `${window.location.protocol === 'https:' ? 'http:' : 'https:'}//${window.location.host}/collect`,
  ]) {
    it(`should never send the local token cross-origin to ${url}`, () => {
      setLocalCsrfCookie('PRIVATE-TOKEN');

      client.post(url, {}).subscribe();

      const pending = http.expectOne(url);
      expect(pending.request.headers.has('X-CSRF-Token')).toBeFalse();
      pending.flush(null);
    });
  }

  it('should support an absolute URL on the current origin', () => {
    setLocalCsrfCookie('SAME-ORIGIN-TOKEN');
    const url = `${document.location.origin}/auth/logout`;

    client.post(url, null).subscribe();

    const pending = http.expectOne(url);
    expect(pending.request.headers.get('X-CSRF-Token')).toBe('SAME-ORIGIN-TOKEN');
    pending.flush(null, { status: 204, statusText: 'No Content' });
  });

  it('should read the cookie again for every request', () => {
    setLocalCsrfCookie('TOKEN-A');
    client.delete('/admin/products/1').subscribe();
    const first = http.expectOne('/admin/products/1');
    expect(first.request.headers.get('X-CSRF-Token')).toBe('TOKEN-A');
    first.flush(null);

    setLocalCsrfCookie('TOKEN-B');
    client.delete('/admin/products/2').subscribe();
    const second = http.expectOne('/admin/products/2');
    expect(second.request.headers.get('X-CSRF-Token')).toBe('TOKEN-B');
    second.flush(null);
  });

  it('should replace a caller-provided header with the current cookie', () => {
    setLocalCsrfCookie('CURRENT-TOKEN');

    client
      .delete('/admin/products/42', { headers: { 'X-CSRF-Token': 'STALE-TOKEN' } })
      .subscribe();

    const pending = http.expectOne('/admin/products/42');
    expect(pending.request.headers.get('X-CSRF-Token')).toBe('CURRENT-TOKEN');
    pending.flush(null);
  });

  function setLocalCsrfCookie(value: string): void {
    document.cookie = `foodshop_csrf=${value}; Path=/`;
  }

  function clearLocalCsrfCookie(): void {
    document.cookie = 'foodshop_csrf=; Max-Age=0; Path=/';
  }
});
