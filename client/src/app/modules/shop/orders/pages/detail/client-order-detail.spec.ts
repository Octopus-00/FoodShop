import { HttpErrorResponse } from '@angular/common/http';
import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { ClientOrdersApiService } from '../../data-access/client-orders-api.service';
import { LocaleService } from '../../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../../core/session/session-state';
import { CartState } from '../../../state/cart-state';
import { ShopContextService } from '../../../shell/shop-context';
import { ShopHeader } from '../../../shell/shop-header/shop-header';
import { ShopPrimaryNavigation } from '../../../shell/shop-primary-navigation/shop-primary-navigation';
import { ShopSessionCoordinator } from '../../../shell/shop-session-coordinator';
import { ShopUserMenu } from '../../../shell/shop-user-menu/shop-user-menu';
import { ClientOrderDetail } from '../../models/client-orders.models';
import { ClientOrderDetailPage } from './client-order-detail';

@Component({ template: '' })
class RouteStub {}

// The real Shop shell, controlled responses and deliberately historical lines verify session changes, late-response rejection and LEGACY/PACKAGE_V2 rendering from immutable snapshots.
describe('ClientOrderDetailPage', () => {
  let api: jasmine.SpyObj<ClientOrdersApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ClientOrdersApiService>('ClientOrdersApiService', ['getOrder']);
    await TestBed.configureTestingModule({
      imports: [ClientOrderDetailPage],
      providers: [
        provideRouter([{ path: '**', component: RouteStub }]),
        { provide: ClientOrdersApiService, useValue: api },
        { provide: ActivatedRoute, useValue: { snapshot: { paramMap: convertToParamMap({ id: '9007199254740993' }) } } },
        ...shopShellProviders(),
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42', email: 'client@example.invalid', role: 'USER', customerType: 'INDIVIDUAL',
    });
  });

  it('uses the shared Orders shell and keeps the contextual return action', async () => {
    api.getOrder.and.returnValue(of(detail()));
    await TestBed.inject(Router).navigateByUrl('/shop/orders/9007199254740993');
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();

    expect(fixture.debugElement.queryAll(By.directive(ShopHeader))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopPrimaryNavigation))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopUserMenu))).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('[aria-current="page"]')?.textContent).toContain('Commandes');
    expect(
      fixture.nativeElement.querySelector('nav[aria-label="Navigation commande"] a')?.textContent,
    ).toContain('Retour à mes commandes');
    expect(fixture.nativeElement.querySelector('.detail-content')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('input[type="search"]')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('Catégories');
  });

  it('shows loading then renders historical snapshots, totals and public timeline', () => {
    const response = new Subject<ClientOrderDetail>();
    api.getOrder.and.returnValue(response);
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement de la commande');

    response.next(detail());
    fixture.detectChanges();

    expect(api.getOrder).toHaveBeenCalledWith('9007199254740993');
    expect(fixture.nativeElement.textContent).toContain('Produit snapshot supprimé');
    expect(fixture.nativeElement.textContent).toContain('2,5 kg');
    expect(normalizeSpaces(fixture.nativeElement.textContent)).toContain('65.51 CHF');
    expect(fixture.nativeElement.textContent).toContain('Commande reçue');
    expect(fixture.nativeElement.textContent).toContain('Commande livrée');
    expect(fixture.nativeElement.textContent).not.toContain('Livraison prévue');
    expect(fixture.nativeElement.textContent).not.toContain('10.09.2026');
    const invoiceLink = [...fixture.nativeElement.querySelectorAll('a')].find((link: HTMLAnchorElement) => link.textContent?.includes('Consulter la facture')) as HTMLAnchorElement;
    expect(invoiceLink.getAttribute('href')).toBe('/shop/orders/9007199254740993/invoice');
  });

  it('switches four languages without refetching or changing historical snapshots', async () => {
    api.getOrder.and.returnValue(of(detail()));
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/shop/orders/9007199254740993');
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();
    const locale = TestBed.inject(LocaleService);
    const expected = [
      ['fr', 'Adresse de livraison', 'Livrée', 'À la livraison · payé', 'Consulter la facture'],
      ['de', 'Lieferadresse', 'Geliefert', 'Bei Lieferung · bezahlt', 'Rechnung ansehen'],
      ['it', 'Indirizzo di consegna', 'Consegnato', 'Alla consegna · pagato', 'Visualizza la fattura'],
      ['en', 'Delivery address', 'Delivered', 'On delivery · paid', 'View invoice'],
    ] as const;

    for (const [language, addressLabel, status, payment, invoice] of expected) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent;
      expect(text).withContext(language).toContain(addressLabel);
      expect(text).withContext(language).toContain(status);
      expect(text).withContext(language).toContain(payment);
      expect(text).withContext(language).toContain(invoice);
      expect(text).withContext(language).toContain('Produit snapshot supprimé');
      expect(text).withContext(language).toContain('Rue historique 1');
      expect(text).withContext(language).toContain('FS-48B-DETAIL');
    }
    expect(api.getOrder).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.order()).toEqual(detail());
    expect(router.url).toBe('/shop/orders/9007199254740993');
  });

  it('keeps the invoice link for a Company main account', () => {
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42', email: 'company@example.invalid', role: 'USER', customerType: 'COMPANY',
    });
    api.getOrder.and.returnValue(of(detail()));
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();

    const invoiceLink = [...fixture.nativeElement.querySelectorAll('a')].find(
      (link: HTMLAnchorElement) => link.textContent?.includes('Consulter la facture'),
    ) as HTMLAnchorElement;
    expect(invoiceLink.getAttribute('href')).toBe('/shop/orders/9007199254740993/invoice');
  });

  it('loads an Employee order without exposing an invoice link', () => {
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42', email: 'employee@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL',
    });
    api.getOrder.and.returnValue(of(detail()));
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();

    expect(api.getOrder).toHaveBeenCalledWith('9007199254740993');
    expect(fixture.nativeElement.textContent).toContain('FS-48B-DETAIL');
    expect(fixture.nativeElement.textContent).toContain('Actualiser');
    expect(fixture.nativeElement.textContent).not.toContain('Consulter la facture');
  });

  it('maps 404 to the indistinguishable not-found view', () => {
    api.getOrder.and.returnValue(throwError(() => new HttpErrorResponse({ status: 404 })));
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Commande introuvable');
    expect(fixture.nativeElement.textContent).not.toContain('interdite');
  });

  it('shows a temporary error and refreshes', () => {
    api.getOrder.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500 })),
      of(detail()),
      of(detail()),
    );
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger la commande');

    buttonWithText(fixture.nativeElement, 'Réessayer').click();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('FS-48B-DETAIL');

    buttonWithText(fixture.nativeElement, 'Actualiser').click();
    expect(api.getOrder).toHaveBeenCalledTimes(3);
  });

  it('blocks duplicate retries while a request is pending', () => {
    const pending = new Subject<ClientOrderDetail>();
    api.getOrder.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500 })),
      pending,
    );
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();

    const retry = buttonWithText(fixture.nativeElement, 'Réessayer');
    retry.click();
    retry.click();

    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.componentInstance.loading()).toBeTrue();
  });

  it('does not expose a late response after the authenticated user changes', () => {
    const pending = new Subject<ClientOrderDetail>();
    api.getOrder.and.returnValue(pending);
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();

    TestBed.inject(SessionState).setAuthenticated({
      userId: '84', email: 'other@example.invalid', role: 'USER', customerType: 'INDIVIDUAL',
    });
    pending.next(detail());
    fixture.detectChanges();

    expect(fixture.componentInstance.order()).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('FS-48B-DETAIL');
  });

  it('shows only non-zero cash rounding, with its persisted sign', () => {
    for (const [policy, delta, label] of [
      ['CASH_0_05', '2', '+0.02 CHF'],
      ['CASH_0_05', '-2', '-0.02 CHF'],
      ['CASH_0_05', '0', null],
      ['CENT', '0', null],
    ] as const) {
      api.getOrder.and.returnValue(of({ ...detail(), totals: { ...detail().totals, totalTtcRoundingPolicy: policy, cashRoundingCents: delta } }));
      const fixture = TestBed.createComponent(ClientOrderDetailPage);
      fixture.detectChanges();
      const rounding = fixture.nativeElement.querySelector('.cash-rounding') as HTMLElement | null;
      if (label === null) {
        expect(rounding).toBeNull();
      } else {
        expect(normalizeSpaces(rounding?.textContent ?? '')).toContain(label);
      }
      fixture.destroy();
    }
  });

  it('renders PACKAGE_V2 KG from immutable line snapshots and keeps discrete and LEGACY semantics distinct', () => {
    const current = detail();
    api.getOrder.and.returnValue(of({
      ...current,
      items: [
        { ...current.items[0], productName: 'Ail AGLIONE x7', pricingModel: 'PACKAGE_V2', productUnit: 'KG', quantity: '2.000', packageWeightKg: '1.500', unitPriceCents: 3500, lineTotalCents: '10500' },
        { ...current.items[0], productName: 'Colis snapshot', pricingModel: 'PACKAGE_V2', productUnit: 'COLIS', quantity: '2.000', packageWeightKg: null, unitPriceCents: 2500, lineTotalCents: '5000' },
        { ...current.items[0], productName: 'Ancien KG', pricingModel: 'LEGACY', productUnit: 'KG', quantity: '1.500', packageWeightKg: null, unitPriceCents: 3500, lineTotalCents: '5250' },
      ],
    }));
    const fixture = TestBed.createComponent(ClientOrderDetailPage);
    fixture.detectChanges();
    const table = fixture.nativeElement.querySelector('.items-table') as HTMLTableElement;
    const headers = [...table.querySelectorAll('thead th')].map((header) => header.textContent?.trim());
    const rows = table.querySelectorAll('tbody tr') as NodeListOf<HTMLElement>;
    expect(headers).toEqual(['Article', 'Quantité', 'Poids', 'Poids total', 'Prix HT', 'Total HT']);
    expect(rows[0].querySelector('[data-label="Article"]')?.textContent).toContain('Ail AGLIONE x7');
    expect(rows[0].querySelector('[data-label="Quantité"]')?.textContent).toContain('2');
    expect(rows[0].querySelector('[data-label="Poids"]')?.textContent).toContain('1,5 kg');
    expect(rows[0].querySelector('[data-label="Poids total"]')?.textContent).toContain('3 kg');
    expect(normalizeSpaces(rows[0].textContent ?? '')).toContain('35.00 CHF/kg');
    expect(normalizeSpaces(rows[0].textContent ?? '')).toContain('105.00 CHF');
    expect(normalizeSpaces(rows[1].textContent ?? '')).toContain('25.00 CHF/colis');
    expect(rows[1].querySelector('[data-label="Poids"]')?.textContent?.trim()).toBe('—');
    expect(rows[1].querySelector('[data-label="Poids total"]')?.textContent?.trim()).toBe('—');
    expect(rows[2].querySelector('[data-label="Quantité"]')?.textContent).toContain('1,5 kg');
    expect(rows[2].querySelector('[data-label="Poids total"]')?.textContent?.trim()).toBe('—');
    expect(fixture.nativeElement.querySelector('.totals-card .grand-total')?.textContent).toContain('Total TTC');
    expect(fixture.nativeElement.querySelector('.tracking-card .timeline')).toBeTruthy();
  });
});

