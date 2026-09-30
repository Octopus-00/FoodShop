import { HttpErrorResponse } from '@angular/common/http';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { BehaviorSubject, of, Subject, throwError } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { AuthApiService } from '../../../../../core/auth/auth-api.service';
import { AuthIdentity } from '../../../../../core/auth/auth.models';
import { FormatService } from '../../../../../core/i18n/format.service';
import { LocaleService } from '../../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../../core/session/session-state';
import { CART_LOCAL_STORAGE } from '../../../data-access/cart-storage';
import { EmployeeCompaniesApiService } from '../../../data-access/employee-companies-api.service';
import { EmployeeCompany } from '../../../data-access/employee-companies-api.models';
import { ShopStatusApiService } from '../../../data-access/shop-status-api.service';
import { CatalogProduct } from '../../../models/catalog.models';
import { CartState } from '../../../state/cart-state';
import { ClientOrdersApiService } from '../../data-access/client-orders-api.service';
import { ClientOrderPage } from '../../models/client-orders.models';
import { ShopContextService } from '../../../shell/shop-context';
import { ShopSessionCoordinator } from '../../../shell/shop-session-coordinator';
import { ShopStatusService } from '../../../shell/shop-status';
import { ShopHeader } from '../../../shell/shop-header/shop-header';
import { ShopPrimaryNavigation } from '../../../shell/shop-primary-navigation/shop-primary-navigation';
import { ShopUserMenu } from '../../../shell/shop-user-menu/shop-user-menu';
import { ClientOrderListPage } from './client-order-list';

@Component({ template: '' })
class RouteStub {}

