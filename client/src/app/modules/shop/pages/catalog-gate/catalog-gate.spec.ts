import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { SessionState } from '../../../../core/session/session-state';
import { EmployeeCompaniesApiService } from '../../data-access/employee-companies-api.service';
import { EmployeeCompany } from '../../data-access/employee-companies-api.models';
import { EmployeeCompanyContext } from '../../shell/employee-company-context/employee-company-context';
import { CartSessionCoordinator } from '../../shell/cart-session-coordinator';
import { CatalogState } from '../../state/catalog-state';
import { CartState } from '../../state/cart-state';
import { ShopContextService } from '../../shell/shop-context';
import { ShopStatusService, ShopStatusState } from '../../shell/shop-status';
import { CatalogPage } from '../catalog/catalog';
import { CatalogGatePage } from './catalog-gate';

@Component({ selector: 'app-catalog', template: '<p data-testid="catalog">Catalogue</p>' })
class CatalogStub {}

@Component({ selector: 'app-employee-company-context', template: '<p>Company selector</p>' })
class EmployeeCompanyContextStub {}

describe('CatalogGatePage', () => {
  const status = signal<ShopStatusState>('closed');
  const selectedCompanyId = signal<string | null>(null);
  const context = { selectedCompanyId, initialize: jasmine.createSpy('initialize') };
  const shopStatus = { state: status, refresh: jasmine.createSpy('refresh') };
  const catalog = { setSessionContext: jasmine.createSpy('setSessionContext') };
  const authSession = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']);
  const cartSession = jasmine.createSpyObj<CartSessionCoordinator>('CartSessionCoordinator', ['detachUser']);

  beforeEach(async () => {
    status.set('closed');
    selectedCompanyId.set(null);
    context.initialize.calls.reset();
    shopStatus.refresh.calls.reset();
    catalog.setSessionContext.calls.reset();
    authSession.logout.calls.reset();
    authSession.logout.and.returnValue(of(undefined));
    cartSession.detachUser.calls.reset();
    await TestBed.configureTestingModule({
      imports: [CatalogGatePage],
      providers: [
        provideRouter([]),
        { provide: ShopContextService, useValue: context },
        { provide: ShopStatusService, useValue: shopStatus },
        { provide: CatalogState, useValue: catalog },
        { provide: AuthSessionCoordinator, useValue: authSession },
        { provide: CartSessionCoordinator, useValue: cartSession },
      ],
    })
      .overrideComponent(CatalogGatePage, {
        remove: { imports: [CatalogPage, EmployeeCompanyContext] },
        add: { imports: [CatalogStub, EmployeeCompanyContextStub] },
      })
      .compileComponents();
  });

  it('does not instantiate or render catalogue data while Company Shop is closed', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Le Shop Company est actuellement fermé.');
    expect(fixture.nativeElement.textContent).toContain("Vous pourrez consulter le catalogue pendant les horaires d'ouverture.");
    expect(fixture.nativeElement.querySelector('a[href="/shop/cart"]')).toBeTruthy();
    expect(buttonWithText(fixture.nativeElement, 'Se déconnecter')).toBeTruthy();
  });

  it('offers retry and logout while Company Shop status is unavailable', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    status.set('error');
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Réessayer').click();
    expect(shopStatus.refresh).toHaveBeenCalledTimes(1);
    expect(buttonWithText(fixture.nativeElement, 'Se déconnecter')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
  });

  it('renders the catalogue only after authoritative open status', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    status.set('open');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
    expect(fixture.nativeElement.textContent).not.toContain('Se déconnecter');
  });

  it('logs out once, detaches the cart and navigates to login', async () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const pending = new Subject<void>();
    authSession.logout.and.returnValue(pending);
    const router = TestBed.inject(Router);
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    const logout = buttonWithText(fixture.nativeElement, 'Se déconnecter');
    logout.click();
    logout.click();
    expect(authSession.logout).toHaveBeenCalledTimes(1);
    fixture.detectChanges();
    expect(buttonWithText(fixture.nativeElement, 'Déconnexion…').disabled).toBeTrue();
    pending.next();
    await fixture.whenStable();
    expect(cartSession.detachUser).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledOnceWith('/login');
  });

  it('keeps the session visible and permits retry after logout failure', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    authSession.logout.and.returnValue(throwError(() => new Error('offline')));
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Se déconnecter').click();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).toContain(
      'Impossible de vous déconnecter. Réessayez.',
    );
    buttonWithText(fixture.nativeElement, 'Se déconnecter').click();
    expect(authSession.logout).toHaveBeenCalledTimes(2);
  });

  it('initializes Employee context and forwards Company switches to catalogue state', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '2', email: 'e@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL' });
    status.set('context-required');
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(context.initialize).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    expect(buttonWithText(fixture.nativeElement, 'Se déconnecter')).toBeTruthy();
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
        { provide: EmployeeCompaniesApiService, useValue: employeeCompaniesApi },
        {
          provide: CartState,
          useValue: jasmine.createSpyObj<CartState>('CartState', ['attachUser', 'detachUser']),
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
        {
          provide: CartSessionCoordinator,
          useValue: jasmine.createSpyObj<CartSessionCoordinator>('CartSessionCoordinator', ['detachUser']),
        },
      ],
    })
      .overrideComponent(CatalogGatePage, {
        remove: { imports: [CatalogPage] },
        add: { imports: [CatalogStub] },
      })
      .compileComponents();
    context = TestBed.inject(ShopContextService);
  });

  it('keeps the latest Employee Companies response authoritative across the current double initialization', () => {
    const firstRequest = new Subject<readonly EmployeeCompany[]>();
    const secondRequest = new Subject<readonly EmployeeCompany[]>();
    employeeCompaniesApi.listEmployeeCompanies.and.returnValues(firstRequest, secondRequest);
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'INDIVIDUAL',
    });
    const fixture = TestBed.createComponent(CatalogGatePage);

    fixture.detectChanges();

    expect(employeeCompaniesApi.listEmployeeCompanies).toHaveBeenCalledTimes(2);

    const companyB: EmployeeCompany = { companyId: '20', name: 'Company B' };
    secondRequest.next([companyB]);
    expect(context.status()).toBe('ready');
    expect(context.companies()).toEqual([companyB]);
    expect(context.selectedCompanyId()).toBe('20');
    expect(context.selectedCompany()).toEqual(companyB);

    firstRequest.next([{ companyId: '10', name: 'Company A' }]);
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
