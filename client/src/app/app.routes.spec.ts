import { provideHttpClient } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { provideTransloco } from '@jsverse/transloco';
import { of } from 'rxjs';

import { App } from './app';
import { routes } from './app.routes';
import { AuthApiService } from './core/auth/auth-api.service';
import { AuthIdentity } from './core/auth/auth.models';
import { foodshopTranslocoConfig } from './core/i18n/transloco.config';
import { FoodShopTranslocoLoader } from './core/i18n/transloco-loader';
import { SessionState } from './core/session/session-state';
import { EmployeeCompaniesApiService } from './modules/shop/data-access/employee-companies-api.service';
import { ShopStatusApiService } from './modules/shop/data-access/shop-status-api.service';
import { ShopContextService } from './modules/shop/shell/shop-context';
import { ShopUserMenu } from './modules/shop/shell/shop-user-menu/shop-user-menu';
import { ADMIN_ROUTES } from './modules/admin/admin.routes';
import { SHOP_ROUTES } from './modules/shop/shop.routes';

// Navigation runs through the real route tree so lazy layouts, guards, redirects and route-scoped providers are verified together.
describe('application routes', () => {
  it('should keep home public for an unknown session', async () => {
    const { fixture, router } = await navigate('/');

    expect(router.url).toBe('/');
    expect(fixture.nativeElement.querySelector('app-public-layout')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-home')).toBeTruthy();
  });

  it('should allow an anonymous visitor to open login', async () => {
    const { fixture, router } = await navigate('/login', (session) => session.setAnonymous());

    expect(router.url).toBe('/login');
    expect(fixture.nativeElement.querySelector('app-public-layout')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-login')).toBeTruthy();
  });

  it('should expose Contact to anonymous and authenticated visitors', async () => {
    let result = await navigate('/contact', (session) => session.setAnonymous());
    expect(result.router.url).toBe('/contact');
    expect(result.fixture.nativeElement.querySelector('app-public-layout app-contact')).toBeTruthy();

    result = await navigate('/contact', authenticated('USER', 'INDIVIDUAL'));
    expect(result.router.url).toBe('/contact');
    expect(result.fixture.nativeElement.querySelector('app-public-layout app-contact')).toBeTruthy();
  });

  for (const route of ['/forgot-password', '/set-password', '/reset-password']) {
    it(`should expose the public auth page ${route}`, async () => {
      const { fixture, router } = await navigate(route, (session) => session.setAnonymous());
      expect(router.url).toBe(route);
      expect(fixture.nativeElement.querySelector('app-public-layout')).toBeTruthy();
      expect(fixture.nativeElement.querySelector(route === '/forgot-password' ? 'app-forgot-password' : 'app-password')).toBeTruthy();
    });
  }

  it('should redirect anonymous protected navigation to login', async () => {
    let result = await navigate('/admin', (session) => session.setAnonymous());
    expect(result.router.url).toBe('/login');
    expect(result.fixture.nativeElement.querySelector('app-login')).toBeTruthy();

    result = await navigate('/shop', (session) => session.setAnonymous());
    expect(result.router.url).toBe('/login');

    result = await navigate('/shop/cart', (session) => session.setAnonymous());
    expect(result.router.url).toBe('/login');

    result = await navigate('/shop/orders', (session) => session.setAnonymous());
    expect(result.router.url).toBe('/login');
  });

  it('should allow ADMIN administration and redirect shop or login to admin', async () => {
    let result = await navigate('/admin', authenticated('ADMIN', 'INDIVIDUAL'));
    expect(result.router.url).toBe('/admin');
    expect(result.fixture.nativeElement.querySelector('app-admin-home')).toBeTruthy();

    result = await navigate('/shop', authenticated('ADMIN', 'INDIVIDUAL'));
    expect(result.router.url).toBe('/admin');

    result = await navigate('/shop/cart', authenticated('ADMIN', 'INDIVIDUAL'));
    expect(result.router.url).toBe('/admin');

    result = await navigate('/login', authenticated('ADMIN', 'INDIVIDUAL'));
    expect(result.router.url).toBe('/admin');
  });

  for (const customerType of ['INDIVIDUAL', 'COMPANY'] as const) {
    it(`should allow a ${customerType} USER shop and redirect admin or login to shop`, async () => {
      let result = await navigate('/shop', authenticated('USER', customerType));
      expect(result.router.url).toBe('/shop');
      expect(result.fixture.nativeElement.querySelector('app-catalog')).toBeTruthy();

      result = await navigate('/shop/cart', authenticated('USER', customerType));
      expect(result.router.url).toBe('/shop/cart');
      expect(result.fixture.nativeElement.querySelector('app-cart')).toBeTruthy();

      result = await navigate('/shop/orders', authenticated('USER', customerType));
      expect(result.router.url).toBe('/shop/orders');
      expect(result.fixture.nativeElement.querySelector('app-client-order-list')).toBeTruthy();

      result = await navigate('/admin', authenticated('USER', customerType));
      expect(result.router.url).toBe('/shop');

      result = await navigate('/login', authenticated('USER', customerType));
      expect(result.router.url).toBe('/shop');
    });
  }

  it('should isolate an EMPLOYEE to client orders', async () => {
    for (const url of ['/shop', '/shop/cart', '/admin', '/login']) {
      const result = await navigate(url, authenticated('EMPLOYEE', 'COMPANY'));
      expect(result.router.url).toBe('/shop/orders');
      expect(result.fixture.nativeElement.querySelector('app-client-order-list')).toBeTruthy();
    }
    const result = await navigate('/shop/orders', authenticated('EMPLOYEE', 'COMPANY'));
    expect(result.router.url).toBe('/shop/orders');
  });

  it('redirects an EMPLOYEE without a selected Company from a cart deep-link to the Shop context screen', async () => {
    const result = await navigate('/shop/cart', authenticated('EMPLOYEE', 'INDIVIDUAL'));

    expect(result.router.url).toBe('/shop');
    expect(result.fixture.nativeElement.querySelector('app-cart')).toBeNull();
    expect(result.fixture.nativeElement.querySelector('app-employee-company-context')).toBeTruthy();
    expect(result.employeeCompaniesApi.listEmployeeCompanies).toHaveBeenCalledTimes(1);
  });

  it('allows an EMPLOYEE with a selected Company to open the cart without reloading its context', async () => {
    const result = await navigate('/shop/cart', (session, context, employeeCompaniesApi) => {
      authenticated('EMPLOYEE', 'INDIVIDUAL')(session);
      employeeCompaniesApi.listEmployeeCompanies.and.returnValue(
        of([{ companyId: '10', name: 'Entreprise A' }]),
      );
      context.initialize();
    });

    expect(result.router.url).toBe('/shop/cart');
    expect(result.fixture.nativeElement.querySelector('app-cart')).toBeTruthy();
    expect(result.context.selectedCompanyId()).toBe('10');
    expect(result.employeeCompaniesApi.listEmployeeCompanies).toHaveBeenCalledTimes(1);
  });

  it('should redirect an unknown session away from shop, admin, and login', async () => {
    for (const url of ['/shop', '/shop/cart', '/admin', '/login']) {
      const result = await navigate(url);
      expect(result.router.url).toBe('/');
      expect(result.fixture.nativeElement.querySelector('app-home')).toBeTruthy();
    }
  });

  it('renders the global not-found page for an unknown public route', async () => {
    const { fixture, router } = await navigate('/route-inconnue', (session) => session.setAnonymous());

    expect(router.url).toBe('/route-inconnue');
    expect(fixture.nativeElement.querySelector('app-not-found')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Page introuvable');
  });

  for (const scenario of [
    {
      name: 'anonymous',
      configure: (session: SessionState) => session.setAnonymous(),
      destination: '/',
      page: 'app-home h1',
    },
    {
      name: 'Shop user',
      configure: authenticated('USER', 'COMPANY'),
      destination: '/shop',
      page: 'app-catalog',
    },
    {
      name: 'Admin',
      configure: authenticated('ADMIN', 'INDIVIDUAL'),
      destination: '/admin',
      page: 'app-admin-home',
    },
  ]) {
    it(`returns from a public 404 to the ${scenario.name} home`, async () => {
      const { fixture, router } = await navigate('/route-inconnue', scenario.configure);
      const link = fixture.nativeElement.querySelector('app-not-found a') as HTMLAnchorElement;

      expect(router.url).toBe('/route-inconnue');
      expect(fixture.nativeElement.textContent).toContain('Page introuvable');
      expect(link.getAttribute('href')).toBe(scenario.destination);

      link.click();
      await fixture.whenStable();
      fixture.detectChanges();

      expect(router.url).toBe(scenario.destination);
      expect(fixture.nativeElement.querySelector(scenario.page)).toBeTruthy();
      if (scenario.destination === '/') {
        expect(fixture.nativeElement.querySelector('app-home h1')?.textContent)
          .toContain('Votre épicerie,');
      }
      expect(fixture.nativeElement.querySelector('app-login')).toBeNull();
    });
  }

  it('keeps nested unknown Shop and Admin routes behind their existing guards', async () => {
    let result = await navigate('/shop/inconnu', (session) => session.setAnonymous());
    expect(result.router.url).toBe('/login');

    result = await navigate('/admin/inconnu', (session) => session.setAnonymous());
    expect(result.router.url).toBe('/login');

    result = await navigate('/shop/inconnu', authenticated('USER', 'INDIVIDUAL'));
    expect(result.router.url).toBe('/shop/inconnu');
    expect(result.fixture.nativeElement.querySelector('app-not-found')).toBeTruthy();

    result = await navigate('/admin/inconnu', authenticated('ADMIN', 'INDIVIDUAL'));
    expect(result.router.url).toBe('/admin/inconnu');
    expect(result.fixture.nativeElement.querySelector('app-admin-layout app-not-found')).toBeTruthy();
  });

  it('keeps every wildcard last', () => {
    expect(routes.at(-1)?.path).toBe('**');
    expect(ADMIN_ROUTES[0].children?.at(-1)?.path).toBe('**');
    expect(SHOP_ROUTES.at(-1)?.path).toBe('**');
  });

  for (const scenario of [
    { route: '/shop', role: 'USER', customerType: 'INDIVIDUAL' },
    { route: '/admin', role: 'ADMIN', customerType: 'INDIVIDUAL' },
  ] as const) {
    it(`should keep ${scenario.route} protected after logout`, async () => {
      TestBed.resetTestingModule();
      const authApi = jasmine.createSpyObj<AuthApiService>('AuthApiService', ['me', 'logout']);
      authApi.logout.and.returnValue(of(undefined));
      await TestBed.configureTestingModule({
        imports: [App],
        providers: [
          provideHttpClient(),
          provideRouter(routes),
          provideFoodShopTransloco(),
          { provide: AuthApiService, useValue: authApi },
          { provide: ShopStatusApiService, useValue: openShopStatusApi() },
        ],
      }).compileComponents();
      const fixture = TestBed.createComponent(App);
      const router = TestBed.inject(Router);
      const session = TestBed.inject(SessionState);
      authenticated(scenario.role, scenario.customerType)(session);

      await router.navigateByUrl(scenario.route);
      fixture.detectChanges();
      if (scenario.route === '/shop') {
        const menu = fixture.debugElement.query(By.directive(ShopUserMenu))
          .componentInstance as ShopUserMenu;
        menu.logout(new MouseEvent('click'));
      } else {
        const logoutButton = [...fixture.nativeElement.querySelectorAll('button')].find(
          (button) => button.textContent?.toLocaleLowerCase('fr').includes('déconnecter'),
        ) as HTMLButtonElement | undefined;
        logoutButton?.click();
      }
      await fixture.whenStable();
      fixture.detectChanges();

      expect(authApi.logout).toHaveBeenCalledTimes(1);
      expect(session.status()).toBe('anonymous');
      expect(router.url).toBe('/login');

      await router.navigateByUrl(scenario.route);
      expect(router.url).toBe('/login');
    });
  }
});

async function navigate(
  url: string,
  configureSession?: (
    session: SessionState,
    context: ShopContextService,
    employeeCompaniesApi: jasmine.SpyObj<EmployeeCompaniesApiService>,
  ) => void,
): Promise<{
  fixture: ComponentFixture<App>;
  router: Router;
  context: ShopContextService;
  employeeCompaniesApi: jasmine.SpyObj<EmployeeCompaniesApiService>;
}> {
  TestBed.resetTestingModule();
  const employeeCompaniesApi = jasmine.createSpyObj<EmployeeCompaniesApiService>(
    'EmployeeCompaniesApiService',
    ['listEmployeeCompanies'],
  );
  employeeCompaniesApi.listEmployeeCompanies.and.returnValue(of([]));
  await TestBed.configureTestingModule({
    imports: [App],
    providers: [
      provideHttpClient(),
      provideRouter(routes),
      provideFoodShopTransloco(),
      { provide: EmployeeCompaniesApiService, useValue: employeeCompaniesApi },
      { provide: ShopStatusApiService, useValue: openShopStatusApi() },
    ],
  }).compileComponents();

  const fixture = TestBed.createComponent(App);
  const router = TestBed.inject(Router);
  const context = TestBed.inject(ShopContextService);
  configureSession?.(TestBed.inject(SessionState), context, employeeCompaniesApi);

  await router.navigateByUrl(url);
  fixture.detectChanges();
  await fixture.whenStable();
  fixture.detectChanges();

  return { fixture, router, context, employeeCompaniesApi };
}

function provideFoodShopTransloco() {
  return provideTransloco({
    config: foodshopTranslocoConfig(),
    loader: FoodShopTranslocoLoader,
  });
}

function openShopStatusApi(): Pick<ShopStatusApiService, 'getStatus'> {
  return { getStatus: () => of({ open: true, timezone: 'Europe/Zurich' }) };
}

function authenticated(
  role: AuthIdentity['role'],
  customerType: AuthIdentity['customerType'],
): (session: SessionState) => void {
  return (session) =>
    session.setAuthenticated({
      userId: '42',
      email: 'person@example.invalid',
      role,
      customerType,
    });
}
