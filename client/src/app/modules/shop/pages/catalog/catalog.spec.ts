import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { MatDrawer } from '@angular/material/sidenav';
import { provideRouter } from '@angular/router';
import { provideTransloco } from '@jsverse/transloco';

import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { FormatService, ProductUnit } from '../../../../core/i18n/format.service';
import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../core/session/session-state';
import { CART_LOCAL_STORAGE } from '../../data-access/cart-storage';
import { EmployeeCompaniesApiService } from '../../data-access/employee-companies-api.service';
import { CatalogCategory, CatalogProduct } from '../../models/catalog.models';
import { ShopPrimaryNavigation } from '../../shell/shop-primary-navigation/shop-primary-navigation';
import { ShopUserMenu } from '../../shell/shop-user-menu/shop-user-menu';
import { CartState } from '../../state/cart-state';
import { CatalogState } from '../../state/catalog-state';
import { CatalogCategoryNavigation } from './category-navigation/category-navigation';
import { CatalogPage } from './catalog';
import { CatalogProductRow } from './product-row/product-row';

// IntersectionObserver, state and overlay doubles reproduce infinite loading, responsive drawers and focus behavior without relying on a real viewport.
describe('CatalogPage', () => {
  let authApi: jasmine.SpyObj<AuthApiService>;
  let employeeCompaniesApi: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let state: FakeCatalogState;
  let cart: CartState;
  let session: SessionState;
  let originalIntersectionObserver: typeof IntersectionObserver;

  beforeEach(async () => {
    window.scrollTo(0, 0);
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
    await TestBed.configureTestingModule({
      imports: [CatalogPage],
      providers: [
        provideRouter([]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
        { provide: AuthApiService, useValue: authApi },
        { provide: EmployeeCompaniesApiService, useValue: employeeCompaniesApi },
        { provide: CatalogState, useValue: state },
        { provide: CART_LOCAL_STORAGE, useValue: new MemoryStorage() },
        { provide: FormatService, useValue: frenchFormatService() },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    cart = TestBed.inject(CartState);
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
    window.scrollTo(0, 0);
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
    const navigations = fixture.debugElement.queryAll(By.directive(CatalogCategoryNavigation));
    expect(navigations).toHaveSize(2);
    expect(
      fixture.nativeElement.querySelector(
        '.mobile-categories app-catalog-category-navigation',
      ),
    ).toBeTruthy();
    expect(
      fixture.nativeElement.querySelector(
        '.desktop-categories app-catalog-category-navigation',
      ),
    ).toBeTruthy();
  });

  it('renders one ShopHeader primary navigation without the former local account actions', () => {
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('app-shop-header').length).toBe(1);
    expect(fixture.nativeElement.querySelectorAll('app-shop-primary-navigation').length).toBe(1);
    expect(fixture.nativeElement.querySelectorAll('app-shop-user-menu').length).toBe(1);
    expect(fixture.nativeElement.querySelector('a[href="/shop/profile"]')).toBeNull();
    expect(fixture.nativeElement.querySelectorAll('a[href="/shop/orders"]')).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('.logout-button')).toBeNull();
    expect(fixture.debugElement.query(By.directive(ShopUserMenu))).toBeTruthy();
    expect(fixture.debugElement.query(By.directive(ShopPrimaryNavigation))).toBeTruthy();
  });

  it('keeps ShopHeader and search together in the sticky region before catalog content', () => {
    state.products.set(
      Array.from({ length: 40 }, (_, index) => product({ id: `${index + 1}` })),
    );
    state.total.set('133');
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const sticky = fixture.nativeElement.querySelector('.catalog-sticky') as HTMLElement;
    const header = sticky.querySelector('app-shop-header') as HTMLElement;
    const search = sticky.querySelector('.search-field') as HTMLElement;
    const tools = sticky.querySelector('.catalog-tools') as HTMLElement;
    const count = tools.querySelector('.catalog-count') as HTMLElement;
    const content = fixture.nativeElement.querySelector('.catalog-drawer-container') as HTMLElement;
    expect(header).toBeTruthy();
    expect(search).toBeTruthy();
    expect(header.compareDocumentPosition(search) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(sticky.compareDocumentPosition(content) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(sticky.contains(fixture.nativeElement.querySelector('.mobile-categories-button'))).toBeFalse();
    expect(tools.contains(search)).toBeTrue();
    expect(count.textContent?.replace(/\s+/g, ' ').trim()).toBe('Affiché 40 sur 133 produits');
    expect(count.textContent).not.toContain('40 / 133');
    expect(fixture.nativeElement.querySelectorAll('.catalog-count').length).toBe(1);
    expect(fixture.nativeElement.querySelector('.products-heading .catalog-count')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('Commande rapide');
    expect(fixture.nativeElement.querySelector('#products-title')?.textContent).toContain('Produits');
    expect(fixture.nativeElement.querySelector('.catalog-layout')).toBeTruthy();
    expect(
      fixture.nativeElement.querySelector('.catalog-layout .load-more-sentinel'),
    ).toBeTruthy();
    expect(
      getComputedStyle(document.documentElement).getPropertyValue('--shop-mobile-nav-height').trim(),
    ).toBe('4.5rem');
    state.products.set([product({ id: '1' })]);
    state.total.set('1');
    fixture.detectChanges();
    expect(count.textContent?.replace(/\s+/g, ' ').trim()).toBe('Affiché 1 sur 1 produit');
    state.total.set('133');
    fixture.detectChanges();
    expect(count.textContent?.replace(/\s+/g, ' ').trim()).toBe('Affiché 1 sur 133 produits');
    const stickyStyle = getComputedStyle(sticky);
    expect(stickyStyle.position).toBe('sticky');
    expect(stickyStyle.top).toBe('0px');
  });

  it('updates catalog UI language without resetting the loaded catalog or cart', async () => {
    state.searchQuery.set('tomate');
    state.products.set([product({ id: '73' })]);
    state.total.set('1');
    const source = state.products()[0];
    cart.setQuantity(source, '2');
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Produits');
    expect(fixture.nativeElement.textContent).toContain('Tomates de test 73');

    await TestBed.inject(LocaleService).setLanguage('de');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Produkte');
    expect(fixture.nativeElement.textContent).toContain('Alle Produkte');
    expect(fixture.nativeElement.textContent).toContain('Tomates de test 73');
    expect(state.searchQuery()).toBe('tomate');
    expect(state.products().map(({ id }) => id)).toEqual(['73']);
    expect(state.initialize).toHaveBeenCalledTimes(1);
    expect(cart.lineFor('73')?.quantity).toBe('2');
  });

  it('keeps the desktop category sidebar sticky relative to the page viewport', () => {
    withDesktopViewport(() => {
      const fixture = TestBed.createComponent(CatalogPage);
      fixture.detectChanges();
      const drawerContent = fixture.nativeElement.querySelector(
        '.catalog-drawer-container .mat-drawer-content',
      ) as HTMLElement;
      const categories = fixture.nativeElement.querySelector('.desktop-categories') as HTMLElement;

      expect(getComputedStyle(drawerContent).overflowY).toBe('visible');
      expect(getComputedStyle(categories).position).toBe('sticky');
    });
  });

  it('raises the Material drawer layer above the bottom navigation only while it is open', async () => {
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector(
      '.mobile-categories-button',
    ) as HTMLButtonElement;
    const icon = trigger.querySelector('svg.categories-icon') as SVGElement;
    const container = fixture.nativeElement.querySelector(
      '.catalog-drawer-container',
    ) as HTMLElement;
    expect(trigger.textContent?.trim()).toBe('Catégories');
    expect(trigger.getAttribute('aria-label')).toBe('Ouvrir les catégories');
    expect(trigger.getAttribute('aria-controls')).toBe('mobile-categories-panel');
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    expect(icon).toBeTruthy();
    expect(icon.getAttribute('aria-hidden')).toBe('true');
    expect(icon.getAttribute('focusable')).toBe('false');
    expect(container.classList).not.toContain('drawer-open');

    trigger.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(container.classList).toContain('drawer-open');
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    expect(getComputedStyle(container).zIndex).toBe('11');
    expect(document.documentElement.classList).toContain('cdk-global-scrollblock');
  });

  it('enables the CDK scroll block before opening the drawer', () => {
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const operations: string[] = [];
    const documentScroll = scrollStrategy(fixture.componentInstance);
    spyOn(documentScroll, 'enable').and.callFake(() => operations.push('enable'));
    const drawer = jasmine.createSpyObj<MatDrawer>('MatDrawer', ['open']);
    drawer.open.and.callFake(() => {
      operations.push('open');
      return Promise.resolve('open');
    });

    fixture.componentInstance.openMobileCategories(drawer);

    expect(operations).toEqual(['enable', 'open']);
  });

  for (const scrollTop of [0, 1200]) {
    it(`restores the captured ${scrollTop}px scroll position before focusing the trigger`, () => {
      const fixture = TestBed.createComponent(CatalogPage);
      fixture.detectChanges();
      const trigger = fixture.nativeElement.querySelector(
        '.mobile-categories-button',
      ) as HTMLButtonElement;
      const operations: string[] = [];
      let simulatedScrollTop = 0;
      const documentScroll = scrollStrategy(fixture.componentInstance);
      spyOn(documentScroll, 'disable').and.callFake(() => {
        simulatedScrollTop = scrollTop;
        operations.push('disable-and-restore');
      });
      const focusTrigger = spyOn(trigger, 'focus').and.callFake((options?: FocusOptions) => {
        operations.push('focus');
        if (!options?.preventScroll) {
          simulatedScrollTop = 0;
        }
      });

      fixture.componentInstance.handleMobileCategoriesOpened(false);

      expect(operations).toEqual(['disable-and-restore', 'focus']);
      expect(simulatedScrollTop).toBe(scrollTop);
      expect(focusTrigger).toHaveBeenCalledOnceWith({ preventScroll: true });
    });
  }

  it('focuses the full-screen drawer close action and restores the trigger focus', async () => {
    await withMobileViewport(async () => {
      const fixture = TestBed.createComponent(CatalogPage);
      fixture.detectChanges();
      const trigger = fixture.nativeElement.querySelector(
        '.mobile-categories-button',
      ) as HTMLButtonElement;
      expect(getComputedStyle(trigger).display).not.toBe('none');
      expect(trigger.getClientRects().length).toBeGreaterThan(0);
      trigger.focus();
      const scrollTop = window.scrollY;
      trigger.click();
      await fixture.whenStable();
      fixture.detectChanges();

      const drawer = fixture.nativeElement.querySelector('.mobile-categories') as HTMLElement;
      const close = drawer.querySelector('.drawer-close-button') as HTMLButtonElement;
      expect(drawer.getAttribute('role')).toBe('dialog');
      expect(drawer.getAttribute('aria-modal')).toBe('true');
      expect(close.getAttribute('aria-label')).toBe('Fermer les catégories');
      expect(close.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true');
      expect(document.activeElement).toBe(close);
      const focusTrigger = spyOn(trigger, 'focus').and.callThrough();

      close.click();
      await fixture.whenStable();
      fixture.detectChanges();

      expect(drawer.classList).not.toContain('mat-drawer-opened');
      expect(document.documentElement.classList).not.toContain('cdk-global-scrollblock');
      expect(focusTrigger.calls.mostRecent().args).toEqual([{ preventScroll: true }]);
      expect(document.activeElement).toBe(trigger);
      expect(window.scrollY).toBe(scrollTop);
    });
  });

  it('closes the drawer on Escape and restores focus without resetting catalog state', async () => {
    await withMobileViewport(async () => {
      state.searchQuery.set('tomate');
      state.selectedCategoryId.set('10');
      state.products.set([product({ id: '80' })]);
      const fixture = TestBed.createComponent(CatalogPage);
      fixture.detectChanges();
      const trigger = fixture.nativeElement.querySelector(
        '.mobile-categories-button',
      ) as HTMLButtonElement;
      expect(getComputedStyle(trigger).display).not.toBe('none');
      expect(trigger.getClientRects().length).toBeGreaterThan(0);
      trigger.focus();
      const scrollTop = window.scrollY;
      trigger.click();
      await fixture.whenStable();
      fixture.detectChanges();
      const drawer = fixture.nativeElement.querySelector('.mobile-categories') as HTMLElement;
      const focusTrigger = spyOn(trigger, 'focus').and.callThrough();

      drawer.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27, bubbles: true }),
      );
      await fixture.whenStable();
      fixture.detectChanges();

      expect(drawer.classList).not.toContain('mat-drawer-opened');
      expect(focusTrigger.calls.mostRecent().args).toEqual([{ preventScroll: true }]);
      expect(document.activeElement).toBe(trigger);
      expect(window.scrollY).toBe(scrollTop);
      expect(fixture.componentInstance.searchInput()).toBe('tomate');
      expect(state.selectedCategoryId()).toBe('10');
      expect(state.products().map(({ id }) => id)).toEqual(['80']);
    });
  });

  it('keeps category expansion open and closes after a subcategory selection', async () => {
    state.categories.set([
      { id: '10', name: 'Fruits', iconKey: 'produce', subcategories: [{ id: '11', name: 'Pommes' }] },
    ]);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('.mobile-categories-button') as HTMLButtonElement).click();
    await fixture.whenStable();
    fixture.detectChanges();
    const drawer = fixture.nativeElement.querySelector('.mobile-categories') as HTMLElement;
    const trigger = fixture.nativeElement.querySelector(
      '.mobile-categories-button',
    ) as HTMLButtonElement;
    const focusTrigger = spyOn(trigger, 'focus').and.callThrough();

    findButton(drawer, 'Fruits').click();
    fixture.detectChanges();
    expect(state.selectCategory).toHaveBeenCalledWith('10');
    expect(drawer.classList).toContain('mat-drawer-opened');
    expect(findButton(drawer, 'Fruits').getAttribute('aria-expanded')).toBe('true');
    expect(focusTrigger).not.toHaveBeenCalled();

    findButton(drawer, 'Pommes').click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(state.selectSubcategory).toHaveBeenCalledWith('11');
    expect(drawer.classList).not.toContain('mat-drawer-opened');
    expect(focusTrigger).toHaveBeenCalledOnceWith({ preventScroll: true });
  });

  it('closes the drawer after selecting a category without subcategories', async () => {
    state.categories.set([{ id: '20', name: 'Pain', iconKey: 'grocery', subcategories: [] }]);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('.mobile-categories-button') as HTMLButtonElement).click();
    await fixture.whenStable();
    fixture.detectChanges();
    const drawer = fixture.nativeElement.querySelector('.mobile-categories') as HTMLElement;
    const trigger = fixture.nativeElement.querySelector(
      '.mobile-categories-button',
    ) as HTMLButtonElement;
    const focusTrigger = spyOn(trigger, 'focus').and.callThrough();

    findButton(drawer, 'Pain').click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(state.selectCategory).toHaveBeenCalledWith('20');
    expect(drawer.classList).not.toContain('mat-drawer-opened');
    expect(focusTrigger).toHaveBeenCalledOnceWith({ preventScroll: true });
  });

  it('restores focus without scrolling after a backdrop close', async () => {
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector(
      '.mobile-categories-button',
    ) as HTMLButtonElement;
    trigger.click();
    await fixture.whenStable();
    fixture.detectChanges();
    const focusTrigger = spyOn(trigger, 'focus').and.callThrough();
    const backdrop = fixture.nativeElement.querySelector('.mat-drawer-backdrop') as HTMLElement;

    backdrop.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.mobile-categories').classList).not.toContain(
      'mat-drawer-opened',
    );
    expect(focusTrigger).toHaveBeenCalledOnceWith({ preventScroll: true });
  });

  it('restores focus without scrolling after selecting all products', async () => {
    state.selectedCategoryId.set('10');
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector(
      '.mobile-categories-button',
    ) as HTMLButtonElement;
    trigger.click();
    await fixture.whenStable();
    fixture.detectChanges();
    const drawer = fixture.nativeElement.querySelector('.mobile-categories') as HTMLElement;
    const focusTrigger = spyOn(trigger, 'focus').and.callThrough();

    findButton(drawer, 'Tous les produits').click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(state.selectCategory).toHaveBeenCalledWith(null);
    expect(drawer.classList).not.toContain('mat-drawer-opened');
    expect(focusTrigger).toHaveBeenCalledOnceWith({ preventScroll: true });
  });

  it('shares category expansion across both navigation instances and forwards selection', () => {
    state.categories.set([
      { id: '10', name: 'Fruits', iconKey: 'produce', subcategories: [{ id: '11', name: 'Pommes' }] },
      { id: '20', name: 'Légumes', iconKey: 'produce', subcategories: [{ id: '21', name: 'Tomates' }] },
    ]);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const navigations = [
      ...fixture.nativeElement.querySelectorAll('app-catalog-category-navigation'),
    ] as HTMLElement[];
    expect(navigations).toHaveSize(2);
    expect(findButton(navigations[0], 'Fruits').getAttribute('aria-expanded')).toBe('false');
    expect(findButton(navigations[1], 'Fruits').getAttribute('aria-expanded')).toBe('false');
    expect(navigations[0].textContent).not.toContain('Pommes');
    expect(navigations[1].textContent).not.toContain('Tomates');

    findButton(navigations[0], 'Fruits').click();
    state.selectedCategoryId.set('10');
    fixture.detectChanges();
    expect(state.selectCategory).toHaveBeenCalledWith('10');
    for (const navigation of navigations) {
      expect(findButton(navigation, 'Fruits').getAttribute('aria-expanded')).toBe('true');
      expect(findButton(navigation, 'Fruits').getAttribute('aria-current')).toBe('page');
      expect(navigation.textContent).toContain('Pommes');
      expect(navigation.textContent).not.toContain('Tomates');
    }

    findButton(navigations[1], 'Pommes').click();
    state.selectedSubcategoryId.set('11');
    fixture.detectChanges();
    expect(state.selectSubcategory).toHaveBeenCalledWith('11');
    expect(fixture.componentInstance.expandedCategoryId()).toBe('10');
    expect(findButton(navigations[0], 'Pommes').getAttribute('aria-current')).toBe('page');
    expect(findButton(navigations[1], 'Pommes').getAttribute('aria-current')).toBe('page');
    expect(navigations[0].textContent).toContain('Tous les produits');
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

  it('shares one responsive column definition between the header and ProductRow', () => {
    withDesktopViewport(() => {
      state.products.set([product({ unit: 'PIECE' })]);
      const fixture = TestBed.createComponent(CatalogPage);
      fixture.detectChanges();
      const table = fixture.nativeElement.querySelector('.product-table') as HTMLElement;
      const header = fixture.nativeElement.querySelector('.product-header') as HTMLElement;
      const row = fixture.debugElement.query(By.directive(CatalogProductRow))
        .nativeElement as HTMLElement;
      const columns = getComputedStyle(table)
        .getPropertyValue('--catalog-product-columns')
        .trim();

      expect(row.tagName).toBe('ARTICLE');
      expect(columns).not.toBe('');
      expect(getComputedStyle(header).gridTemplateColumns).toBe(
        getComputedStyle(row).gridTemplateColumns,
      );
    });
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
    expect(cartIndicator(fixture.nativeElement)).toBe('1');
    expect(fixture.nativeElement.querySelector('.cart-action')?.getAttribute('aria-label')).toBe(
      'Ouvrir le panier, 1 référence',
    );
    expect(fixture.nativeElement.querySelector('.cart-action')?.getAttribute('href')).toBe(
      '/shop/cart',
    );

    enterQuantity(quantity, '5', fixture);
    expect(cart.lineFor('1')?.quantity).toBe('5');
    expect(cart.lineCount()).toBe(1);
    expect(cartIndicator(fixture.nativeElement)).toBe('1');

    quantity.dispatchEvent(new Event('focus'));
    enterQuantity(quantity, '', fixture);
    expect(quantity.value).toBe('');
    expect(cart.lineFor('1')?.quantity).toBe('5');
    expect(cartIndicator(fixture.nativeElement)).toBe('1');

    quantity.dispatchEvent(new Event('blur'));
    fixture.detectChanges();
    expect(quantity.value).toBe('5');
    expect(cart.lineFor('1')?.quantity).toBe('5');

    enterQuantity(quantity, '0', fixture);
    expect(cart.isEmpty()).toBeTrue();
    expect(cartIndicator(fixture.nativeElement)).toBe('0');
    expect(fixture.nativeElement.querySelector('.cart-action')?.getAttribute('aria-label')).toBe(
      'Ouvrir le panier, aucune référence',
    );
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
    expect(cartIndicator(fixture.nativeElement)).toBe('2');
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

  it('rejects a fractional KG package count and disables unavailable products', () => {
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
    expect(cart.lineFor('1')?.quantity).toBe('2');
    expect(cart.lineCount()).toBe(1);
    expect(fixture.nativeElement.textContent).toContain('Quantité entière requise.');
    expect(quantities[1].disabled).toBeTrue();
  });

  it('describes KG pricing and exact package weight without approximation', () => {
    state.products.set([product({ weightKg: '1.500', effectiveNetCents: 3500 })]);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('35.00 CHF / kg');
    expect(fixture.nativeElement.textContent).toContain('1 conditionnement : 1,5 kg');
    expect(fixture.nativeElement.textContent).not.toContain('≈');
  });

	for (const test of [
		{ unit: 'KG' as const, minimum: 3, quantity: 'Dès 3 cond.', suffix: '/ kg' },
		{ unit: 'PIECE' as const, minimum: 3, quantity: 'Dès 3 pièces', suffix: '/ pièce' },
		{ unit: 'COLIS' as const, minimum: 3, quantity: 'Dès 3 colis', suffix: '/ colis' },
		{ unit: 'BOUTEILLE' as const, minimum: 3, quantity: 'Dès 3 bouteilles', suffix: '/ bouteille' },
		{ unit: 'KG' as const, minimum: 1, quantity: 'Dès 1 cond.', suffix: '/ kg' },
		{ unit: 'PIECE' as const, minimum: 1, quantity: 'Dès 1 pièce', suffix: '/ pièce' },
		{ unit: 'COLIS' as const, minimum: 1, quantity: 'Dès 1 colis', suffix: '/ colis' },
		{ unit: 'BOUTEILLE' as const, minimum: 1, quantity: 'Dès 1 bouteille', suffix: '/ bouteille' },
	]) {
		it(`renders an accessible threshold offer for ${test.unit} with minimum ${test.minimum}`, () => {
			state.products.set([product({ unit: test.unit, normalNetCents: 3500,
				promotionOffer: { minimumQuantity: test.minimum, finalNetCents: 3150, finalGrossCents: 3405 } })]);
			const fixture = TestBed.createComponent(CatalogPage);
			fixture.detectChanges();
			const offer = fixture.nativeElement.querySelector('.threshold-offer') as HTMLElement;
			expect(offer.textContent).toContain(test.quantity);
			expect(offer.querySelector('del')?.textContent).toContain(`35.00 CHF ${test.suffix}`);
			expect(offer.querySelector('strong')?.textContent).toContain(`31.50 CHF ${test.suffix}`);
			expect(offer.getAttribute('aria-label')).toContain('ancien prix 35.00 CHF');
			expect(offer.getAttribute('aria-label')).toContain('nouveau prix 31.50 CHF');
		});
	}

	it('renders CHF 5.95 as the threshold final price without changing the effective price', () => {
		state.products.set([product({ normalNetCents: 3500, effectiveNetCents: 3500,
			promotionOffer: { minimumQuantity: 3, finalNetCents: 595, finalGrossCents: 643 } })]);
		const fixture = TestBed.createComponent(CatalogPage);
		fixture.detectChanges();
		const offer = fixture.nativeElement.querySelector('.threshold-offer') as HTMLElement;
		expect(offer.querySelector('strong')?.textContent).toContain('5.95 CHF / kg');
		expect(fixture.componentInstance.displayedProducts()[0].price.effectiveNetCents).toBe(3500);
	});

  it('makes legacy units and KG without a package weight unavailable', () => {
    state.products.set([
      product({ id: '1', unit: 'G' }),
      product({ id: '2', unit: 'KG', weightKg: null }),
    ]);
    const fixture = TestBed.createComponent(CatalogPage);
    fixture.detectChanges();
    const inputs = [...fixture.nativeElement.querySelectorAll('.quantity-cell input')] as HTMLInputElement[];
    expect(inputs.every((input) => input.disabled)).toBeTrue();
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
    expect(element.querySelector('.net-price')?.textContent).toContain('HT · TVA 8,1%');
    expect(element.textContent).toContain('Suisse');
    expect(element.textContent).toContain('Indisponible');
    expect(element.querySelector('.catalog-count')?.textContent?.replace(/\s+/g, ' ').trim()).toBe(
      'Affiché 1 sur 1 produit',
    );
    expect(element.querySelector('.product-list .product-image img')?.getAttribute('src')).toBe(
      '/catalog/products/1/image/320?v=thumb-1',
    );
    expect(element.querySelector('.product-list .product-image img')?.getAttribute('loading')).toBe(
      'lazy',
    );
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
      expect(price.querySelector('.net-price')?.textContent).toContain('HT · TVA 2,6%');
      fixture.destroy();
    }
  });

  it('keeps short and long prices on the same desktop axis away from the unit column', () => {
    withDesktopViewport(() => {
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
        expect(price.querySelector('.effective-price')?.textContent).toContain(
          expectedPrices[index],
        );
      });
      expect(getComputedStyle(header).textAlign).toBe('right');
      expect(getComputedStyle(header).paddingInlineEnd).toBe(
        getComputedStyle(prices[0]).paddingInlineEnd,
      );
      expect(getComputedStyle(prices[0]).fontVariantNumeric).toContain('tabular-nums');
    });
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

});

function frenchFormatService(): Pick<
  FormatService,
  'formatCurrency' | 'formatNumber' | 'formatQuantity' | 'formatPercent' | 'unitLabel'
> {
  const unitLabel = (unit: ProductUnit, singular = true): string => ({
    KG: 'kg', G: 'g', L: 'l', ML: 'ml',
    PIECE: singular ? 'pièce' : 'pièces',
    BOUTEILLE: singular ? 'bouteille' : 'bouteilles',
    COLIS: 'colis',
  })[unit];
  const decimal = (value: string): string => {
    const [whole, fraction = ''] = value.split('.');
    const trimmed = fraction.replace(/0+$/, '');
    return trimmed === '' ? whole : `${whole},${trimmed}`;
  };
  return {
    formatCurrency: (cents) => new Intl.NumberFormat('fr-CH', {
      style: 'currency', currency: 'CHF', minimumFractionDigits: 2, maximumFractionDigits: 2,
    }).format(Number(cents) / 100),
    formatNumber: (value) => String(value).replace('.', ','),
    formatQuantity: (value, unit) => `${decimal(value)} ${unitLabel(unit, /^1(?:\.0+)?$/.test(value))}`,
    formatPercent: (value) => `${String(value).replace('.', ',').replace(/0+$/, '').replace(/,$/, '')}%`,
    unitLabel,
  };
}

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
	promotionOffer?: CatalogProduct['promotionOffer'];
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
    thumbnailUrl: `/catalog/products/${id}/image/320?v=thumb-${id}`,
    hasImage: true,
    price: {
      normalNetCents: options.normalNetCents ?? 546,
      effectiveNetCents: options.effectiveNetCents ?? (options.promotional ? 416 : 546),
      normalGrossCents: options.normalGrossCents ?? 590,
      effectiveGrossCents: options.effectiveGrossCents ?? (options.promotional ? 450 : 590),
      vatRate: options.vatRate ?? '8.10',
      isPromotional: options.promotional ?? false,
    },
		promotionOffer: options.promotionOffer ?? null,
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
  return element.querySelector('.cart-badge')?.textContent?.trim() ?? '';
}

function scrollStrategy(component: CatalogPage): { enable(): void; disable(): void } {
  return (
    component as unknown as {
      documentScroll: { enable(): void; disable(): void };
    }
  ).documentScroll;
}

function withDesktopViewport(run: () => void): void {
  const testFrame = window.frameElement as HTMLElement | null;
  const browserWindow = window.top ?? window;
  const originalOuterWidth = browserWindow.outerWidth;
  const originalOuterHeight = browserWindow.outerHeight;
  const originalFrameWidth = testFrame?.style.width ?? '';
  const originalFrameHeight = testFrame?.style.height ?? '';
  try {
    if (testFrame) {
      testFrame.style.width = '1200px';
      testFrame.style.height = '900px';
    } else {
      browserWindow.resizeTo(1200, 900);
    }
    window.dispatchEvent(new Event('resize'));
    expect(window.matchMedia('(min-width: 48rem)').matches).toBeTrue();
    run();
  } finally {
    if (testFrame) {
      testFrame.style.width = originalFrameWidth;
      testFrame.style.height = originalFrameHeight;
    } else {
      browserWindow.resizeTo(originalOuterWidth, originalOuterHeight);
    }
    window.dispatchEvent(new Event('resize'));
  }
}

async function withMobileViewport(run: () => Promise<void>): Promise<void> {
  const testFrame = window.frameElement as HTMLElement | null;
  const browserWindow = window.top ?? window;
  const originalOuterWidth = browserWindow.outerWidth;
  const originalOuterHeight = browserWindow.outerHeight;
  const originalFrameWidth = testFrame?.style.width ?? '';
  const originalFrameHeight = testFrame?.style.height ?? '';
  const originalActiveElement = document.activeElement;
  try {
    if (testFrame) {
      testFrame.style.width = '480px';
      testFrame.style.height = '800px';
    } else {
      browserWindow.resizeTo(480, 800);
    }
    window.dispatchEvent(new Event('resize'));
    expect(window.matchMedia('(min-width: 48rem)').matches).toBeFalse();
    await run();
  } finally {
    if (document.activeElement instanceof HTMLElement) {
      document.activeElement.blur();
    }
    if (testFrame) {
      testFrame.style.width = originalFrameWidth;
      testFrame.style.height = originalFrameHeight;
    } else {
      browserWindow.resizeTo(originalOuterWidth, originalOuterHeight);
    }
    window.dispatchEvent(new Event('resize'));
    if (
      originalActiveElement instanceof HTMLElement
      && originalActiveElement !== document.body
      && originalActiveElement.isConnected
    ) {
      originalActiveElement.focus({ preventScroll: true });
    }
  }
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
