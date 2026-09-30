import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { of } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../core/session/session-state';
import { CartState } from '../../state/cart-state';
import { ShopContextService } from '../../shell/shop-context';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { ShopPrimaryNavigation } from '../../shell/shop-primary-navigation/shop-primary-navigation';
import { ShopSessionCoordinator } from '../../shell/shop-session-coordinator';
import { ShopUserMenu } from '../../shell/shop-user-menu/shop-user-menu';
import { OrderSuccessPage } from './order-success';

@Component({ template: '' })
class RouteStub {}

describe('OrderSuccessPage', () => {
  afterEach(() => window.history.replaceState({}, ''));

  it('keeps the order number in the route so confirmation survives a refresh', async () => {
    window.history.replaceState(
      {
        confirmedOrderNumber: 'FS-20260907-ABC',
        confirmedOrderId: '9223372036854775807',
        totalTtcCents: '9223372036854775807',
      },
      '',
    );
    await TestBed.configureTestingModule({
      imports: [OrderSuccessPage],
      providers: [
        provideRouter([{ path: '**', component: RouteStub }]),
        ...shopShellProviders(),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { paramMap: convertToParamMap({ orderNumber: 'FS-20260907-ABC' }) },
          },
        },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42', email: 'client@example.invalid', role: 'USER', customerType: 'INDIVIDUAL',
    });

    await TestBed.inject(Router).navigateByUrl('/shop/order-success/FS-20260907-ABC');

    const fixture = TestBed.createComponent(OrderSuccessPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Commande enregistrée');
    expect(fixture.nativeElement.textContent).toContain('FS-20260907-ABC');
    expect(fixture.nativeElement.textContent).toContain("CHF 92'233'720'368'547'758.07");
    expect(fixture.nativeElement.textContent).not.toContain('validée');
    const links = [...fixture.nativeElement.querySelectorAll('a')].map((link) => link.getAttribute('href'));
    expect(links).toContain('/shop/orders/9223372036854775807');
    expect(links).toContain('/shop/orders');
    expect(links).toContain('/shop');
    expect(fixture.debugElement.queryAll(By.directive(ShopHeader))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopPrimaryNavigation))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopUserMenu))).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('[aria-current="page"]')?.textContent).toContain('Commandes');
    expect(fixture.nativeElement.querySelector('.confirmation-content')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('input[type="search"]')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('Catégories');
  });

  it('never presents an arbitrary direct URL as a successful order', async () => {
    await TestBed.configureTestingModule({
      imports: [OrderSuccessPage],
      providers: [
        provideRouter([{ path: '**', component: RouteStub }]),
        ...shopShellProviders(),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { paramMap: convertToParamMap({ orderNumber: 'FS-20260907-REFRESH' }) },
          },
        },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42', email: 'client@example.invalid', role: 'USER', customerType: 'INDIVIDUAL',
    });
    const fixture = TestBed.createComponent(OrderSuccessPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Confirmation indisponible');
    expect(fixture.nativeElement.textContent).not.toContain('Commande enregistrée');
    expect(fixture.nativeElement.textContent).not.toContain('FS-20260907-REFRESH');
    expect(fixture.nativeElement.textContent).not.toContain('Total définitif');
  });
});

function shopShellProviders() {
  const lineCount = signal(0);
  const selectedCompanyId = signal<string | null>(null);
  const status = signal<'idle' | 'loading' | 'ready' | 'error'>('ready');
  const selectedCompany = signal(null);
  const shopSession = jasmine.createSpyObj<ShopSessionCoordinator>('ShopSessionCoordinator', ['logout']);
  shopSession.logout.and.returnValue(of(undefined));
  return [
    provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
    { provide: CartState, useValue: { lineCount: lineCount.asReadonly() } },
    { provide: ShopContextService, useValue: { selectedCompanyId: selectedCompanyId.asReadonly(), status: status.asReadonly(), selectedCompany: selectedCompany.asReadonly() } },
    { provide: ShopSessionCoordinator, useValue: shopSession },
  ];
}
