import { OverlayContainer } from '@angular/cdk/overlay';
import { TestbedHarnessEnvironment } from '@angular/cdk/testing/testbed';
import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { MatMenuHarness } from '@angular/material/menu/testing';
import { provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../core/session/session-state';
import { AuthIdentity } from '../../../../core/auth/auth.models';
import { EmployeeCompany } from '../../data-access/employee-companies-api.models';
import { ShopContextService, ShopContextStatus } from '../shop-context';
import { ShopSessionCoordinator } from '../shop-session-coordinator';
import { ShopUserMenu } from './shop-user-menu';

@Component({ template: '' })
class DestinationStub {}

// Material harnesses and the shared OverlayContainer verify the rendered menu, keyboard focus and cleanup instead of inspecting private component state.
describe('ShopUserMenu', () => {
  let fixture: ComponentFixture<ShopUserMenu>;
  let session: SessionState;
  let contextStatus: ReturnType<typeof signal<ShopContextStatus>>;
  let selectedCompany: ReturnType<typeof signal<EmployeeCompany | null>>;
  let shopSession: jasmine.SpyObj<ShopSessionCoordinator>;
  let router: Router;
  let overlayContainer: OverlayContainer;

  beforeEach(async () => {
    contextStatus = signal<ShopContextStatus>('idle');
    selectedCompany = signal<EmployeeCompany | null>(null);
    shopSession = jasmine.createSpyObj<ShopSessionCoordinator>('ShopSessionCoordinator', [
      'logout',
    ]);
    shopSession.logout.and.returnValue(of(undefined));

    TestBed.configureTestingModule({
      imports: [ShopUserMenu],
      providers: [
        provideRouter([
          { path: 'login', component: DestinationStub },
          { path: 'shop/profile', component: DestinationStub },
          { path: 'shop/orders', component: DestinationStub },
        ]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
        {
          provide: ShopContextService,
          useValue: {
            status: contextStatus.asReadonly(),
            selectedCompany: selectedCompany.asReadonly(),
          },
        },
        { provide: ShopSessionCoordinator, useValue: shopSession },
      ],
    });
    await TestBed.inject(LocaleService).setLanguage('fr');
    session = TestBed.inject(SessionState);
    router = TestBed.inject(Router);
    overlayContainer = TestBed.inject(OverlayContainer);
  });

  afterEach(() => overlayContainer.ngOnDestroy());

  it('shows the Individual account, email and authorized actions only', async () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL', 'individual@example.invalid'));
    await createAndOpen();

    expect(trigger().textContent).toContain('Mon compte');
    expect(menuText()).toContain('Mon compte');
    expect(menuText()).toContain('individual@example.invalid');
    expect(menuText()).toContain('Mon profil');
    expect(menuText()).toContain('Mes commandes');
    expect(menuText()).toContain('Se déconnecter');
    expect(menuText()).not.toContain('Contact');
    expect(menuText()).not.toContain('Paramètres');
  });

  it('shows a Company main account without inventing a name or profile access', async () => {
    session.setAuthenticated(identity('USER', 'COMPANY', 'company@example.invalid'));
    await createAndOpen();

    expect(trigger().textContent).toContain('Compte société');
    expect(menuText()).toContain('Compte société');
    expect(menuText()).toContain('company@example.invalid');
    expect(menuText()).toContain('Mes commandes');
    expect(menuText()).not.toContain('Mon profil');
  });

  it('shows the active Employee Company and preserves its complete long name', async () => {
    const longName = 'ZOZAN PORTE MARKET ET DISTRIBUTION ALIMENTAIRE INTERNATIONALE';
    session.setAuthenticated(identity('EMPLOYEE', 'INDIVIDUAL', 'employee@example.invalid'));
    contextStatus.set('ready');
    selectedCompany.set({ companyId: '10', name: longName });
    await createAndOpen();

    expect(trigger().textContent).toContain(longName);
    expect(trigger().getAttribute('aria-label')).toContain(longName);
    expect(menuText()).toContain(longName);
    expect(menuText()).toContain('Employé');
    expect(menuText()).toContain('employee@example.invalid');
    expect(menuText()).toContain('Mes commandes');
    expect(menuText()).not.toContain('Mon profil');
  });

  for (const testCase of [
    { status: 'loading' as const, message: 'Chargement de l’entreprise…' },
    { status: 'error' as const, message: 'Entreprise indisponible' },
    { status: 'ready' as const, message: 'Sélectionnez une entreprise' },
  ]) {
    it(`shows the controlled Employee ${testCase.status} state without a stale Company`, async () => {
      session.setAuthenticated(identity('EMPLOYEE', 'INDIVIDUAL', 'employee@example.invalid'));
      selectedCompany.set({ companyId: '10', name: 'Ancienne entreprise' });
      contextStatus.set(testCase.status);
      if (testCase.status === 'ready') {
        selectedCompany.set(null);
      }
      await createAndOpen();

      expect(trigger().textContent).toContain('Compte employé');
      expect(menuText()).toContain(testCase.message);
      expect(menuText()).not.toContain('Ancienne entreprise');
    });
  }

  it('reacts to a change of selected Employee Company', async () => {
    session.setAuthenticated(identity('EMPLOYEE', 'INDIVIDUAL', 'employee@example.invalid'));
    contextStatus.set('ready');
    selectedCompany.set({ companyId: '10', name: 'Entreprise A' });
    const menu = await createAndOpen();
    expect(menuText()).toContain('Entreprise A');

    selectedCompany.set({ companyId: '20', name: 'Entreprise B' });
    fixture.detectChanges();
    expect(trigger().textContent).toContain('Entreprise B');
    expect(menuText()).toContain('Entreprise B');
    expect(menuText()).not.toContain('Entreprise A');
    expect(await menu.isOpen()).toBeTrue();
  });

  it('fails closed for an unexpected ADMIN identity', async () => {
    session.setAuthenticated(identity('ADMIN', 'INDIVIDUAL', 'admin@example.invalid'));
    await createAndOpen();

    expect(trigger().textContent).toContain('Compte');
    expect(menuText()).toContain('admin@example.invalid');
    expect(menuText()).toContain('Se déconnecter');
    expect(menuText()).not.toContain('Mon profil');
    expect(menuText()).not.toContain('Mes commandes');
  });

  it('uses the Material trigger ARIA contract and closes on an outside click', async () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL', 'individual@example.invalid'));
    fixture = TestBed.createComponent(ShopUserMenu);
    fixture.detectChanges();
    const menu = await menuHarness();

    expect(trigger().getAttribute('aria-haspopup')).toBe('menu');
    expect(trigger().getAttribute('aria-expanded')).toBe('false');
    expect(trigger().getAttribute('aria-label')).toBe('Ouvrir le menu du compte : Mon compte');
    await menu.open();
    expect(trigger().getAttribute('aria-expanded')).toBe('true');
    expect(trigger().getAttribute('aria-controls')).toBeTruthy();

    (document.querySelector('.cdk-overlay-backdrop') as HTMLElement).click();
    await fixture.whenStable();
    expect(await menu.isOpen()).toBeFalse();
  });

  it('supports keyboard focus movement, Escape focus restoration and Tab closing', async () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL', 'individual@example.invalid'));
    fixture = TestBed.createComponent(ShopUserMenu);
    fixture.detectChanges();
    const menu = await menuHarness();
    const accountTrigger = trigger();
    accountTrigger.focus();
    accountTrigger.dispatchEvent(keyboardEvent('Enter', 13));
    accountTrigger.click();
    await fixture.whenStable();

    const items = await menu.getItems();
    expect(await menu.isOpen()).toBeTrue();
    expect((document.activeElement?.textContent ?? '').trim()).toBe('Mon profil');
    document.activeElement?.dispatchEvent(keyboardEvent('ArrowDown', 40));
    expect((document.activeElement?.textContent ?? '').trim()).toBe('Mes commandes');
    document.activeElement?.dispatchEvent(keyboardEvent('Escape', 27));
    await fixture.whenStable();
    expect(await menu.isOpen()).toBeFalse();
    expect(document.activeElement).toBe(accountTrigger);

    accountTrigger.dispatchEvent(keyboardEvent(' ', 32));
    accountTrigger.click();
    await fixture.whenStable();
    expect(await menu.isOpen()).toBeTrue();
    await items[0].focus();
    document.activeElement?.dispatchEvent(keyboardEvent('Tab', 9));
    await fixture.whenStable();
    expect(await menu.isOpen()).toBeFalse();
  });

  it('navigates with real links, closes the menu and marks the active route', async () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL', 'individual@example.invalid'));
    const menu = await createAndOpen();
    await menu.clickItem({ text: 'Mon profil' });
    await fixture.whenStable();
    expect(router.url).toBe('/shop/profile');
    expect(await menu.isOpen()).toBeFalse();

    await menu.open();
    expect(menuElement().querySelector('a[href="/shop/profile"]')?.getAttribute('aria-current')).toBe(
      'page',
    );
    await menu.clickItem({ text: 'Mes commandes' });
    await fixture.whenStable();
    expect(router.url).toBe('/shop/orders');
    expect(await menu.isOpen()).toBeFalse();
  });

  it('blocks duplicate logout, exposes pending and navigates after success', async () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL', 'individual@example.invalid'));
    const response = new Subject<void>();
    shopSession.logout.and.returnValue(response);
    const menu = await createAndOpen();
    const logout = logoutButton();

    logout.click();
    logout.click();
    fixture.detectChanges();
    expect(shopSession.logout).toHaveBeenCalledTimes(1);
    expect(logoutButton().disabled).toBeTrue();
    expect(logoutButton().textContent).toContain('Déconnexion…');
    expect(await menu.isOpen()).toBeTrue();

    response.next();
    response.complete();
    await fixture.whenStable();
    expect(router.url).toBe('/login');
    expect(await menu.isOpen()).toBeFalse();
  });

  it('keeps the menu usable, hides technical detail and permits retry after logout failure', async () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL', 'individual@example.invalid'));
    shopSession.logout.and.returnValue(throwError(() => new Error('PRIVATE HTTP DETAIL')));
    const menu = await createAndOpen();
    logoutButton().click();
    fixture.detectChanges();

    expect(shopSession.logout).toHaveBeenCalledTimes(1);
    expect(await menu.isOpen()).toBeTrue();
    expect(logoutButton().disabled).toBeFalse();
    expect(menuText()).toContain('Impossible de vous déconnecter. Réessayez.');
    expect(menuText()).not.toContain('PRIVATE HTTP DETAIL');
    expect(menuElement().querySelector('[role="alert"]')).toBeTruthy();

    shopSession.logout.and.returnValue(new Subject<void>());
    logoutButton().click();
    fixture.detectChanges();
    expect(shopSession.logout).toHaveBeenCalledTimes(2);
    expect(menuText()).not.toContain('Impossible de vous déconnecter');
  });

  it('honors logoutDisabled without disabling the rest of the menu', async () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL', 'individual@example.invalid'));
    fixture = TestBed.createComponent(ShopUserMenu);
    fixture.componentRef.setInput('logoutDisabled', true);
    fixture.detectChanges();
    const menu = await menuHarness();
    await menu.open();

    expect(logoutButton().disabled).toBeTrue();
    logoutButton().click();
    expect(shopSession.logout).not.toHaveBeenCalled();
    const items = await menu.getItems({ text: 'Mes commandes' });
    expect(await items[0].isDisabled()).toBeFalse();
  });

  it('translates the account menu at runtime while preserving its destinations', async () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL', 'individual@example.invalid'));
    const menu = await createAndOpen();
    await TestBed.inject(LocaleService).setLanguage('it');
    fixture.detectChanges();

    expect(trigger().textContent).toContain('Il mio account');
    expect(menuText()).toContain('Il mio profilo');
    expect(menuText()).toContain('I miei ordini');
    expect(menuElement().querySelector('a[href="/shop/profile"]')).toBeTruthy();
    expect(menuElement().querySelector('a[href="/shop/orders"]')).toBeTruthy();
    expect(await menu.isOpen()).toBeTrue();
  });

  async function createAndOpen(): Promise<MatMenuHarness> {
    fixture = TestBed.createComponent(ShopUserMenu);
    fixture.detectChanges();
    const menu = await menuHarness();
    await menu.open();
    fixture.detectChanges();
    return menu;
  }

  async function menuHarness(): Promise<MatMenuHarness> {
    return TestbedHarnessEnvironment.loader(fixture).getHarness(MatMenuHarness);
  }

  function trigger(): HTMLButtonElement {
    return fixture.nativeElement.querySelector('.account-trigger') as HTMLButtonElement;
  }

  function menuElement(): HTMLElement {
    return overlayContainer.getContainerElement();
  }

  function menuText(): string {
    return menuElement().textContent ?? '';
  }

  function logoutButton(): HTMLButtonElement {
    return [...menuElement().querySelectorAll('button')].find((button) =>
      button.textContent?.includes('déconnecter') || button.textContent?.includes('Déconnexion'),
    ) as HTMLButtonElement;
  }
});

function identity(
  role: AuthIdentity['role'],
  customerType: AuthIdentity['customerType'],
  email: string,
): AuthIdentity {
  return { userId: '42', email, role, customerType };
}

function keyboardEvent(key: string, keyCode: number): KeyboardEvent {
  return new KeyboardEvent('keydown', { key, keyCode, bubbles: true });
}
