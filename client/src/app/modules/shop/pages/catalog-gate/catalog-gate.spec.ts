import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { Router, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../core/session/session-state';
import { EmployeeCompaniesApiService } from '../../data-access/employee-companies-api.service';
import { EmployeeCompany } from '../../data-access/employee-companies-api.models';
import { EmployeeCompanyContext } from '../../shell/employee-company-context/employee-company-context';
import { CatalogState } from '../../state/catalog-state';
import { CartState } from '../../state/cart-state';
import { ShopContextService } from '../../shell/shop-context';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { ShopPrimaryNavigation } from '../../shell/shop-primary-navigation/shop-primary-navigation';
import { ShopStatusService, ShopStatusState } from '../../shell/shop-status';
import { ShopUserMenu } from '../../shell/shop-user-menu/shop-user-menu';
import { CatalogPage } from '../catalog/catalog';
import { CatalogGatePage } from './catalog-gate';

@Component({
  selector: 'app-catalog',
  imports: [ShopHeader],
  template: '<app-shop-header /><ng-content /><p data-testid="catalog">Catalogue</p>',
})
class CatalogStub {}

@Component({ selector: 'app-employee-company-context', template: '<p>Company selector</p>' })
class EmployeeCompanyContextStub {}

// Session and Company-context doubles prove that the gate waits, redirects or loads the correct catalogue audience before rendering.
describe('CatalogGatePage', () => {
  const status = signal<ShopStatusState>('closed');
  const selectedCompanyId = signal<string | null>(null);
  const selectedCompany = signal<EmployeeCompany | null>(null);
  const contextStatus = signal<'idle' | 'loading' | 'ready' | 'error'>('ready');
  const context = {
    selectedCompanyId,
    selectedCompany,
    status: contextStatus,
    initialize: jasmine.createSpy('initialize'),
    reset: jasmine.createSpy('reset'),
  };
  const cart = {
    lineCount: signal(0),
    attachUser: jasmine.createSpy('attachUser'),
    detachUser: jasmine.createSpy('detachUser'),
  };
  const shopStatus = { state: status, refresh: jasmine.createSpy('refresh') };
  const catalog = { setSessionContext: jasmine.createSpy('setSessionContext') };
  const authSession = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']);

  beforeEach(async () => {
    status.set('closed');
    selectedCompanyId.set(null);
    selectedCompany.set(null);
    contextStatus.set('ready');
    context.initialize.calls.reset();
    context.reset.calls.reset();
    shopStatus.refresh.calls.reset();
    catalog.setSessionContext.calls.reset();
    authSession.logout.calls.reset();
    authSession.logout.and.returnValue(of(undefined));
    await TestBed.configureTestingModule({
      imports: [CatalogGatePage],
      providers: [
        provideRouter([]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: ShopContextService, useValue: context },
        { provide: ShopStatusService, useValue: shopStatus },
        { provide: CatalogState, useValue: catalog },
        { provide: CartState, useValue: cart },
        { provide: AuthSessionCoordinator, useValue: authSession },
      ],
    })
      .overrideComponent(CatalogGatePage, {
        remove: { imports: [CatalogPage, EmployeeCompanyContext] },
        add: { imports: [CatalogStub, EmployeeCompanyContextStub] },
      })
      .compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
  });

  it('does not instantiate or render catalogue data while Company Shop is closed', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Le Shop Company est actuellement fermé.');
    expect(fixture.nativeElement.textContent).toContain('Vous pourrez consulter le catalogue pendant les horaires d’ouverture.');
    expect(fixture.nativeElement.querySelector('a[href="/shop/cart"]')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-shop-header')).toBeTruthy();
    expect(fixture.nativeElement.querySelectorAll('app-shop-primary-navigation')).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('app-shop-user-menu')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.gate-sticky')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.catalog-gate-shell')).toBeTruthy();
    expect(fixture.debugElement.query(By.directive(ShopPrimaryNavigation))).toBeTruthy();
  });

  it('offers retry and logout while Company Shop status is unavailable', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    status.set('error');
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Réessayer').click();
    expect(shopStatus.refresh).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelector('app-shop-user-menu')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
  });

  it('localizes every gate state at runtime in FR, DE, IT and EN', async () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const fixture = TestBed.createComponent(CatalogGatePage);
    const locale = TestBed.inject(LocaleService);
    const expected = {
      fr: {
        loading: ['Vérification des horaires du Shop'],
        closed: ['Le Shop Company est actuellement fermé.', "Vous pourrez consulter le catalogue pendant les horaires d’ouverture.", 'Voir mon panier', 'Actualiser'],
        'context-required': ['Choisissez une entreprise', 'Sélectionnez une entreprise pour consulter son Shop.'],
        error: ['Shop indisponible', 'Impossible de vérifier les horaires du Shop.', 'Réessayer'],
      },
      de: {
        loading: ['Shop-Öffnungszeiten werden geprüft'],
        closed: ['Der Company Shop ist derzeit geschlossen.', 'Sie können den Katalog während der Öffnungszeiten aufrufen.', 'Mein Warenkorb', 'Aktualisieren'],
        'context-required': ['Unternehmen auswählen', 'Wählen Sie ein Unternehmen aus, um dessen Shop aufzurufen.'],
        error: ['Shop nicht verfügbar', 'Die Shop-Öffnungszeiten konnten nicht geprüft werden.', 'Erneut versuchen'],
      },
      it: {
        loading: ['Verifica degli orari dello Shop'],
        closed: ['Il Company Shop è attualmente chiuso.', 'Potrete consultare il catalogo durante gli orari di apertura.', 'Visualizza il carrello', 'Aggiorna'],
        'context-required': ['Selezionate un’azienda', 'Selezionate un’azienda per consultare il suo Shop.'],
        error: ['Shop non disponibile', 'Impossibile verificare gli orari dello Shop.', 'Riprova'],
      },
      en: {
        loading: ['Checking Shop opening hours'],
        closed: ['The Company Shop is currently closed.', 'You can browse the catalog during opening hours.', 'View my cart', 'Refresh'],
        'context-required': ['Choose a company', 'Select a company to browse its Shop.'],
        error: ['Shop unavailable', 'Unable to check Shop opening hours.', 'Try again'],
      },
    } as const;

    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      await locale.setLanguage(language);
      for (const gateState of ['loading', 'closed', 'context-required', 'error'] as const) {
        status.set(gateState);
        fixture.detectChanges();
        const text = fixture.nativeElement.textContent as string;
        for (const value of expected[language][gateState]) {
          expect(text).withContext(`${language}:${gateState}`).toContain(value);
        }
      }
    }
  });

  it('renders the catalogue only after authoritative open status', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    status.set('open');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
    expect(fixture.nativeElement.querySelectorAll('app-shop-header').length).toBe(1);
    expect(fixture.nativeElement.querySelector('.gate-sticky')).toBeNull();
  });

  it('logs out once, resets the Shop context and navigates to login', async () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const pending = new Subject<void>();
    authSession.logout.and.returnValue(pending);
    const router = TestBed.inject(Router);
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    const menu = fixture.debugElement.query(By.directive(ShopUserMenu))
      .componentInstance as ShopUserMenu;
    menu.logout(new MouseEvent('click'));
    menu.logout(new MouseEvent('click'));
    expect(authSession.logout).toHaveBeenCalledTimes(1);
    expect(menu.logoutPending()).toBeTrue();
    pending.next();
    await fixture.whenStable();
    expect(context.reset).toHaveBeenCalledOnceWith();
    expect(navigate).toHaveBeenCalledOnceWith('/login');
  });

  it('keeps the session visible and permits retry after logout failure', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    authSession.logout.and.returnValue(throwError(() => new Error('offline')));
    const router = TestBed.inject(Router);
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    const menu = fixture.debugElement.query(By.directive(ShopUserMenu))
      .componentInstance as ShopUserMenu;
    menu.logout(new MouseEvent('click'));
    fixture.detectChanges();
    expect(menu.logoutError()).toBe('shop.shell.accountMenu.logoutError');
    expect(context.reset).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    expect(menu.logoutPending()).toBeFalse();
    menu.logout(new MouseEvent('click'));
    expect(authSession.logout).toHaveBeenCalledTimes(2);
  });

  it('leaves Employee context initialization to its child and forwards Company switches', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '2', email: 'e@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL' });
    status.set('context-required');
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(context.initialize).not.toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-shop-user-menu')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.cart-action').getAttribute('aria-disabled')).toBe(
      'true',
    );
    selectedCompanyId.set('9007199254740993');
    fixture.detectChanges();
    expect(catalog.setSessionContext).toHaveBeenCalledWith(
      '2\u0000EMPLOYEE\u0000INDIVIDUAL',
      '9007199254740993',
    );
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
    selectedCompanyId.set('9223372036854775807');
    fixture.detectChanges();
    expect(catalog.setSessionContext).toHaveBeenCalledWith(
      '2\u0000EMPLOYEE\u0000INDIVIDUAL',
      '9223372036854775807',
    );
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
  });

  it('lets Individual enter without Company status', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '3', email: 'i@example.invalid', role: 'USER', customerType: 'INDIVIDUAL' });
    status.set('idle');
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(catalog.setSessionContext).toHaveBeenCalledWith(
      '3\u0000USER\u0000INDIVIDUAL',
      null,
    );
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
  });
});

