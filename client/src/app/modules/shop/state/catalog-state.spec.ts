import { signal } from '@angular/core';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { Observable, Subject } from 'rxjs';

import { LocaleService } from '../../../core/i18n/locale.service';
import { SupportedLanguage } from '../../../core/i18n/supported-languages';
import { CatalogApiService } from '../data-access/catalog-api.service';
import {
  CatalogCategory,
  CatalogProduct,
  CatalogProductPage,
  CatalogProductQuery,
} from '../models/catalog.models';
import { CatalogState } from './catalog-state';
import { ShopStatusService } from '../shell/shop-status';

class CatalogApiDouble {
  readonly categoryRequests: {
    language: SupportedLanguage;
    companyId?: string;
    response: Subject<readonly CatalogCategory[]>;
  }[] = [];
  readonly productRequests: { query: CatalogProductQuery; response: Subject<CatalogProductPage> }[] = [];

  getCategories(language: SupportedLanguage, companyId?: string): Observable<readonly CatalogCategory[]> {
    const response = new Subject<readonly CatalogCategory[]>();
    this.categoryRequests.push({ language, companyId, response });
    return response;
  }

  getProducts(query: CatalogProductQuery = {}): Observable<CatalogProductPage> {
    const response = new Subject<CatalogProductPage>();
    this.productRequests.push({ query, response });
    return response;
  }
}

