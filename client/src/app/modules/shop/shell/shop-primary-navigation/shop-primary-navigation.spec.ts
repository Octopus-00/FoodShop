import { OverlayContainer } from '@angular/cdk/overlay';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { MatMenuHarness } from '@angular/material/menu/testing';
import { TestbedHarnessEnvironment } from '@angular/cdk/testing/testbed';
import { provideRouter, Router } from '@angular/router';
import { signal } from '@angular/core';
import { of } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../core/session/session-state';
import { CartState } from '../../state/cart-state';
import { EmployeeCompany } from '../../data-access/employee-companies-api.models';
import { ShopContextService, ShopContextStatus } from '../shop-context';
import { ShopSessionCoordinator } from '../shop-session-coordinator';
import { ShopPrimaryNavigation } from './shop-primary-navigation';

// Material harnesses and the overlay container verify keyboard, focus and menu behavior in the same rendered layer users interact with.
describe('ShopPrimaryNavigation', () => {
  let fixture: ComponentFixture<ShopPrimaryNavigation>;
  let router: Router;
  let session: SessionState;
  let lineCount: ReturnType<typeof signal<number>>;
  let selectedCompanyId: ReturnType<typeof signal<string | null>>;
  let contextStatus: ReturnType<typeof signal<ShopContextStatus>>;
  let selectedCompany: ReturnType<typeof signal<EmployeeCompany | null>>;
  let shopSession: jasmine.SpyObj<ShopSessionCoordinator>;
  let overlayContainer: OverlayContainer;

  beforeEach(async () => {
    lineCount = signal(0);
    selectedCompanyId = signal<string | null>(null);
    contextStatus = signal<ShopContextStatus>('idle');
    selectedCompany = signal<EmployeeCompany | null>(null);
    shopSession = jasmine.createSpyObj<ShopSessionCoordinator>('ShopSessionCoordinator', [
      'logout',
    ]);
    shopSession.logout.and.returnValue(of(undefined));

    TestBed.configureTestingModule({
      imports: [ShopPrimaryNavigation],
      providers: [
        provideRouter([{ path: '**', component: ShopPrimaryNavigation }]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
        { provide: CartState, useValue: { lineCount: lineCount.asReadonly() } },
        {
          provide: ShopContextService,
          useValue: {
            selectedCompanyId: selectedCompanyId.asReadonly(),
            status: contextStatus.asReadonly(),
            selectedCompany: selectedCompany.asReadonly(),
          },
        },
        { provide: ShopSessionCoordinator, useValue: shopSession },
      ],
    });

    await TestBed.inject(LocaleService).setLanguage('fr');
    router = TestBed.inject(Router);
    session = TestBed.inject(SessionState);
    overlayContainer = TestBed.inject(OverlayContainer);
    session.setAuthenticated({
      userId: '42',
      email: 'individual@example.invalid',
      role: 'USER',
      customerType: 'INDIVIDUAL',
    });
    fixture = TestBed.createComponent(ShopPrimaryNavigation);
    fixture.detectChanges();
  });

  afterEach(() => overlayContainer.ngOnDestroy());

  it('renders one navigation landmark with the four mobile actions and local SVG icons', () => {
    const nav = element('nav.shop-primary-navigation');
    expect(nav.getAttribute('aria-label')).toBe('Navigation principale Shop');
    expect(actionLabels()).toEqual(['Catalogue', 'Commandes', 'Panier', 'Compte']);
    expect(nav.querySelectorAll('svg')).toHaveSize(4);
    expect(link('.mobile-only[href="/shop"]')).toBeTruthy();
    expect(link('.mobile-only[href="/shop/orders"]')).toBeTruthy();
    expect(link('.cart-action[href="/shop/cart"]')).toBeTruthy();
  });

  it('keeps only cart and the single user menu in the desktop action set', () => {
    expect(elementAll('.mobile-only')).toHaveSize(2);
    expect(elementAll('app-shop-user-menu')).toHaveSize(1);
    expect(element('.cart-action')).toBeTruthy();
  });

  for (const testCase of [
    { count: 0, label: 'Ouvrir le panier, aucune référence' },
    { count: 1, label: 'Ouvrir le panier, 1 référence' },
    { count: 3, label: 'Ouvrir le panier, 3 références' },
    { count: 12, label: 'Ouvrir le panier, 12 références' },
  ]) {
    it(`renders the cart badge and accessible name for ${testCase.count}`, () => {
      lineCount.set(testCase.count);
      fixture.detectChanges();
      const cart = element('.cart-action');
      expect(cart.getAttribute('aria-label')).toBe(testCase.label);
      expect(cart.querySelector('.cart-badge')?.textContent?.trim()).toBe(`${testCase.count}`);
      expect(cart.querySelector('.cart-visual')?.getAttribute('aria-hidden')).toBe('true');
    });
  }

  it('keeps the Employee cart visible and disabled until a Company is selected', () => {
    session.setAuthenticated({
      userId: '43',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'INDIVIDUAL',
    });
    fixture.detectChanges();

    let cart = element('.cart-action');
    expect(cart.tagName).toBe('SPAN');
    expect(cart.getAttribute('aria-disabled')).toBe('true');
    expect(cart.getAttribute('aria-label')).toContain('indisponible sans entreprise sélectionnée');
    expect(cart.querySelector('.cart-badge')?.textContent?.trim()).toBe('0');

    selectedCompanyId.set('9007199254740993');
    fixture.detectChanges();
    cart = element('.cart-action');
    expect(cart.tagName).toBe('A');
    expect(cart.getAttribute('href')).toBe('/shop/cart');
  });

  for (const testCase of [
    { url: '/shop', active: 'Catalogue' },
    { url: '/shop/cart', active: 'Panier' },
    { url: '/shop/orders', active: 'Commandes' },
    { url: '/shop/orders/42', active: 'Commandes' },
    { url: '/shop/orders/42/invoice', active: 'Commandes' },
    { url: '/shop/order-success/FS-2026-42', active: 'Commandes' },
    { url: '/shop/profile', active: 'Compte' },
  ]) {
    it(`marks only ${testCase.active} current on ${testCase.url}`, async () => {
      await router.navigateByUrl(testCase.url);
      fixture.detectChanges();
      const current = elementAll('[aria-current="page"]');
      expect(current).toHaveSize(1);
      expect(current[0].textContent).toContain(testCase.active);
    });
  }

  it('does not mark Catalogue current for another Shop route or query string noise', async () => {
    await router.navigateByUrl('/shop/cart?from=catalog#summary');
    fixture.detectChanges();
    expect(element('.mobile-only[href="/shop"]').getAttribute('aria-current')).toBeNull();
    expect(element('.cart-action').getAttribute('aria-current')).toBe('page');
  });

  it('uses one real ShopUserMenu, forwards logoutDisabled and restores focus after Escape', async () => {
    fixture.componentRef.setInput('logoutDisabled', true);
    fixture.detectChanges();
    expect(elementAll('app-shop-user-menu')).toHaveSize(1);
    const userMenu = fixture.debugElement.children[0].children.find((child) =>
      child.nativeElement.classList.contains('account-action'),
    )?.children[1];
    expect(userMenu?.componentInstance.logoutDisabled()).toBeTrue();

    const trigger = element('.account-trigger') as HTMLButtonElement;
    const menu = await TestbedHarnessEnvironment.loader(fixture).getHarness(MatMenuHarness);
    trigger.focus();
    trigger.click();
    await fixture.whenStable();
    expect(await menu.isOpen()).toBeTrue();
    document.activeElement?.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27, bubbles: true }),
    );
    await fixture.whenStable();
    expect(await menu.isOpen()).toBeFalse();
    expect(document.activeElement).toBe(trigger);
  });

  it('does not expose unrelated mobile actions', () => {
    const text = element('nav').textContent ?? '';
    expect(text).not.toContain('Contact');
    expect(text).not.toContain('Paramètres');
    expect(text).not.toContain('Profil');
    expect(text).not.toContain('Catégories');
  });

  it('reacts to the four supported languages without changing the Shop route', async () => {
    await router.navigateByUrl('/shop/cart');
    const locale = TestBed.inject(LocaleService);
    const expected = {
      fr: ['Catalogue', 'Commandes', 'Panier', 'Compte'],
      de: ['Katalog', 'Bestellungen', 'Warenkorb', 'Konto'],
      it: ['Catalogo', 'Ordini', 'Carrello', 'Account'],
      en: ['Catalog', 'Orders', 'Cart', 'Account'],
    } as const;

    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      expect(actionLabels()).withContext(language).toEqual(expected[language]);
      expect(router.url).withContext(language).toBe('/shop/cart');
    }
  });

  function actionLabels(): string[] {
    return [
      '.mobile-only[href="/shop"]',
      '.mobile-only[href="/shop/orders"]',
      '.cart-action .mobile-label',
      '.mobile-account-visual',
    ].map((selector) => element(selector).textContent?.trim() ?? '');
  }

  function link(selector: string): HTMLAnchorElement | null {
    return fixture.nativeElement.querySelector(selector) as HTMLAnchorElement | null;
  }

  function element(selector: string): HTMLElement {
    return fixture.nativeElement.querySelector(selector) as HTMLElement;
  }

  function elementAll(selector: string): HTMLElement[] {
    return [...fixture.nativeElement.querySelectorAll(selector)] as HTMLElement[];
  }
});
