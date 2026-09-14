import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { SessionState } from '../../../../core/session/session-state';
import { CART_LOCAL_STORAGE } from '../../data-access/cart-storage';
import { EmployeeCompaniesApiService } from '../../data-access/employee-companies-api.service';
import { CatalogCategory, CatalogProduct } from '../../models/catalog.models';
import { ShopContextService } from '../../shell/shop-context';
import { ShopSessionCoordinator } from '../../shell/shop-session-coordinator';
import { CartState } from '../../state/cart-state';
import { CatalogState } from '../../state/catalog-state';
import { CatalogPage } from './catalog';

describe('CatalogPage', () => {
  let authApi: jasmine.SpyObj<AuthApiService>;
  let employeeCompaniesApi: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let router: Router;
  let state: FakeCatalogState;
  let cart: CartState;
  let shopSession: ShopSessionCoordinator;
  let shopContext: ShopContextService;
  let session: SessionState;
  let browserStorage: MemoryStorage;
  let originalIntersectionObserver: typeof IntersectionObserver;

  beforeEach(async () => {
    originalIntersectionObserver = window.IntersectionObserver;
    window.IntersectionObserver =
      MockIntersectionObserver as unknown as typeof IntersectionObserver;
    MockIntersectionObserver.latest = null;
    authApi = jasmine.createSpyObj<AuthApiService>('AuthApiService', ['logout']);
    employeeCompaniesApi = jasmine.createSpyObj<EmployeeCompaniesApiService>(
      'EmployeeCompaniesApiService',
      ['listEmployeeCompanies'],
    );
    state = new FakeCatalogState();
    browserStorage = new MemoryStorage();
    await TestBed.configureTestingModule({
      imports: [CatalogPage],
      providers: [
        provideRouter([]),
        { provide: AuthApiService, useValue: authApi },
        { provide: EmployeeCompaniesApiService, useValue: employeeCompaniesApi },
        { provide: CatalogState, useValue: state },
        { provide: CART_LOCAL_STORAGE, useValue: browserStorage },
      ],
    }).compileComponents();
    router = TestBed.inject(Router);
    cart = TestBed.inject(CartState);
    shopSession = TestBed.inject(ShopSessionCoordinator);
    shopContext = TestBed.inject(ShopContextService);
    session = TestBed.inject(SessionState);
    session.setAuthenticated({
      userId: '42',
      email: 'user@example.invalid',
      role: 'USER',
      customerType: 'INDIVIDUAL',
    });
    cart.attachUser('42');
  });

  afterEach(() => {
    window.IntersectionObserver = originalIntersectionObserver;
  });

  it('initializes the state once and presents the catalog landmarks', () => {
    cart.detachUser();
    const attachUser = spyOn(cart, 'attachUser').and.callThrough();
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    TestBed.flushEffects();
    expect(attachUser).toHaveBeenCalledOnceWith('42');
    expect(state.initialize).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelectorAll('h1').length).toBe(1);
    expect(
      fixture.nativeElement.querySelector('nav[aria-label="Navigation par catégorie"]'),
    ).toBeTruthy();
  });

  it('shows Mon profil only to an Individual customer', () => {
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('a[href="/shop/profile"]')).toBeTruthy();

    TestBed.inject(SessionState).setAuthenticated({
      userId: '43',
      email: 'company@example.invalid',
      role: 'USER',
      customerType: 'COMPANY',
    });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('a[href="/shop/profile"]')).toBeNull();
  });

  it('renders one accessible category accordion and forwards category and subcategory selection', () => {
    state.categories.set([
      { id: '10', name: 'Fruits', subcategories: [{ id: '11', name: 'Pommes' }] },
      { id: '20', name: 'Légumes', subcategories: [{ id: '21', name: 'Tomates' }] },
    ]);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const category = findButton(fixture.nativeElement, 'Fruits');
    expect(category.getAttribute('aria-expanded')).toBe('false');
    expect(fixture.nativeElement.textContent).not.toContain('Pommes');
    expect(fixture.nativeElement.textContent).not.toContain('Tomates');

    category.click();
    state.selectedCategoryId.set('10');
    fixture.detectChanges();
    expect(state.selectCategory).toHaveBeenCalledWith('10');
    expect(findButton(fixture.nativeElement, 'Fruits').getAttribute('aria-expanded')).toBe('true');
    expect(findButton(fixture.nativeElement, 'Fruits').getAttribute('aria-current')).toBe('page');
    expect(fixture.nativeElement.textContent).toContain('Pommes');
    expect(fixture.nativeElement.textContent).not.toContain('Tomates');

    findButton(fixture.nativeElement, 'Pommes').click();
    state.selectedSubcategoryId.set('11');
    fixture.detectChanges();
    expect(state.selectSubcategory).toHaveBeenCalledWith('11');
    expect(fixture.componentInstance.expandedCategoryId()).toBe('10');
    expect(findButton(fixture.nativeElement, 'Pommes').getAttribute('aria-current')).toBe('page');
    expect(fixture.nativeElement.textContent).toContain('Tous les produits');
  });

  it('renders the commercial columns and a real QuantityInput for an available product', () => {
    state.products.set([product({ unit: 'PIECE' })]);
    state.total.set('1');
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const header = fixture.nativeElement.querySelector('.product-header') as HTMLElement;
    expect(header.textContent).toContain('Qté');
    expect(header.textContent).toContain('Article');
    expect(header.textContent).toContain('Détail');
    expect(header.textContent).toContain('Prix');
    expect(header.textContent).toContain('Unité');
    expect(header.textContent).toContain('Poids');
    expect(header.textContent).toContain('Origine');
    const quantity = fixture.nativeElement.querySelector(
      '.quantity-cell input',
    ) as HTMLInputElement;
    expect(quantity).toBeTruthy();
    expect(quantity.value).toBe('0');
    expect(cart.isEmpty()).toBeTrue();
    expect(fixture.nativeElement.textContent).not.toContain('Conditionnement');
    expect(fixture.nativeElement.textContent).not.toContain('Conditionnement : 1.000 pièce');
  });

  it('updates CartState and the real cart indicator without counting quantities as lines', () => {
    state.products.set([product({})]);
    state.total.set('1');
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const quantity = fixture.nativeElement.querySelector(
      '.quantity-cell input',
    ) as HTMLInputElement;

    enterQuantity(quantity, '3', fixture);
    expect(cart.lineFor('1')?.quantity).toBe('3');
    expect(cart.lineCount()).toBe(1);
    expect(cartIndicator(fixture.nativeElement)).toContain('Panier·1');
    expect(fixture.nativeElement.querySelector('.cart-indicator')?.getAttribute('aria-label')).toBe(
      'Ouvrir le panier, 1 référence',
    );
    expect(fixture.nativeElement.querySelector('.cart-indicator')?.getAttribute('href')).toBe(
      '/shop/cart',
    );

    enterQuantity(quantity, '5', fixture);
    expect(cart.lineFor('1')?.quantity).toBe('5');
    expect(cart.lineCount()).toBe(1);
    expect(cartIndicator(fixture.nativeElement)).toContain('Panier·1');

    enterQuantity(quantity, '0', fixture);
    expect(cart.isEmpty()).toBeTrue();
    expect(cartIndicator(fixture.nativeElement)).toContain('Panier·0');
  });

  it('counts two product references and preserves quantities across list replacement and pagination', () => {
    const first = product({ id: '1', unit: 'KG' });
    const second = product({ id: '2', unit: 'PIECE' });
    cart.setQuantity(first, '1');
    cart.setQuantity(second, '2');
    state.products.set([first]);
    state.total.set('2');
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    expect(cartIndicator(fixture.nativeElement)).toContain('Panier·2');
    expect(
      (fixture.nativeElement.querySelector('.quantity-cell input') as HTMLInputElement).value,
    ).toBe('1');

    state.products.set([]);
    fixture.detectChanges();
    expect(cart.lineCount()).toBe(2);

    state.products.set([first, second]);
    fixture.detectChanges();
    const quantities = [
      ...fixture.nativeElement.querySelectorAll('.quantity-cell input'),
    ] as HTMLInputElement[];
    expect(quantities.map((input) => input.value)).toEqual(['1', '2']);
    expect(cart.lineCount()).toBe(2);
  });

  it('accepts a decimal KG quantity and disables unavailable products', () => {
    const available = product({ id: '1', unit: 'KG' });
    const unavailable = product({ id: '2', available: false });
    cart.setQuantity(available, '2');
    state.products.set([available, unavailable]);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const quantities = [
      ...fixture.nativeElement.querySelectorAll('.quantity-cell input'),
    ] as HTMLInputElement[];

    enterQuantity(quantities[0], '1.5', fixture);
    expect(cart.lineFor('1')?.quantity).toBe('1.5');
    expect(cart.lineCount()).toBe(1);
    expect(fixture.nativeElement.textContent).not.toContain('Quantité entière requise.');
    expect(quantities[1].disabled).toBeTrue();
  });

  it('renders exact product information, promotion, image and unavailable state', () => {
    state.products.set([product({ available: false, promotional: true })]);
    state.total.set('1');
    state.hasMore.set(false);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const element: HTMLElement = fixture.nativeElement;
    expect(element.textContent).toContain('Tomates de test');
    expect(element.textContent).toContain('Prix promotionnel');
    expect(element.textContent).toContain('4.16 CHF');
    expect(element.textContent).toContain('5.46 CHF');
    expect(element.textContent).not.toContain('4.50 CHF');
    expect(element.textContent).not.toContain('5.90 CHF');
    expect(element.querySelector('.net-price')?.textContent).toContain('HT · TVA 8.10 %');
    expect(element.textContent).toContain('Suisse');
    expect(element.textContent).toContain('Indisponible');
    expect(element.querySelector('.catalog-count')?.textContent).toContain('1 / 1');
    expect(element.querySelector('img')?.getAttribute('src')).toBe('/catalog/products/1/image');
    expect(element.querySelector('img')?.getAttribute('loading')).toBe('lazy');
  });

  it('renders the audience publication HT price for Individual, Company and Employee', () => {
    const session = TestBed.inject(SessionState);
    const cases = [
      {
        identity: { userId: '1', email: 'individual@example.invalid', role: 'USER' as const, customerType: 'INDIVIDUAL' as const },
        product: product({ normalNetCents: 355, effectiveNetCents: 355, normalGrossCents: 364, effectiveGrossCents: 364, vatRate: '2.60' }),
        displayed: '3.55 CHF',
        hiddenGross: '3.64 CHF',
      },
      {
        identity: { userId: '2', email: 'company@example.invalid', role: 'USER' as const, customerType: 'COMPANY' as const },
        product: product({ normalNetCents: 1155, effectiveNetCents: 1155, normalGrossCents: 1185, effectiveGrossCents: 1185, vatRate: '2.60' }),
        displayed: '11.55 CHF',
        hiddenGross: '11.85 CHF',
      },
      {
        identity: { userId: '3', email: 'employee@example.invalid', role: 'EMPLOYEE' as const, customerType: 'INDIVIDUAL' as const },
        product: product({ promotional: true, normalNetCents: 1000, effectiveNetCents: 850, normalGrossCents: 1026, effectiveGrossCents: 872, vatRate: '2.60' }),
        displayed: '8.50 CHF',
        hiddenGross: '8.72 CHF',
      },
    ];

    for (const testCase of cases) {
      session.setAuthenticated(testCase.identity);
      state.products.set([testCase.product]);
      const fixture = TestBed.createComponent(CatalogPage);
      fixture.detectChanges();
      const price = fixture.nativeElement.querySelector('.price-cell') as HTMLElement;
      expect(price.textContent).toContain(testCase.displayed);
      expect(price.textContent).not.toContain(testCase.hiddenGross);
      expect(price.querySelector('.net-price')?.textContent).toContain('HT · TVA 2.60 %');
      fixture.destroy();
    }
  });

  it('keeps short and long prices on the same desktop axis away from the unit column', () => {
    state.products.set([
      product({ id: '1', effectiveNetCents: 355 }),
      product({ id: '2', effectiveNetCents: 9995 }),
      product({ id: '3', effectiveNetCents: 99995 }),
      product({ id: '4', effectiveNetCents: 123450 }),
    ]);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();

    const header = fixture.nativeElement.querySelector('.price-header') as HTMLElement;
    const prices = [
      ...fixture.nativeElement.querySelectorAll('.price-cell'),
    ] as HTMLElement[];
    const expectedPrices = ['3.55 CHF', '99.95 CHF', '999.95 CHF', '1 234.50 CHF'];
    prices.forEach((price, index) => {
      expect(price.querySelector('.effective-price')?.textContent).toContain(expectedPrices[index]);
    });
    expect(getComputedStyle(header).textAlign).toBe('right');
    expect(getComputedStyle(header).paddingInlineEnd).toBe(
      getComputedStyle(prices[0]).paddingInlineEnd,
    );
    expect(getComputedStyle(prices[0]).fontVariantNumeric).toContain('tabular-nums');
  });

  it('does not render absent optional product data', () => {
    state.products.set([product({ detail: null, origin: null, weightKg: null })]);
    state.total.set('1');
    state.hasMore.set(false);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('Détail test');
    expect(fixture.nativeElement.textContent).not.toContain('null');
    expect(fixture.nativeElement.textContent).not.toContain('undefined');
  });

  it('renders loading, initial error and empty states without exposing error details', () => {
    state.initialLoading.set(true);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement du catalogue');
    expect(fixture.nativeElement.textContent).not.toContain('Aucun produit');
    state.initialLoading.set(false);
    state.productsError.set(new Error('SENSITIVE_DETAIL'));
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger le catalogue');
    expect(fixture.nativeElement.textContent).not.toContain('SENSITIVE_DETAIL');
    state.productsError.set(null);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Aucun produit trouvé');
  });

  it('forwards search input and clear without adding another debounce', () => {
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    input.value = 'tomate';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(state.setSearchQuery).toHaveBeenCalledWith('tomate');
    (
      fixture.nativeElement.querySelector(
        '[aria-label="Effacer la recherche"]',
      ) as HTMLButtonElement
    ).click();
    expect(state.setSearchQuery).toHaveBeenCalledWith('');
    expect(fixture.componentInstance.searchInput()).toBe('');
  });

  it('loads from the sentinel only when more products can be requested', () => {
    state.products.set([product({})]);
    state.total.set('2');
    state.hasMore.set(true);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    MockIntersectionObserver.latest?.emit(true);
    expect(state.loadNextPage).toHaveBeenCalledTimes(1);
    expect(MockIntersectionObserver.latest?.options.rootMargin).toBe('300px 0px');

    state.nextPageLoading.set(true);
    MockIntersectionObserver.latest?.emit(true);
    state.nextPageLoading.set(false);
    state.hasMore.set(false);
    MockIntersectionObserver.latest?.emit(true);
    expect(state.loadNextPage).toHaveBeenCalledTimes(1);
  });

  it('disconnects the intersection observer on destruction', () => {
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const observer = MockIntersectionObserver.latest;
    fixture.destroy();
    expect(observer?.disconnect).toHaveBeenCalled();
  });

  it('logs out once, resets the Shop context, preserves the cart and navigates to login', async () => {
    const identity = session.identity();
    cart.setQuantity(product({}), '1');
    const logoutResponse = new Subject<void>();
    authApi.logout.and.returnValue(logoutResponse);
    const reset = spyOn(shopContext, 'reset').and.callThrough();
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    clickLogout(fixture.nativeElement);
    fixture.detectChanges();
    clickLogout(fixture.nativeElement);

    expect(authApi.logout).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.logoutPending()).toBeTrue();

    logoutResponse.next();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(session.status()).toBe('anonymous');
    expect(session.identity()).toBeNull();
    expect(reset).toHaveBeenCalledOnceWith();
    expect(navigate).toHaveBeenCalledOnceWith('/login');
    expect(cart.isEmpty()).toBeTrue();
    expect(cart.activeCompanyId()).toBeNull();
    expect(browserStorage.getItem('foodshop_cart:v1:42')).not.toBeNull();

    if (identity === null) {
      fail('Expected an authenticated identity');
      return;
    }
    session.setAuthenticated(identity);
    TestBed.flushEffects();
    expect(cart.lineFor('1')?.quantity).toBe('1');
  });

  it('keeps the authenticated session and attached cart when logout fails', () => {
    const identity = session.identity();
    authApi.logout.and.returnValue(throwError(() => new Error('SENSITIVE_DETAIL')));
    const reset = spyOn(shopContext, 'reset').and.callThrough();
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    cart.setQuantity(product({}), '2');
    clickLogout(fixture.nativeElement);
    fixture.detectChanges();

    expect(authApi.logout).toHaveBeenCalledTimes(1);
    expect(reset).not.toHaveBeenCalled();
    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(identity);
    expect(cart.activeCompanyId()).toBeNull();
    expect(cart.lineFor('1')?.quantity).toBe('2');
    expect(browserStorage.getItem('foodshop_cart:v1:42')).not.toBeNull();
    expect(navigate).not.toHaveBeenCalled();
    expect(fixture.componentInstance.logoutPending()).toBeFalse();
    expect(fixture.componentInstance.logoutError()).toBe(
      'Impossible de vous déconnecter. Réessayez.',
    );
    expect(fixture.nativeElement.textContent).toContain('Impossible de vous déconnecter');
    expect(fixture.nativeElement.textContent).not.toContain('SENSITIVE_DETAIL');
  });
});

