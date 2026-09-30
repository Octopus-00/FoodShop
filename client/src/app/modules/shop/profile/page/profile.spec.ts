import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { AuthIdentity } from '../../../../core/auth/auth.models';
import { LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../core/session/session-state';
import { CART_LOCAL_STORAGE } from '../../data-access/cart-storage';
import { EmployeeCompaniesApiService } from '../../data-access/employee-companies-api.service';
import { ShopContextService } from '../../shell/shop-context';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { ShopPrimaryNavigation } from '../../shell/shop-primary-navigation/shop-primary-navigation';
import { ShopSessionCoordinator } from '../../shell/shop-session-coordinator';
import { ShopUserMenu } from '../../shell/shop-user-menu/shop-user-menu';
import { CartState } from '../../state/cart-state';
import { CatalogProduct } from '../../models/catalog.models';
import { ProfileApiService } from '../data-access/profile-api.service';
import { IndividualProfile } from '../models/profile.models';
import { ProfilePage } from './profile';

// Session and Company-context effects establish the authorization projection before profile reads and mutations are asserted.
describe('ProfilePage', () => {
  let api: jasmine.SpyObj<ProfileApiService>;
  let authApi: jasmine.SpyObj<AuthApiService>;
  let employeeCompaniesApi: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let session: SessionState;
  let shopContext: ShopContextService;
  let cart: CartState;
  let storage: MemoryStorage;
  let router: Router;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ProfileApiService>('ProfileApiService', ['getProfile']);
    authApi = jasmine.createSpyObj<AuthApiService>('AuthApiService', ['logout']);
    employeeCompaniesApi = jasmine.createSpyObj<EmployeeCompaniesApiService>(
      'EmployeeCompaniesApiService',
      ['listEmployeeCompanies'],
    );
    storage = new MemoryStorage();
    await TestBed.configureTestingModule({
      imports: [ProfilePage],
      providers: [
        provideRouter([{ path: '**', component: RouteStub }]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: ProfileApiService, useValue: api },
        { provide: AuthApiService, useValue: authApi },
        { provide: EmployeeCompaniesApiService, useValue: employeeCompaniesApi },
        { provide: CART_LOCAL_STORAGE, useValue: storage },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    TestBed.inject(ShopSessionCoordinator);
    session = TestBed.inject(SessionState);
    shopContext = TestBed.inject(ShopContextService);
    cart = TestBed.inject(CartState);
    router = TestBed.inject(Router);
  });

  it('shows an accessible loading state then the read-only semantic profile', () => {
    const response = new Subject<IndividualProfile>();
    api.getProfile.and.returnValue(response);
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="status"]')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Chargement de votre profil');

    response.next(profile());
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('h1').textContent).toContain('Mon profil');
    expect(fixture.nativeElement.querySelectorAll('h2').length).toBe(3);
    expect(fixture.nativeElement.querySelectorAll('dl').length).toBe(3);
    expect(fixture.nativeElement.textContent).toContain('Ada@Example.invalid');
    expect(fixture.nativeElement.textContent).toContain('C-42');
    expect(fixture.nativeElement.querySelector('form')).toBeNull();
    expect(fixture.nativeElement.querySelector('input')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('Modifier');
    expect(fixture.nativeElement.textContent).not.toContain('Enregistrer');
  });

  it('presents nullable and incomplete legacy values without fake data', () => {
    api.getProfile.and.returnValue(
      of({ ...profile(), customerNumber: null, phone: null, postalCode: null, country: null }),
    );
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('Informations client');
    expect(fixture.nativeElement.textContent.match(/Non renseigné/g)?.length).toBe(3);
    expect(fixture.nativeElement.textContent).not.toContain('undefined');
    expect(fixture.nativeElement.textContent).not.toContain('[object Object]');
  });

  it('switches FR, DE, IT and EN without refetching, saving or changing profile values', async () => {
    const current = { ...profile(), phone: null };
    api.getProfile.and.returnValue(of(current));
    await router.navigateByUrl('/shop/profile');
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();
    const locale = TestBed.inject(LocaleService);
    const expected = [
      ['fr', 'Mon profil', 'Informations personnelles', 'Prénom', 'Non renseigné'],
      ['de', 'Mein Profil', 'Persönliche Angaben', 'Vorname', 'Nicht angegeben'],
      ['it', 'Il mio profilo', 'Dati personali', 'Nome', 'Non indicato'],
      ['en', 'My profile', 'Personal information', 'First name', 'Not provided'],
    ] as const;

    for (const [language, title, section, firstName, missing] of expected) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent;
      expect(text).withContext(language).toContain(title);
      expect(text).withContext(language).toContain(section);
      expect(text).withContext(language).toContain(firstName);
      expect(text).withContext(language).toContain(missing);
      expect(text).withContext(language).toContain('Ada');
      expect(text).withContext(language).toContain('Lovelace');
      expect(text).withContext(language).toContain('Ada@Example.invalid');
      expect(text).withContext(language).toContain('Rue 1');
      expect(text).withContext(language).toContain('Lausanne');
      expect(text).withContext(language).toContain('C-42');
      expect(fixture.nativeElement.querySelector('form')).toBeNull();
      expect(fixture.nativeElement.querySelector('input')).toBeNull();
    }
    expect(api.getProfile).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.profile()).toEqual(current);
    expect(router.url).toBe('/shop/profile');
  });

  it('localizes loading, errors and retry actions in all four languages', async () => {
    const locale = TestBed.inject(LocaleService);
    const expected = [
      ['fr', 'Chargement de votre profil', 'Impossible de charger votre profil.', 'Réessayer'],
      ['de', 'Ihr Profil wird geladen', 'Ihr Profil konnte nicht geladen werden.', 'Erneut versuchen'],
      ['it', 'Caricamento del profilo', 'Impossibile caricare il profilo.', 'Riprova'],
      ['en', 'Loading your profile', 'Unable to load your profile.', 'Try again'],
    ] as const;

    for (const [language, loading, error, retry] of expected) {
      await locale.setLanguage(language);
      const pending = new Subject<IndividualProfile>();
      api.getProfile.and.returnValue(pending);
      let fixture = TestBed.createComponent(ProfilePage);
      fixture.detectChanges();
      expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent)
        .withContext(`${language}:loading`).toContain(loading);
      fixture.destroy();

      api.getProfile.and.returnValue(throwError(() => new Error('PRIVATE_DETAIL')));
      fixture = TestBed.createComponent(ProfilePage);
      fixture.detectChanges();
      const alert = fixture.nativeElement.querySelector('[role="alert"]') as HTMLElement;
      expect(alert.textContent).withContext(`${language}:error`).toContain(error);
      expect(alert.textContent).withContext(`${language}:retry`).toContain(retry);
      expect(alert.textContent).not.toContain('PRIVATE_DETAIL');
      fixture.destroy();
    }
  });

  it('shows a controlled error and retries', () => {
    api.getProfile.and.returnValues(throwError(() => new Error('PRIVATE')), of(profile()));
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();
    const alert = fixture.nativeElement.querySelector('[role="alert"]');
    expect(alert.textContent).toContain('Impossible de charger votre profil.');
    expect(alert.textContent).not.toContain('PRIVATE');
    (alert.querySelector('button') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(api.getProfile).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Ada');
  });

  it('renders the common Shop shell with Account active and no Catalog-only controls', async () => {
    api.getProfile.and.returnValue(of(profile()));
    await router.navigateByUrl('/shop/profile');
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();

    expect(fixture.debugElement.queryAll(By.directive(ShopHeader))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopPrimaryNavigation))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopUserMenu))).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('.profile-toolbar')).toBeNull();
    expect(fixture.nativeElement.querySelector('.search-field')).toBeNull();
    expect(fixture.nativeElement.querySelector('.mobile-categories-button')).toBeNull();
    expect(fixture.nativeElement.querySelector('.account-action')?.getAttribute('aria-current')).toBe(
      'page',
    );
  });

  it('logs out, detaches the in-memory cart, preserves its persisted value and navigates to login', async () => {
    api.getProfile.and.returnValue(of(profile()));
    const identity = individualIdentity('42');
    session.setAuthenticated(identity);
    TestBed.flushEffects();
    cart.setQuantity(cartProduct('7'), '3');
    const logoutResponse = new Subject<void>();
    authApi.logout.and.returnValue(logoutResponse);
    const reset = spyOn(shopContext, 'reset').and.callThrough();
    const detachUser = spyOn(cart, 'detachUser').and.callThrough();
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();

    const menu = fixture.debugElement.query(By.directive(ShopUserMenu)).componentInstance as ShopUserMenu;
    menu.logout(new MouseEvent('click'));
    fixture.detectChanges();
    menu.logout(new MouseEvent('click'));

    expect(authApi.logout).toHaveBeenCalledTimes(1);
    expect(menu.logoutPending()).toBeTrue();

    logoutResponse.next();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(session.status()).toBe('anonymous');
    expect(session.identity()).toBeNull();
    expect(reset).toHaveBeenCalledOnceWith();
    expect(detachUser).toHaveBeenCalledTimes(1);
    expect(cart.isEmpty()).toBeTrue();
    expect(cart.activeCompanyId()).toBeNull();
    expect(storage.getItem('foodshop_cart:v1:42')).not.toBeNull();
    expect(navigate).toHaveBeenCalledOnceWith('/login');

    session.setAuthenticated(identity);
    TestBed.flushEffects();
    expect(cart.lineFor('7')?.quantity).toBe('3');
  });

  it('keeps the authenticated session and attached cart when logout fails', () => {
    api.getProfile.and.returnValue(of(profile()));
    const identity = individualIdentity('42');
    session.setAuthenticated(identity);
    TestBed.flushEffects();
    cart.setQuantity(cartProduct('7'), '3');
    authApi.logout.and.returnValue(throwError(() => new Error('SENSITIVE_DETAIL')));
    const reset = spyOn(shopContext, 'reset').and.callThrough();
    const detachUser = spyOn(cart, 'detachUser').and.callThrough();
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();

    const menu = fixture.debugElement.query(By.directive(ShopUserMenu)).componentInstance as ShopUserMenu;
    menu.logout(new MouseEvent('click'));
    fixture.detectChanges();

    expect(authApi.logout).toHaveBeenCalledTimes(1);
    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(identity);
    expect(reset).not.toHaveBeenCalled();
    expect(detachUser).not.toHaveBeenCalled();
    expect(cart.lineFor('7')?.quantity).toBe('3');
    expect(storage.getItem('foodshop_cart:v1:42')).not.toBeNull();
    expect(navigate).not.toHaveBeenCalled();
    expect(menu.logoutPending()).toBeFalse();
    expect(menu.logoutError()).toBe('shop.shell.accountMenu.logoutError');
    expect(menu.logoutError()).not.toContain('SENSITIVE_DETAIL');
  });

  it('keeps the profile structure within common mobile and desktop widths', () => {
    api.getProfile.and.returnValue(of(profile()));
    const originalWidth = window.innerWidth;
    const originalHeight = window.innerHeight;
    for (const width of [320, 390, 512, 513, 768]) {
      window.resizeTo(width, 800);
      const fixture = TestBed.createComponent(ProfilePage);
      fixture.detectChanges();
      const shell = fixture.nativeElement.querySelector('.profile-shell') as HTMLElement;
      expect(shell.scrollWidth).toBeLessThanOrEqual(window.innerWidth);
      fixture.destroy();
    }
    window.resizeTo(originalWidth, originalHeight);
  });
});