// Controllable Subjects deliberately complete requests out of order to prove that an obsolete catalogue response cannot replace the current query.
describe('CatalogState', () => {
  let api: CatalogApiDouble;
  let state: CatalogState;
  let shopStatus: jasmine.SpyObj<ShopStatusService>;
  let activeLanguage: ReturnType<typeof signal<SupportedLanguage>>;

  beforeEach(() => {
    api = new CatalogApiDouble();
    activeLanguage = signal<SupportedLanguage>('fr');
    shopStatus = jasmine.createSpyObj<ShopStatusService>('ShopStatusService', ['markClosed']);
    TestBed.configureTestingModule({
      providers: [
        CatalogState,
        { provide: CatalogApiService, useValue: api },
        { provide: ShopStatusService, useValue: shopStatus },
        { provide: LocaleService, useValue: { activeLanguage: activeLanguage.asReadonly() } },
      ],
    });
    state = TestBed.inject(CatalogState);
  });

  for (const language of ['fr', 'de', 'it', 'en'] as const) {
    it(`loads the initial taxonomy in ${language}`, () => {
      activeLanguage.set(language);
      TestBed.flushEffects();

      state.initialize();

      expect(api.categoryRequests.length).toBe(1);
      expect(api.categoryRequests[0].language).toBe(language);
    });
  }

  it('reloads only taxonomy on runtime language changes and preserves selection and products', () => {
    state.initialize();
    const originalProduct = product('P1');
    api.categoryRequests[0].response.next([
      { id: '10', name: 'BOISSONS', iconKey: 'drinks', subcategories: [{ id: '20', name: 'SODAS' }] },
    ]);
    api.productRequests[0].response.next(page([originalProduct], 1, '1'));
    state.selectCategory('10');
    state.selectSubcategory('20');
    api.productRequests[1].response.next(page([originalProduct], 1, '1'));
    api.productRequests[2].response.next(page([originalProduct], 1, '1'));
    const productRequestCount = api.productRequests.length;

    activeLanguage.set('de');
    TestBed.flushEffects();

    expect(api.categoryRequests[1].language).toBe('de');
    expect(api.productRequests.length).toBe(productRequestCount);
    expect(state.selectedCategoryId()).toBe('10');
    expect(state.selectedSubcategoryId()).toBe('20');
    expect(state.products()[0]).toEqual(originalProduct);

    api.categoryRequests[1].response.next([
      { id: '10', name: 'Getränke', iconKey: 'drinks', subcategories: [{ id: '20', name: 'Limonaden' }] },
    ]);
    expect(state.categories()[0].name).toBe('Getränke');
    expect(state.selectedCategoryId()).toBe('10');
    expect(state.selectedSubcategoryId()).toBe('20');
  });

  it('ignores an obsolete localized taxonomy response', () => {
    state.initialize();
    activeLanguage.set('de');
    TestBed.flushEffects();
    activeLanguage.set('it');
    TestBed.flushEffects();

    expect(api.categoryRequests.map(({ language }) => language)).toEqual(['fr', 'de', 'it']);
    api.categoryRequests[2].response.next([category('it', 'Bevande')]);
    api.categoryRequests[1].response.next([category('de', 'Getränke')]);

    expect(state.categories().map(({ name }) => name)).toEqual(['Bevande']);
  });

  it('keeps Company context and category selections when localized reload fails', () => {
    state.setSessionContext('2\u0000EMPLOYEE\u0000INDIVIDUAL', '42');
    state.initialize();
    api.categoryRequests[0].response.next([category('10', 'BOISSONS')]);
    api.productRequests[0].response.next(page([product('P1')], 1, '1'));
    state.selectCategory('10');
    api.productRequests[1].response.next(page([product('P1')], 1, '1'));

    activeLanguage.set('en');
    TestBed.flushEffects();
    expect(api.categoryRequests[1].companyId).toBe('42');
    expect(api.categoryRequests[1].language).toBe('en');
    api.categoryRequests[1].response.error(new Error('translation unavailable'));

    expect(state.categories()).toEqual([]);
    expect(state.categoriesError()).toEqual(jasmine.any(Error));
    expect(state.selectedCategoryId()).toBe('10');
    expect(state.products().map(({ id }) => id)).toEqual(['P1']);
  });

  it('marks the authoritative Shop closed when a catalogue request returns its exact 409', () => {
    state.initialize();
    api.productRequests[0].response.error({
      status: 409,
      error: { error: { code: 'company_shop_closed' } },
    });
    expect(shopStatus.markClosed).toHaveBeenCalledTimes(1);
  });

  it('refreshes categories and page one authoritatively on every catalogue entry', () => {
    state.initialize();
    const firstCategories = api.categoryRequests[0].response;
    const firstProducts = api.productRequests[0].response;
    state.initialize();

    expect(api.categoryRequests.length).toBe(2);
    expect(api.productRequests.length).toBe(2);
    expect(api.productRequests[1].query).toEqual({
      categoryId: undefined,
      subcategoryId: undefined,
      query: undefined,
      page: 1,
      limit: 40,
    });
    expect(state.categoriesLoading()).toBeTrue();
    expect(state.initialLoading()).toBeTrue();

    api.categoryRequests[1].response.error(new Error('categories unavailable'));
    api.productRequests[1].response.next(page([product('1')], 1, '2'));
    firstCategories.next([category('stale')]);
    firstProducts.next(page([product('stale')], 1, '1'));

    expect(state.categoriesError()).toEqual(jasmine.any(Error));
    expect(state.categoriesLoading()).toBeFalse();
    expect(state.products().map(({ id }) => id)).toEqual(['1']);
    expect(state.currentPage()).toBe(1);
    expect(state.total()).toBe('2');
    expect(state.hasMore()).toBeTrue();
    expect(state.initialLoading()).toBeFalse();
  });

  it('clears filters and pagination when the authenticated session or audience changes', fakeAsync(() => {
    state.setSessionContext('1\u0000USER\u0000INDIVIDUAL', null);
    state.selectCategory('10');
    api.productRequests[0].response.next(page([product('old')], 1, '2'));
    state.setSearchQuery('tomate');
    tick(250);
    api.productRequests[1].response.next(page([product('filtered')], 1, '1'));

    state.setSessionContext('2\u0000USER\u0000COMPANY', null);

    expect(state.selectedCategoryId()).toBeNull();
    expect(state.selectedSubcategoryId()).toBeNull();
    expect(state.searchQuery()).toBe('');
    expect(state.products()).toEqual([]);
    expect(state.currentPage()).toBe(0);
    expect(state.total()).toBe('0');

    state.initialize();
    expect(api.productRequests[2].query).toEqual({
      categoryId: undefined, subcategoryId: undefined, query: undefined, page: 1, limit: 40,
    });
  }));

  it('clears on logout and reloads from page one after the same user logs in again', () => {
    const individual = '1\u0000USER\u0000INDIVIDUAL';
    state.setSessionContext(individual, null);
    state.selectCategory('10');
    api.productRequests[0].response.next(page([product('old')], 3, '81'));

    state.setSessionContext(null, null);
    expect(state.products()).toEqual([]);
    expect(state.selectedCategoryId()).toBeNull();
    expect(state.currentPage()).toBe(0);
    expect(state.total()).toBe('0');

    state.setSessionContext(individual, null);
    state.initialize();
    expect(api.productRequests[1].query).toEqual({
      categoryId: undefined,
      subcategoryId: undefined,
      query: undefined,
      page: 1,
      limit: 40,
    });
  });

  it('clears catalogue errors and ignores a late 401 after the session is reset', () => {
    state.setSessionContext('1\u0000USER\u0000INDIVIDUAL', null);
    state.initialize();
    const categories = api.categoryRequests[0].response;
    const products = api.productRequests[0].response;

    state.setSessionContext(null, null);
    categories.error({ status: 401 });
    products.error({ status: 401 });

    expect(state.categories()).toEqual([]);
    expect(state.products()).toEqual([]);
    expect(state.categoriesError()).toBeNull();
    expect(state.productsError()).toBeNull();
    expect(state.categoriesLoading()).toBeFalse();
    expect(state.initialLoading()).toBeFalse();
    expect(state.selectedCategoryId()).toBeNull();
    expect(state.selectedSubcategoryId()).toBeNull();
    expect(state.searchQuery()).toBe('');
    expect(state.currentPage()).toBe(0);
    expect(state.total()).toBe('0');
  });

  it('keeps state for an identical session context and resets it for an Employee Company switch', () => {
    state.setSessionContext('2\u0000EMPLOYEE\u0000INDIVIDUAL', '10');
    state.loadInitialProducts();
    api.productRequests[0].response.next(page([product('10')], 1, '1'));

    state.setSessionContext('2\u0000EMPLOYEE\u0000INDIVIDUAL', '10');
    expect(state.products().map(({ id }) => id)).toEqual(['10']);

    state.setSessionContext('2\u0000EMPLOYEE\u0000INDIVIDUAL', '20');
    expect(state.products()).toEqual([]);
    state.loadInitialProducts();
    expect(api.productRequests[1].query.companyId).toBe('20');
  });

  it('ignores late category and product responses from the preceding session', () => {
    state.setSessionContext('1\u0000USER\u0000INDIVIDUAL', null);
    state.initialize();
    const oldCategories = api.categoryRequests[0].response;
    const oldProducts = api.productRequests[0].response;

    state.setSessionContext('2\u0000USER\u0000COMPANY', null);
    state.initialize();
    api.categoryRequests[1].response.next([category('new')]);
    api.productRequests[1].response.next(page([product('new')], 1, '1'));
    oldCategories.next([category('old')]);
    oldProducts.next(page([product('old')], 1, '1'));

    expect(state.categories().map(({ id }) => id)).toEqual(['new']);
    expect(state.products().map(({ id }) => id)).toEqual(['new']);
  });

  it('ignores a debounced search queued by the preceding session', fakeAsync(() => {
    state.setSessionContext('1\u0000USER\u0000INDIVIDUAL', null);
    state.setSearchQuery('ancien');
    tick(100);
    state.setSessionContext('2\u0000USER\u0000COMPANY', null);
    tick(150);

    expect(state.searchQuery()).toBe('');
    expect(api.productRequests).toEqual([]);
  }));

  it('loads one next page at a time, deduplicates IDs, and preserves first occurrence order', () => {
    state.loadInitialProducts();
    api.productRequests[0].response.next(page([product('A'), product('B'), product('C')], 1, '5'));

    state.loadNextPage();
    state.loadNextPage();
    state.loadNextPage();

    expect(api.productRequests.length).toBe(2);
    expect(api.productRequests[1].query.page).toBe(2);
    expect(state.nextPageLoading()).toBeTrue();
    api.productRequests[1].response.next(page([product('C'), product('D'), product('E')], 2, '5'));

    expect(state.products().map(({ id }) => id)).toEqual(['A', 'B', 'C', 'D', 'E']);
    expect(state.currentPage()).toBe(2);
    expect(state.hasMore()).toBeFalse();
    expect(state.nextPageLoading()).toBeFalse();
    state.loadNextPage();
    expect(api.productRequests.length).toBe(2);
  });

  it('keeps successful products after a next-page error and permits retry', () => {
    state.loadInitialProducts();
    api.productRequests[0].response.next(page([product('1')], 1, '2'));
    state.loadNextPage();
    api.productRequests[1].response.error(new Error('page failed'));

    expect(state.products().map(({ id }) => id)).toEqual(['1']);
    expect(state.currentPage()).toBe(1);
    expect(state.productsError()).toEqual(jasmine.any(Error));
    expect(state.nextPageLoading()).toBeFalse();

    state.loadNextPage();
    expect(api.productRequests.length).toBe(3);
    expect(state.productsError()).toBeNull();
  });

  it('prevents duplicate initial loads and clears old products on an initial error', () => {
    state.loadInitialProducts();
    state.loadInitialProducts();
    expect(api.productRequests.length).toBe(1);
    api.productRequests[0].response.next(page([product('old')], 1, '2'));

    state.loadInitialProducts();
    expect(state.products()).toEqual([]);
    api.productRequests[1].response.error(new Error('initial failed'));

    expect(state.products()).toEqual([]);
    expect(state.currentPage()).toBe(0);
    expect(state.initialLoading()).toBeFalse();
    expect(state.nextPageLoading()).toBeFalse();
    expect(state.productsError()).toEqual(jasmine.any(Error));
  });

  it('combines filters, preserves search on category changes, and avoids identical selections', fakeAsync(() => {
    state.loadInitialProducts();
    api.productRequests[0].response.next(page([], 1, '0'));

    state.setSearchQuery('tomate');
    tick(250);
    state.selectCategory('10');
    state.selectSubcategory('20');

    expect(api.productRequests[1].query.query).toBe('tomate');
    expect(api.productRequests[2].query).toEqual({
      categoryId: '10', subcategoryId: undefined, query: 'tomate', page: 1, limit: 40,
    });
    expect(api.productRequests[3].query).toEqual({
      categoryId: '10', subcategoryId: '20', query: 'tomate', page: 1, limit: 40,
    });

    state.selectSubcategory('20');
    expect(api.productRequests.length).toBe(4);
    state.selectCategory('10');
    expect(api.productRequests.length).toBe(5);
    expect(state.selectedSubcategoryId()).toBeNull();
    expect(state.searchQuery()).toBe('tomate');
  }));

  it('allows a subcategory without category and resetFilters reloads everything', () => {
    state.selectSubcategory('20');
    expect(api.productRequests[0].query.categoryId).toBeUndefined();
    expect(api.productRequests[0].query.subcategoryId).toBe('20');

    state.resetFilters();
    expect(api.productRequests[1].query).toEqual({
      categoryId: undefined, subcategoryId: undefined, query: undefined, page: 1, limit: 40,
    });
    expect(state.selectedCategoryId()).toBeNull();
    expect(state.selectedSubcategoryId()).toBeNull();
  });

  it('reloads the authoritative first page when All products is selected explicitly', () => {
    state.loadInitialProducts();
    api.productRequests[0].response.next(page([product('old')], 1, '1'));

    state.selectCategory(null);

    expect(api.productRequests.length).toBe(2);
    expect(api.productRequests[1].query).toEqual({
      categoryId: undefined,
      subcategoryId: undefined,
      query: undefined,
      page: 1,
      limit: 40,
    });
    api.productRequests[1].response.next(page([product('new')], 1, '1'));
    expect(state.products().map(({ id }) => id)).toEqual(['new']);
  });

  it('debounces rapid searches, accepts one character, and clears q', fakeAsync(() => {
    state.loadInitialProducts();
    state.setSearchQuery('t');
    tick(100);
    state.setSearchQuery('to');
    tick(100);
    state.setSearchQuery('tom');
    tick(249);
    expect(api.productRequests.length).toBe(1);
    tick(1);
    expect(api.productRequests.length).toBe(2);
    expect(api.productRequests[1].query.query).toBe('tom');

    state.setSearchQuery('a');
    tick(250);
    expect(api.productRequests[2].query.query).toBe('a');
    state.setSearchQuery('');
    tick(250);
    expect(api.productRequests[3].query.query).toBeUndefined();
  }));

  it('ignores stale initial and next-page responses after a filter change', () => {
    state.selectCategory('A');
    const slowA = api.productRequests[0].response;
    state.selectCategory('B');
    const fastB = api.productRequests[1].response;
    fastB.next(page([product('B1')], 1, '2'));
    slowA.next(page([product('A1')], 1, '1'));
    expect(state.products().map(({ id }) => id)).toEqual(['B1']);

    state.loadNextPage();
    const pageTwoB = api.productRequests[2].response;
    state.selectCategory('C');
    api.productRequests[3].response.next(page([product('C1')], 1, '1'));
    pageTwoB.next(page([product('B2')], 2, '2'));
    expect(state.products().map(({ id }) => id)).toEqual(['C1']);
    expect(state.nextPageLoading()).toBeFalse();
  });

  it('handles empty, exact-page, huge and invalid totals without precision loss', () => {
    state.loadInitialProducts();
    api.productRequests[0].response.next(page([], 1, '0'));
    expect(state.hasMore()).toBeFalse();
    expect(state.currentPage()).toBe(1);

    state.loadInitialProducts();
    api.productRequests[1].response.next(page(products(40, 0), 1, '80'));
    expect(state.hasMore()).toBeTrue();
    state.loadNextPage();
    api.productRequests[2].response.next(page(products(40, 40), 2, '80'));
    expect(state.hasMore()).toBeFalse();

    state.loadInitialProducts();
    api.productRequests[3].response.next(page(products(40, 0), 1, '9223372036854775807'));
    expect(state.total()).toBe('9223372036854775807');
    expect(state.hasMore()).toBeTrue();

    for (const invalid of ['not-a-number', '-1', '0010']) {
      state.loadInitialProducts();
      const request = api.productRequests.at(-1);
      expect(request).toBeDefined();
      request?.response.next(page([], 1, invalid));
      expect(state.productsError()).toEqual(jasmine.any(Error));
      expect(state.hasMore()).toBeFalse();
      expect(state.initialLoading()).toBeFalse();
    }
  });

  it('loads 1000 products over 25 pages with stable unique order', () => {
    state.loadInitialProducts();
    for (let pageNumber = 1; pageNumber <= 25; pageNumber += 1) {
      const request = api.productRequests[pageNumber - 1];
      request.response.next(page(products(40, (pageNumber - 1) * 40), pageNumber, '1000'));
      if (pageNumber < 25) {
        expect(state.hasMore()).toBeTrue();
        state.loadNextPage();
      }
    }

    expect(state.products().length).toBe(1000);
    expect(new Set(state.products().map(({ id }) => id)).size).toBe(1000);
    expect(state.products()[0].id).toBe('1');
    expect(state.products()[999].id).toBe('1000');
    expect(state.hasMore()).toBeFalse();
    expect(api.productRequests.length).toBe(25);
  });
});

function page(items: readonly CatalogProduct[], pageNumber: number, total: string): CatalogProductPage {
  return { items, page: pageNumber, limit: 40, total };
}

function products(count: number, offset: number): readonly CatalogProduct[] {
  return Array.from({ length: count }, (_, index) => product(String(offset + index + 1)));
}

function product(id: string): CatalogProduct {
  return {
    id, reference: `REF-${id}`, name: `Product ${id}`, detail: null,
    categoryId: '1', subcategoryId: '2',
    price: { normalNetCents: 100, effectiveNetCents: 100, normalGrossCents: 108,
      effectiveGrossCents: 108, vatRate: '8.10', isPromotional: false },
    unit: 'PIECE', unitQuantity: null, unitContentValue: null, unitContentUnit: null,
    weightKg: null, origin: null, available: true,
    imageUrl: `/catalog/products/${id}/image`,
    hasImage: false,
  };
}

function category(id: string, name = `Category ${id}`): CatalogCategory {
  return { id, name, iconKey: 'generic-category', subcategories: [] };
}
