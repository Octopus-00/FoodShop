import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { of } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { FormatService } from '../../../../core/i18n/format.service';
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

    const locale = TestBed.inject(LocaleService);
    const format = TestBed.inject(FormatService);
    const expected = {
      fr: ['Commande enregistrée', 'Numéro de commande', 'Total définitif TTC', 'Voir ma commande'],
      de: ['Bestellung erfasst', 'Bestellnummer', 'Definitiver Gesamtbetrag inkl. MwSt.', 'Meine Bestellung ansehen'],
      it: ['Ordine registrato', 'Numero d’ordine', 'Totale definitivo IVA inclusa', 'Visualizza il mio ordine'],
      en: ['Order placed', 'Order number', 'Final total incl. VAT', 'View my order'],
    } as const;

    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent as string;
      for (const label of expected[language]) {
        expect(text).withContext(`${language}: ${label}`).toContain(label);
      }
      expect(text).withContext(language).toContain('FS-20260907-ABC');
      expect(text).withContext(language).toContain(format.formatCurrency('9223372036854775807'));
      expect(TestBed.inject(Router).url).withContext(language).toBe('/shop/order-success/FS-20260907-ABC');
    }

    const links = [...fixture.nativeElement.querySelectorAll('a')].map((link) => link.getAttribute('href'));
    expect(links).toContain('/shop/orders/9223372036854775807');
    expect(links).toContain('/shop/orders');
    expect(links).toContain('/shop');
    expect(fixture.debugElement.queryAll(By.directive(ShopHeader))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopPrimaryNavigation))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopUserMenu))).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('[aria-current="page"]')?.textContent).toContain('Orders');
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
    const locale = TestBed.inject(LocaleService);
    const expected = {
      fr: 'Confirmation indisponible',
      de: 'Bestätigung nicht verfügbar',
      it: 'Conferma non disponibile',
      en: 'Confirmation unavailable',
    } as const;
    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent as string;
      expect(text).withContext(language).toContain(expected[language]);
      expect(text).withContext(language).not.toContain('FS-20260907-REFRESH');
    }
    expect(fixture.nativeElement.querySelector('.definitive-total')).toBeNull();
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