// Session and Company-context effects are settled before loading so each request is proven to use the correct historical owner projection.
describe('ClientOrderListPage', () => {
  let api: jasmine.SpyObj<ClientOrdersApiService>;
  let authApi: jasmine.SpyObj<AuthApiService>;
  let employeeCompaniesApi: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let shopStatusApi: jasmine.SpyObj<ShopStatusApiService>;
  let query: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
  let session: SessionState;
  let shopContext: ShopContextService;
  let cart: CartState;
  let storage: MemoryStorage;
  let router: Router;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ClientOrdersApiService>('ClientOrdersApiService', ['listOrders']);
    authApi = jasmine.createSpyObj<AuthApiService>('AuthApiService', ['logout']);
    employeeCompaniesApi = jasmine.createSpyObj<EmployeeCompaniesApiService>(
      'EmployeeCompaniesApiService',
      ['listEmployeeCompanies'],
    );
    shopStatusApi = jasmine.createSpyObj<ShopStatusApiService>('ShopStatusApiService', [
      'getStatus',
    ]);
    query = new BehaviorSubject(convertToParamMap({}));
    storage = new MemoryStorage();
    await TestBed.configureTestingModule({
      imports: [ClientOrderListPage],
      providers: [
        provideRouter([{ path: '**', component: RouteStub }]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: ClientOrdersApiService, useValue: api },
        { provide: ActivatedRoute, useValue: { queryParamMap: query, snapshot: {} } },
        { provide: AuthApiService, useValue: authApi },
        { provide: EmployeeCompaniesApiService, useValue: employeeCompaniesApi },
        { provide: ShopStatusApiService, useValue: shopStatusApi },
        { provide: CART_LOCAL_STORAGE, useValue: storage },
        {
          provide: FormatService,
          useValue: {
            formatCurrency: (cents: string) => cents === '6551' ? 'CHF 65.51' : `CHF ${cents}`,
            formatDateTime: () => '08.09.2026 12:00',
          },
        },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    session = TestBed.inject(SessionState);
    shopContext = TestBed.inject(ShopContextService);
    cart = TestBed.inject(CartState);
    TestBed.inject(ShopSessionCoordinator);
    router = TestBed.inject(Router);
    session.setAuthenticated({
      userId: '42', email: 'client@example.invalid', role: 'USER', customerType: 'INDIVIDUAL',
    });
  });

  it('shows loading, then exact order data and named pagination', () => {
    const response = new Subject<ClientOrderPage>();
    api.listOrders.and.returnValue(response);
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement de vos commandes');

    response.next(page([summary('9007199254740993', 'CANCELLED')]));
    fixture.detectChanges();

    expect(api.listOrders).toHaveBeenCalledWith(1, 40);
    expect(fixture.nativeElement.textContent).toContain('FS-48B');
    expect(fixture.nativeElement.textContent).toContain('Annulée');
    expect(fixture.nativeElement.textContent).toContain('CHF 65.51');
    expect(fixture.nativeElement.textContent).not.toContain('Livraison prévue');
    expect(fixture.nativeElement.textContent).not.toContain('10.09.2026');
    expect(fixture.nativeElement.querySelector('nav[aria-label="Pagination des commandes"]')).toBeTruthy();
    expect(linkTo(fixture.nativeElement, '/shop/orders/9007199254740993')).toBeTruthy();
  });

  it('switches FR, DE, IT and EN in place without refetching or changing the order', async () => {
    api.listOrders.and.returnValue(of(page([summary('9007199254740993', 'PENDING')])));
    await router.navigateByUrl('/shop/orders');
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    const locale = TestBed.inject(LocaleService);
    const expected = [
      ['fr', 'Mes commandes', 'Commande reçue', 'À la livraison · en attente'],
      ['de', 'Meine Bestellungen', 'Bestellung eingegangen', 'Bei Lieferung · ausstehend'],
      ['it', 'I miei ordini', 'Ordine ricevuto', 'Alla consegna · in attesa'],
      ['en', 'My orders', 'Order received', 'On delivery · pending'],
    ] as const;

    for (const [language, title, status, payment] of expected) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).withContext(language).toContain(title);
      expect(fixture.nativeElement.textContent).withContext(language).toContain(status);
      expect(fixture.nativeElement.textContent).withContext(language).toContain(payment);
      expect(fixture.nativeElement.textContent).withContext(language).toContain('FS-48B');
      expect(linkTo(fixture.nativeElement, '/shop/orders/9007199254740993')).toBeTruthy();
    }
    expect(api.listOrders).toHaveBeenCalledTimes(1);
    expect(router.url).toBe('/shop/orders');
  });

  it('uses the shared Orders shell without catalogue search or categories', async () => {
    api.listOrders.and.returnValue(of(page([])));
    await router.navigateByUrl('/shop/orders');
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();

    expect(fixture.debugElement.queryAll(By.directive(ShopHeader))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopPrimaryNavigation))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopUserMenu))).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('.orders-toolbar')).toBeNull();
    expect(fixture.nativeElement.querySelector('.orders-content')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('[aria-current="page"]')?.textContent).toContain('Commandes');
    expect(fixture.nativeElement.querySelector('input[type="search"]')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('Catégories');
  });

  it('shows the empty state with a catalogue action for a customer', () => {
    api.listOrders.and.returnValue(of(page([])));
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("Vous n'avez aucune commande pour le moment.");
    expect(linkTo(fixture.nativeElement, '/shop')).toBeTruthy();
  });

  it('shows an error and retries', () => {
    api.listOrders.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500 })),
      of(page([summary('1', 'PENDING')])),
    );
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger vos commandes.');

    buttonWithText(fixture.nativeElement, 'Réessayer').click();
    fixture.detectChanges();
    expect(api.listOrders).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Commande reçue');
  });

  it('normalizes an invalid page and paginates through the URL', async () => {
    api.listOrders.and.returnValue(of({ ...page([summary('1', 'PENDING')]), total: '41' }));
    query.next(convertToParamMap({ page: '01' }));
    const router = TestBed.inject(Router);
    spyOn(router, 'navigate').and.resolveTo(true);
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    expect(api.listOrders).toHaveBeenCalledWith(1, 40);

    buttonWithText(fixture.nativeElement, 'Suivante').click();
    await fixture.whenStable();
    expect(router.navigate).toHaveBeenCalledWith([], jasmine.objectContaining({ queryParams: { page: 2 } }));
  });

  it('logs out once, resets the Shop context, preserves the Company cart and navigates to login', async () => {
    const identity = employee('42');
    session.setAuthenticated(identity);
    api.listOrders.and.returnValue(of(page([])));
    employeeCompaniesApi.listEmployeeCompanies.and.returnValue(
      of([company('10', 'A'), company('20', 'B')]),
    );
    const logoutResponse = new Subject<void>();
    authApi.logout.and.returnValue(logoutResponse);
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    const attachUser = spyOn(cart, 'attachUser').and.callThrough();

    expect(shopContext.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();
    expect(attachUser).toHaveBeenCalledOnceWith('42', '10');
    expect(cart.activeCompanyId()).toBe('10');
    const shopStatus = TestBed.inject(ShopStatusService);
    TestBed.flushEffects();
    expect(shopStatus.state()).toBe('open');
    expect(shopStatus.timezone()).toBeNull();
    expect(shopStatusApi.getStatus).not.toHaveBeenCalled();
    cart.setQuantity(product('7'), '3');
    const persisted = storage.getItem('foodshop_cart:v1:42:company:10');
    expect(persisted).not.toBeNull();
    const reset = spyOn(shopContext, 'reset').and.callThrough();

    const menu = fixture.debugElement.query(By.directive(ShopUserMenu)).componentInstance as ShopUserMenu;
    menu.logout(new MouseEvent('click'));
    fixture.detectChanges();
    menu.logout(new MouseEvent('click'));

    expect(authApi.logout).toHaveBeenCalledTimes(1);
    logoutResponse.next();
    TestBed.flushEffects();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(session.status()).toBe('anonymous');
    expect(session.identity()).toBeNull();
    expect(reset).toHaveBeenCalledOnceWith();
    expect(shopContext.companies()).toEqual([]);
    expect(shopContext.selectedCompanyId()).toBeNull();
    expect(shopContext.selectedCompany()).toBeNull();
    expect(shopContext.status()).toBe('idle');
    expect(cart.isEmpty()).toBeTrue();
    expect(cart.activeCompanyId()).toBeNull();
    expect(shopStatus.state()).toBe('idle');
    expect(shopStatus.timezone()).toBeNull();
    expect(shopStatusApi.getStatus).not.toHaveBeenCalled();
    expect(storage.getItem('foodshop_cart:v1:42:company:10')).toBe(persisted);
    expect(navigate).toHaveBeenCalledOnceWith('/login');
  });

  it('keeps the authenticated Employee context and cart when logout fails', () => {
    const identity = employee('42');
    session.setAuthenticated(identity);
    api.listOrders.and.returnValue(of(page([])));
    const companies = [company('10', 'A'), company('20', 'B')];
    employeeCompaniesApi.listEmployeeCompanies.and.returnValue(of(companies));
    authApi.logout.and.returnValue(throwError(() => new Error('SENSITIVE_DETAIL')));
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();

    expect(shopContext.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();
    cart.setQuantity(product('7'), '3');
    const persisted = storage.getItem('foodshop_cart:v1:42:company:10');
    expect(persisted).not.toBeNull();
    const reset = spyOn(shopContext, 'reset').and.callThrough();

    const menu = fixture.debugElement.query(By.directive(ShopUserMenu)).componentInstance as ShopUserMenu;
    menu.logout(new MouseEvent('click'));
    fixture.detectChanges();

    expect(authApi.logout).toHaveBeenCalledTimes(1);
    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(identity);
    expect(reset).not.toHaveBeenCalled();
    expect(shopContext.companies()).toEqual(companies);
    expect(shopContext.selectedCompanyId()).toBe('10');
    expect(shopContext.selectedCompany()).toEqual(company('10', 'A'));
    expect(shopContext.status()).toBe('ready');
    expect(cart.activeCompanyId()).toBe('10');
    expect(cart.lineFor('7')?.quantity).toBe('3');
    expect(storage.getItem('foodshop_cart:v1:42:company:10')).toBe(persisted);
    expect(navigate).not.toHaveBeenCalled();
    expect(menu.logoutPending()).toBeFalse();
    expect(menu.logoutError()).toBe('shop.shell.accountMenu.logoutError');
    expect(menu.logoutError()).not.toContain('SENSITIVE_DETAIL');
  });
});