class FakeCatalogState {
  readonly categories = signal<readonly CatalogCategory[]>([]);
  readonly categoriesLoading = signal(false);
  readonly categoriesError = signal<unknown | null>(null);
  readonly selectedCategoryId = signal<string | null>(null);
  readonly selectedSubcategoryId = signal<string | null>(null);
  readonly searchQuery = signal('');
  readonly products = signal<readonly CatalogProduct[]>([]);
  readonly total = signal('0');
  readonly initialLoading = signal(false);
  readonly nextPageLoading = signal(false);
  readonly productsError = signal<unknown | null>(null);
  readonly hasMore = signal(false);
  readonly initialize = jasmine.createSpy('initialize');
  readonly loadCategories = jasmine.createSpy('loadCategories');
  readonly loadInitialProducts = jasmine.createSpy('loadInitialProducts');
  readonly loadNextPage = jasmine.createSpy('loadNextPage');
  readonly selectCategory = jasmine.createSpy('selectCategory');
  readonly selectSubcategory = jasmine.createSpy('selectSubcategory');
  readonly setSearchQuery = jasmine.createSpy('setSearchQuery');
  readonly resetFilters = jasmine.createSpy('resetFilters');
}

class MockIntersectionObserver {
  static latest: MockIntersectionObserver | null = null;
  readonly observe = jasmine.createSpy('observe');
  readonly disconnect = jasmine.createSpy('disconnect');

