import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { apiPrefixInterceptor } from './api-prefix.interceptor';

describe('apiPrefixInterceptor', () => {
  let client: HttpClient;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([apiPrefixInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    client = TestBed.inject(HttpClient);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('prefixes same-origin backend paths and preserves query parameters', () => {
    client.get('/admin/orders', { params: { page: 2 } }).subscribe();
    const admin = http.expectOne('/api/admin/orders?page=2');
    expect(admin.request.urlWithParams).toBe('/api/admin/orders?page=2');
    admin.flush({});

    client.get('catalog/products').subscribe();
    const catalog = http.expectOne('/api/catalog/products');
    expect(catalog.request.url).toBe('/api/catalog/products');
    catalog.flush({});
  });

  it('prefixes an absolute same-origin backend URL', () => {
    const origin = document.location.origin;
    client.get(`${origin}/orders/7`).subscribe();
    const pending = http.expectOne(`${origin}/api/orders/7`);
    expect(pending.request.url).toBe(`${origin}/api/orders/7`);
    pending.flush({});
  });

  it('does not double-prefix an API URL', () => {
    client.get('/api/auth/me').subscribe();
    const pending = http.expectOne('/api/auth/me');
    expect(pending.request.url).toBe('/api/auth/me');
    pending.flush({});
  });

  it('leaves cross-origin requests and non-API paths unchanged', () => {
    client.get('https://cdn.example.test/image.png').subscribe();
    const external = http.expectOne('https://cdn.example.test/image.png');
    expect(external.request.url).toBe('https://cdn.example.test/image.png');
    external.flush('');

    client.get('/assets/config.json').subscribe();
    const asset = http.expectOne('/assets/config.json');
    expect(asset.request.url).toBe('/assets/config.json');
    asset.flush({});
  });
});