function summary(id: string, status: 'PENDING' | 'CANCELLED') {
  return { id, orderNumber: 'FS-48B', createdAt: new Date('2026-09-08T10:00:00Z'), status, paymentMode: 'DELIVERY' as const, paymentStatus: 'PENDING' as const, totalTtcCents: '6551' };
}

function page(items: ReturnType<typeof summary>[]): ClientOrderPage {
  return { items, page: 1, limit: 40, total: String(items.length) };
}

function employee(userId: string): AuthIdentity {
  return {
    userId,
    email: 'employee@example.invalid',
    role: 'EMPLOYEE',
    customerType: 'INDIVIDUAL',
  };
}

function company(companyId: string, name: string): EmployeeCompany {
  return { companyId, name };
}

function product(id: string): CatalogProduct {
  return {
    id,
    reference: `REF-${id}`,
    name: `Produit ${id}`,
    detail: null,
    categoryId: '10',
    subcategoryId: '11',
    price: {
      normalNetCents: 450,
      effectiveNetCents: 450,
      normalGrossCents: 486,
      effectiveGrossCents: 486,
      vatRate: '8.10',
      isPromotional: false,
    },
    unit: 'KG',
    unitQuantity: null,
    unitContentValue: null,
    unitContentUnit: null,
    weightKg: '1.000',
    origin: null,
    available: true,
    imageUrl: `/catalog/products/${id}/image`,
    hasImage: false,
  };
}

function linkTo(root: HTMLElement, href: string): HTMLAnchorElement | undefined {
  return [...root.querySelectorAll('a')].find((link) => link.getAttribute('href') === href);
}

function buttonWithText(root: HTMLElement, text: string): HTMLButtonElement {
  const button = [...root.querySelectorAll('button')].find((candidate) => candidate.textContent?.includes(text));
  if (!button) throw new Error(`button not found: ${text}`);
  return button;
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