  constructor(
    private readonly callback: IntersectionObserverCallback,
    readonly options: IntersectionObserverInit = {},
  ) {
    MockIntersectionObserver.latest = this;
  }

  emit(isIntersecting: boolean): void {
    this.callback(
      [{ isIntersecting } as IntersectionObserverEntry],
      this as unknown as IntersectionObserver,
    );
  }
}

class MemoryStorage implements Storage {
  private readonly values = new Map<string, string>();
  get length(): number { return this.values.size; }
  clear(): void { this.values.clear(); }
  getItem(key: string): string | null { return this.values.get(key) ?? null; }
  key(index: number): string | null { return [...this.values.keys()][index] ?? null; }
  removeItem(key: string): void { this.values.delete(key); }
  setItem(key: string, value: string): void { this.values.set(key, value); }
}

function product(options: {
  id?: string;
  unit?: CatalogProduct['unit'];
  available?: boolean;
  promotional?: boolean;
  detail?: string | null;
  origin?: string | null;
  weightKg?: string | null;
  normalNetCents?: number;
  effectiveNetCents?: number;
  normalGrossCents?: number;
  effectiveGrossCents?: number;
  vatRate?: string;
}): CatalogProduct {
  const id = options.id ?? '1';
  return {
    id,
    reference: `DEV-TEST-${id}`,
    name: `Tomates de test ${id}`,
    detail: options.detail === undefined ? 'Détail test' : options.detail,
    categoryId: '10',
    subcategoryId: '11',
    unit: options.unit ?? 'KG',
    unitQuantity: '1.000',
    unitContentValue: null,
    unitContentUnit: null,
    weightKg: options.weightKg === undefined ? '1.250' : options.weightKg,
    origin: options.origin === undefined ? 'Suisse' : options.origin,
    available: options.available ?? true,
    imageUrl: `/catalog/products/${id}/image`,
    price: {
      normalNetCents: options.normalNetCents ?? 546,
      effectiveNetCents: options.effectiveNetCents ?? (options.promotional ? 416 : 546),
      normalGrossCents: options.normalGrossCents ?? 590,
      effectiveGrossCents: options.effectiveGrossCents ?? (options.promotional ? 450 : 590),
      vatRate: options.vatRate ?? '8.10',
      isPromotional: options.promotional ?? false,
    },
  };
}

function enterQuantity(
  input: HTMLInputElement,
  value: string,
  fixture: { detectChanges(): void },
): void {
  input.value = value;
  input.dispatchEvent(new Event('input'));
  fixture.detectChanges();
}

function cartIndicator(element: HTMLElement): string {
  return element.querySelector('.cart-indicator')?.textContent?.replace(/\s/g, '') ?? '';
}

function clickLogout(element: HTMLElement): void {
  const button = [...element.querySelectorAll('button')].find((candidate) =>
    candidate.textContent?.includes('déconnecter'),
  );
  button?.click();
}

function findButton(element: HTMLElement, text: string): HTMLButtonElement {
  const button = [...element.querySelectorAll('button')].find((candidate) =>
    candidate.textContent?.trim().includes(text),
  );
  if (!button) {
    throw new Error(`Bouton introuvable : ${text}`);
  }
  return button;
}
