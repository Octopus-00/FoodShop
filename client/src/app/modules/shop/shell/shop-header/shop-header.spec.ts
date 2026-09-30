import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { provideTransloco } from '@jsverse/transloco';

import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../core/session/session-state';
import { EmployeeCompany } from '../../data-access/employee-companies-api.models';
import { CartState } from '../../state/cart-state';
import { ShopContextService, ShopContextStatus } from '../shop-context';
import { ShopPrimaryNavigation } from '../shop-primary-navigation/shop-primary-navigation';
import { ShopSessionCoordinator } from '../shop-session-coordinator';
import { ShopHeader } from './shop-header';

@Component({ template: '' })
class DestinationStub {}

describe('ShopHeader', () => {
  let fixture: ComponentFixture<ShopHeader>;
  let lineCount: ReturnType<typeof signal<number>>;
  let selectedCompanyId: ReturnType<typeof signal<string | null>>;
  let contextStatus: ReturnType<typeof signal<ShopContextStatus>>;
  let selectedCompany: ReturnType<typeof signal<EmployeeCompany | null>>;
  let session: SessionState;

  beforeEach(async () => {
    lineCount = signal(0);
    selectedCompanyId = signal<string | null>(null);
    contextStatus = signal<ShopContextStatus>('ready');
    selectedCompany = signal<EmployeeCompany | null>(null);
    await TestBed.configureTestingModule({
      imports: [ShopHeader],
      providers: [
        provideRouter([
          { path: 'shop', component: DestinationStub },
          { path: 'shop/cart', component: DestinationStub },
        ]),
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
        {
          provide: ShopSessionCoordinator,
          useValue: jasmine.createSpyObj<ShopSessionCoordinator>('ShopSessionCoordinator', [
            'logout',
          ]),
        },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    session = TestBed.inject(SessionState);
    session.setAuthenticated({
      userId: '42',
      email: 'user@example.invalid',
      role: 'USER',
      customerType: 'INDIVIDUAL',
    });
    fixture = TestBed.createComponent(ShopHeader);
    fixture.detectChanges();
  });

  it('renders the FoodShop Catalogue link and marks only the exact catalogue route current', async () => {
    const link = fixture.nativeElement.querySelector('.catalog-link') as HTMLAnchorElement;
    expect(link.textContent).toContain('FoodShop');
    expect(link.textContent).toContain('Catalogue');
    expect(link.getAttribute('href')).toBe('/shop');
    expect(link.getAttribute('aria-label')).toBe('FoodShop, Catalogue');

    await TestBed.inject(Router).navigateByUrl('/shop');
    fixture.detectChanges();
    expect(link.getAttribute('aria-current')).toBe('page');
  });

  for (const testCase of [
    { count: 0, label: 'Ouvrir le panier, aucune référence' },
    { count: 1, label: 'Ouvrir le panier, 1 référence' },
    { count: 3, label: 'Ouvrir le panier, 3 références' },
    { count: 12, label: 'Ouvrir le panier, 12 références' },
  ]) {
    it(`renders the cart icon, badge and accessible name for ${testCase.count} reference(s)`, () => {
      lineCount.set(testCase.count);
      fixture.detectChanges();
      const cart = fixture.nativeElement.querySelector('.cart-action') as HTMLAnchorElement;
      expect(cart.querySelector('svg.cart-icon')).toBeTruthy();
      expect(cart.querySelector('.cart-badge')?.textContent?.trim()).toBe(`${testCase.count}`);
      expect(cart.querySelector('.cart-visual')?.getAttribute('aria-hidden')).toBe('true');
      expect(cart.textContent).not.toContain('Panier ·');
      expect(cart.getAttribute('href')).toBe('/shop/cart');
      expect(cart.getAttribute('aria-label')).toBe(testCase.label);
    });
  }

  it('renders one primary navigation and one user menu and forwards logoutDisabled', () => {
    fixture.componentRef.setInput('logoutDisabled', true);
    fixture.detectChanges();
    const navigation = fixture.debugElement.query(By.directive(ShopPrimaryNavigation));
    expect(navigation).toBeTruthy();
    expect(navigation.componentInstance.logoutDisabled()).toBeTrue();
    expect(fixture.nativeElement.querySelectorAll('app-shop-primary-navigation')).toHaveSize(1);
    expect(fixture.nativeElement.querySelectorAll('app-shop-user-menu')).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('.shop-navigation')).toBeNull();
  });

  it('does not offer an invalid cart navigation to an Employee without a Company', () => {
    session.setAuthenticated({
      userId: '43',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'INDIVIDUAL',
    });
    fixture.detectChanges();
    let cart = fixture.nativeElement.querySelector('.cart-action') as HTMLElement;
    expect(cart.tagName).toBe('SPAN');
    expect(cart.getAttribute('aria-disabled')).toBe('true');
    expect(cart.getAttribute('aria-label')).toContain('indisponible sans entreprise sélectionnée');
    expect(cart.querySelector('svg.cart-icon')).toBeTruthy();
    expect(cart.querySelector('.cart-badge')?.textContent?.trim()).toBe('0');

    selectedCompanyId.set('9007199254740993');
    fixture.detectChanges();
    cart = fixture.nativeElement.querySelector('.cart-action') as HTMLElement;
    expect(cart.tagName).toBe('A');
    expect(cart.getAttribute('href')).toBe('/shop/cart');
  });

  it('keeps a visible keyboard focus target on the cart link', () => {
    const cart = fixture.nativeElement.querySelector('.cart-action') as HTMLAnchorElement;
    cart.focus();
    expect(document.activeElement).toBe(cart);
  });

  it('keeps the compact header landmarks available to responsive layouts', () => {
    expect(fixture.nativeElement.querySelector('header.shop-header')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-shop-primary-navigation')).toBeTruthy();
    expect(
      fixture.nativeElement.querySelector('nav[aria-label="Navigation principale Shop"]'),
    ).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.catalog-link')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.cart-action')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-shop-user-menu')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-language-switcher')).toBeTruthy();
  });

  it('updates the common Shop labels without changing the current private route', async () => {
    await TestBed.inject(Router).navigateByUrl('/shop/cart');
    await TestBed.inject(LocaleService).setLanguage('de');
    fixture.detectChanges();

    expect(TestBed.inject(Router).url).toBe('/shop/cart');
    expect(fixture.nativeElement.querySelector('.catalog-link').textContent).toContain('Katalog');
    expect(fixture.nativeElement.textContent).toContain('Warenkorb');
    expect(fixture.nativeElement.textContent).toContain('Konto');
  });
});