describe('CatalogGatePage Employee context composition', () => {
  let employeeCompaniesApi: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let context: ShopContextService;

  beforeEach(async () => {
    employeeCompaniesApi = jasmine.createSpyObj<EmployeeCompaniesApiService>(
      'EmployeeCompaniesApiService',
      ['listEmployeeCompanies'],
    );
    await TestBed.configureTestingModule({
      imports: [CatalogGatePage],
      providers: [
        provideRouter([]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: EmployeeCompaniesApiService, useValue: employeeCompaniesApi },
        {
          provide: CartState,
          useValue: {
            lineCount: signal(0),
            attachUser: jasmine.createSpy('attachUser'),
            detachUser: jasmine.createSpy('detachUser'),
          },
        },
        {
          provide: ShopStatusService,
          useValue: { state: signal<ShopStatusState>('context-required'), refresh: jasmine.createSpy('refresh') },
        },
        {
          provide: CatalogState,
          useValue: { setSessionContext: jasmine.createSpy('setSessionContext') },
        },
        {
          provide: AuthSessionCoordinator,
          useValue: jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']),
        },
      ],
    })
      .overrideComponent(CatalogGatePage, {
        remove: { imports: [CatalogPage] },
        add: { imports: [CatalogStub] },
      })
      .compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    context = TestBed.inject(ShopContextService);
  });

  it('initializes Employee Companies once through the real company context', () => {
    const request = new Subject<readonly EmployeeCompany[]>();
    employeeCompaniesApi.listEmployeeCompanies.and.returnValue(request);
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'INDIVIDUAL',
    });
    const fixture = TestBed.createComponent(CatalogGatePage);

    fixture.detectChanges();

    expect(employeeCompaniesApi.listEmployeeCompanies).toHaveBeenCalledTimes(1);

    const companyB: EmployeeCompany = { companyId: '20', name: 'Company B' };
    request.next([companyB]);
    expect(context.status()).toBe('ready');
    expect(context.companies()).toEqual([companyB]);
    expect(context.selectedCompanyId()).toBe('20');
    expect(context.selectedCompany()).toEqual(companyB);
  });
});

function buttonWithText(root: HTMLElement, text: string): HTMLButtonElement {
  const button = [...root.querySelectorAll('button')].find((candidate) =>
    candidate.textContent?.includes(text),
  );
  if (!(button instanceof HTMLButtonElement)) {
    throw new Error(`Button not found: ${text}`);
  }
  return button;
}