function detail(): ClientOrderDetail {
  return {
    id: '9007199254740993', orderNumber: 'FS-48B-DETAIL', createdAt: new Date('2026-09-08T10:00:00Z'), status: 'DELIVERED', paymentMode: 'DELIVERY', paymentStatus: 'PAID', totalTtcCents: '6551',
    customer: { number: null, name: 'Client snapshot', email: null, phone: null },
    deliveryAddress: { address: 'Rue historique 1', postalCode: '1000', locality: 'Lausanne', country: 'CH' },
    items: [{ productReference: 'OLD-1', productName: 'Produit snapshot supprimé', productDetail: null, productOrigin: null, productUnit: 'KG', quantity: '2.500', unitPriceCents: 450, vatRate: '8.10', lineHtExactCents: '6060.000', lineTotalCents: '6060', pricingModel: 'LEGACY', packageWeightKg: null }],
    totals: { totalHtExactCents: '6060.000', totalHtCents: '6060', totalVatCents: '491', cashRoundingCents: '0', totalTtcCents: '6551', totalTtcRoundingPolicy: 'CENT' },
    timeline: [{ eventType: 'CREATED', createdAt: new Date('2026-09-08T10:00:00Z') }, { eventType: 'DELIVERED', createdAt: new Date('2026-09-09T10:00:00Z') }],
  };
}

function buttonWithText(root: HTMLElement, text: string): HTMLButtonElement {
  const button = [...root.querySelectorAll('button')].find((candidate) => candidate.textContent?.includes(text));
  if (!button) throw new Error(`button not found: ${text}`);
  return button;
}

function normalizeSpaces(value: string): string {
  return value.replace(/[\u00a0\u202f]/g, ' ');
}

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
