import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { CatalogApiService } from './catalog-api.service';

describe('CatalogApiService', () => {
  let service: CatalogApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    service = TestBed.inject(CatalogApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('sends every supported language and maps icon_key without hardcoding /api', () => {
    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      let result: unknown;
      service.getCategories(language).subscribe((categories) => (result = categories));

      const pending = http.expectOne(`/catalog/categories?lang=${language}`);
      expect(pending.request.url).toBe('/catalog/categories');
      expect(pending.request.url.startsWith('/api/')).toBeFalse();
      expect(pending.request.method).toBe('GET');
      expect(pending.request.body).toBeNull();
      pending.flush({
        categories: [{ id: '9007199254740993', name: 'Fruits', icon_key: 'produce', subcategories: [] }],
      });

      expect(result).toEqual([
        { id: '9007199254740993', name: 'Fruits', iconKey: 'produce', subcategories: [] },
      ]);
    }
  });

  it('sends one exact Company context on Employee catalogue reads', () => {
    service.getCategories('de', '9007199254740993').subscribe();
    const categories = http.expectOne(
      '/catalog/categories?lang=de&company_id=9007199254740993',
    );
    expect(categories.request.params.getAll('company_id')).toEqual(['9007199254740993']);
    expect(categories.request.params.getAll('lang')).toEqual(['de']);
    categories.flush({ categories: [] });

    service.getProducts({ companyId: '9007199254740993' }).subscribe();
    const products = http.expectOne('/catalog/products?company_id=9007199254740993');
    expect(products.request.params.getAll('company_id')).toEqual(['9007199254740993']);
    products.flush({ items: [], page: 1, limit: 40, total: '0' });
  });

  it('gets products without artificial default parameters and preserves total', () => {
    let result: unknown;
    service.getProducts().subscribe((page) => (result = page));

    const pending = http.expectOne('/catalog/products');
    expect(pending.request.method).toBe('GET');
    expect(pending.request.params.keys()).toEqual([]);
    pending.flush({ items: [], page: 1, limit: 40, total: '9007199254740993' });

    expect(result).toEqual({ items: [], page: 1, limit: 40, total: '9007199254740993' });
  });

  it('constructs only the explicit query parameters with HttpParams', () => {
    service
      .getProducts({
        categoryId: '9007199254740993',
        subcategoryId: '9223372036854775807',
        query: 'Épicerie %_\\ &= fraîche',
        page: 2,
        limit: 40,
      })
      .subscribe();

    const pending = http.expectOne((request) => request.url === '/catalog/products');
    expect(pending.request.params.keys().sort()).toEqual([
      'category_id', 'limit', 'page', 'q', 'subcategory_id',
    ]);
    expect(pending.request.params.get('category_id')).toBe('9007199254740993');
    expect(pending.request.params.get('subcategory_id')).toBe('9223372036854775807');
    expect(pending.request.params.get('q')).toBe('Épicerie %_\\ &= fraîche');
    expect(pending.request.params.get('page')).toBe('2');
    expect(pending.request.params.get('limit')).toBe('40');
    pending.flush({ items: [], page: 2, limit: 40, total: '0' });
  });

  it('omits absent and empty optional query values', () => {
    service.getProducts({ categoryId: '123', query: '' }).subscribe();
    const pending = http.expectOne('/catalog/products?category_id=123');
    expect(pending.request.params.has('subcategory_id')).toBeFalse();
    expect(pending.request.params.has('q')).toBeFalse();
    pending.flush({ items: [], page: 1, limit: 40, total: '0' });
  });

  it('rejects non-finite pagination before issuing an HTTP request', () => {
    expect(() => service.getProducts({ page: Number.NaN })).toThrowError(TypeError);
    http.expectNone('/catalog/products');
  });

  it('propagates HTTP errors without replacing them with an empty catalogue', () => {
    let received: HttpErrorResponse | undefined;
    service.getProducts().subscribe({ error: (error: HttpErrorResponse) => (received = error) });

    const pending = http.expectOne('/catalog/products');
    pending.flush(
      { error: { code: 'forbidden', message: 'Accès refusé.' } },
      { status: 403, statusText: 'Forbidden' },
    );

    expect(received).toBeInstanceOf(HttpErrorResponse);
    expect(received?.status).toBe(403);
    expect(received?.error.error.code).toBe('forbidden');
  });
});