@Component({ template: '' })
class RouteStub {}

function profile(): IndividualProfile {
  return {
    customerNumber: 'C-42',
    firstName: 'Ada',
    lastName: 'Lovelace',
    email: 'Ada@Example.invalid',
    phone: '+41 00 000 00 00',
    address: 'Rue 1',
    postalCode: '1000',
    locality: 'Lausanne',
    country: 'CH',
  };
}

function individualIdentity(userId: string): AuthIdentity {
  return {
    userId,
    email: 'client@example.invalid',
    role: 'USER',
    customerType: 'INDIVIDUAL',
  };
}

function cartProduct(id: string): CatalogProduct {
  return {
    id,
    reference: `REF-${id}`,
    name: `Produit ${id}`,
    detail: null,
    categoryId: '10',
    subcategoryId: '11',
    price: {
      normalNetCents: 500,
      effectiveNetCents: 450,
      normalGrossCents: 540,
      effectiveGrossCents: 486,
      vatRate: '8.10',
      isPromotional: true,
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

class MemoryStorage implements Storage {
  private readonly values = new Map<string, string>();
  get length(): number { return this.values.size; }
  clear(): void { this.values.clear(); }
  getItem(key: string): string | null { return this.values.get(key) ?? null; }
  key(index: number): string | null { return [...this.values.keys()][index] ?? null; }
  removeItem(key: string): void { this.values.delete(key); }
  setItem(key: string, value: string): void { this.values.set(key, value); }
}
