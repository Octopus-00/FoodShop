import { HttpErrorResponse } from '@angular/common/http';
import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { provideTransloco } from '@jsverse/transloco';

import { LocaleService } from '../../../../../core/i18n/locale.service';
import { FormatService } from '../../../../../core/i18n/format.service';
import { FoodShopTranslocoLoader } from '../../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../../core/session/session-state';
import { CartState } from '../../../state/cart-state';
import { ShopContextService } from '../../../shell/shop-context';
import { ShopHeader } from '../../../shell/shop-header/shop-header';
import { ShopPrimaryNavigation } from '../../../shell/shop-primary-navigation/shop-primary-navigation';
import { ShopSessionCoordinator } from '../../../shell/shop-session-coordinator';
import { ShopUserMenu } from '../../../shell/shop-user-menu/shop-user-menu';
import { ClientInvoicesApiService } from '../../data-access/client-invoices-api.service';
import { ClientInvoice } from '../../models/client-invoices.models';
import { ClientInvoicePage } from './client-invoice';

@Component({ template: '' })
class RouteStub {}

describe('ClientInvoicePage', () => {
  let api: jasmine.SpyObj<ClientInvoicesApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ClientInvoicesApiService>('ClientInvoicesApiService', ['getInvoice', 'invoiceLogoUrl', 'invoicePdfUrl']);
    api.invoiceLogoUrl.and.returnValue('/orders/9007199254740993/invoice/logo');
    api.invoicePdfUrl.and.returnValue('/orders/9007199254740993/invoice/pdf');
    await TestBed.configureTestingModule({
      imports: [ClientInvoicePage],
      providers: [provideRouter([{ path: '**', component: RouteStub }]), { provide: ClientInvoicesApiService, useValue: api },
        { provide: ActivatedRoute, useValue: { snapshot: { paramMap: convertToParamMap({ id: '9007199254740993' }) } } },
        ...shopShellProviders()],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42', email: 'client@example.invalid', role: 'USER', customerType: 'INDIVIDUAL',
    });
  });

  it('uses the shared Orders shell and keeps invoice actions contextual', async () => {
    api.getInvoice.and.returnValue(of(invoice()));
    await TestBed.inject(Router).navigateByUrl('/shop/orders/9007199254740993/invoice');
    const fixture = TestBed.createComponent(ClientInvoicePage);
    fixture.detectChanges();

    expect(fixture.debugElement.queryAll(By.directive(ShopHeader))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopPrimaryNavigation))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopUserMenu))).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('[aria-current="page"]')?.textContent).toContain('Commandes');
    expect(fixture.nativeElement.querySelector('a[href="/shop/orders/9007199254740993"]')?.textContent).toContain('Retour à la commande');
    expect(fixture.nativeElement.querySelector('.pdf-actions a')?.textContent).toContain('Télécharger le PDF');
    expect(fixture.nativeElement.querySelector('.invoice-content')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('input[type="search"]')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('Catégories');
  });

  it('renders persisted snapshots, exact values, logo and existing PDF', () => {
    const response = new Subject<ClientInvoice>();
    api.getInvoice.and.returnValue(response);
    const fixture = TestBed.createComponent(ClientInvoicePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement de la facture');

    response.next(invoice());
    fixture.detectChanges();
    expect(api.getInvoice).toHaveBeenCalledWith('9007199254740993');
    expect(fixture.nativeElement.textContent).toContain('Client snapshot');
    expect(fixture.nativeElement.textContent).toContain('8 sept. 2026');
    expect(fixture.nativeElement.textContent).toContain('0,125 kg');
    expect(normalizeSpaces(fixture.nativeElement.textContent)).toContain('65.51 CHF');
    expect(fixture.nativeElement.querySelector('img').getAttribute('src')).toBe('/orders/9007199254740993/invoice/logo');
    const download = fixture.nativeElement.querySelector('.pdf-actions a');
    expect(download.getAttribute('href')).toBe('/orders/9007199254740993/invoice/pdf');
    expect(download.getAttribute('aria-label')).toBe('Télécharger la facture INV-20260908-A1B2C3 au format PDF');
  });

  it('switches FR, DE, IT and EN without refetching or changing the historical invoice', async () => {
    const historical = invoice();
    api.getInvoice.and.returnValue(of(historical));
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/shop/orders/9007199254740993/invoice');
    const fixture = TestBed.createComponent(ClientInvoicePage);
    fixture.detectChanges();
    const locale = TestBed.inject(LocaleService);
    const format = TestBed.inject(FormatService);
    const expected = [
      ['fr', 'FACTURE', 'Adresse de facturation', 'Facture · en attente', 'Télécharger le PDF', '8 sept. 2026'],
      ['de', 'RECHNUNG', 'Rechnungsadresse', 'Rechnung · ausstehend', 'PDF herunterladen', '08.09.2026'],
      ['it', 'FATTURA', 'Indirizzo di fatturazione', 'Fattura · in attesa', 'Scarica il PDF', '8 set 2026'],
      ['en', 'INVOICE', 'Billing address', 'Invoice · pending', 'Download PDF', '8 Sept 2026'],
    ] as const;

    for (const [language, title, billing, payment, pdf, date] of expected) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      const text = normalizeSpaces(fixture.nativeElement.textContent);
      expect(text).withContext(language).toContain(title);
      expect(text.toLocaleLowerCase()).withContext(language).toContain(billing.toLocaleLowerCase());
      expect(text).withContext(language).toContain(payment);
      expect(text).withContext(language).toContain(pdf);
      expect(text).withContext(language).toContain(date);
      expect(text).withContext(language).toContain('INV-20260908-A1B2C3');
      expect(text).withContext(language).toContain('FS-48C');
      expect(text).withContext(language).toContain('Client snapshot');
      expect(text).withContext(language).toContain('Rue historique 2');
      expect(text).withContext(language).toContain('Produit snapshot supprimé');
      expect(text).withContext(language).toContain('REF-HIST');
      expect(text).withContext(language).toContain(normalizeSpaces(format.formatQuantity('0.125', 'KG')));
      expect(text).withContext(language).toContain(normalizeSpaces(format.formatCurrency('6551')));
      expect(text).withContext(language).toContain(normalizeSpaces(format.formatPercent('8.10')));
    }
    expect(api.getInvoice).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.invoice()).toEqual(historical);
    expect(router.url).toBe('/shop/orders/9007199254740993/invoice');
  });

  it('localizes loading, not-found and temporary-error states in all four languages', async () => {
    const locale = TestBed.inject(LocaleService);
    const expected = [
      ['fr', 'Chargement de la facture', 'Facture introuvable', 'Cette facture n’est pas disponible.', 'Impossible de charger la facture'],
      ['de', 'Rechnung wird geladen', 'Rechnung nicht gefunden', 'Diese Rechnung ist nicht verfügbar.', 'Die Rechnung konnte nicht geladen werden'],
      ['it', 'Caricamento della fattura', 'Fattura non trovata', 'Questa fattura non è disponibile.', 'Impossibile caricare la fattura'],
      ['en', 'Loading invoice', 'Invoice not found', 'This invoice is not available.', 'Unable to load the invoice'],
    ] as const;

    for (const [language, loading, notFound, unavailable, loadError] of expected) {
      await locale.setLanguage(language);
      const pending = new Subject<ClientInvoice>();
      api.getInvoice.and.returnValue(pending);
      let fixture = TestBed.createComponent(ClientInvoicePage);
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).withContext(`${language}:loading`).toContain(loading);
      pending.error(new HttpErrorResponse({ status: 404 }));
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).withContext(`${language}:404`).toContain(notFound);
      expect(fixture.nativeElement.textContent).withContext(`${language}:unavailable`).toContain(unavailable);
      fixture.destroy();

      api.getInvoice.and.returnValue(throwError(() => new HttpErrorResponse({ status: 500 })));
      fixture = TestBed.createComponent(ClientInvoicePage);
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).withContext(`${language}:error`).toContain(loadError);
      fixture.destroy();
    }
  });

  it('uses safe localized fallbacks for unknown payment values', () => {
    api.getInvoice.and.returnValue(of(invoice()));
    const fixture = TestBed.createComponent(ClientInvoicePage);
    fixture.detectChanges();

    const fallback = fixture.componentInstance.paymentLabel('FUTURE_MODE', 'FUTURE_STATUS');
    expect(fallback).toBe('Mode indisponible · statut indisponible');
    expect(fallback).not.toContain('FUTURE_MODE');
    expect(fallback).not.toContain('FUTURE_STATUS');
    expect(fallback).not.toContain('shop.orders.');
  });

  it('keeps the invoice readable without logo or PDF and offers no generation', () => {
    api.getInvoice.and.returnValue(of({ ...invoice(), seller: { ...invoice().seller, hasLogo: false }, hasPdf: false }));
    const fixture = TestBed.createComponent(ClientInvoicePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('img')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('PDF non disponible');
    expect(fixture.nativeElement.textContent).not.toContain('Générer');
    expect(fixture.nativeElement.querySelector('.pdf-actions a')).toBeNull();
  });

  it('maps 404 to a neutral unavailable view and retries temporary failures', () => {
    api.getInvoice.and.returnValues(throwError(() => new HttpErrorResponse({ status: 404 })), of(invoice()));
    let fixture = TestBed.createComponent(ClientInvoicePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Facture introuvable');
    expect(fixture.nativeElement.textContent).not.toContain('interdit');

    api.getInvoice.calls.reset();
    api.getInvoice.and.returnValues(throwError(() => new HttpErrorResponse({ status: 500 })), of(invoice()));
    fixture.destroy();
    fixture = TestBed.createComponent(ClientInvoicePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger la facture');
    const retry = [...fixture.nativeElement.querySelectorAll('button')].find((button: HTMLButtonElement) => button.textContent?.includes('Réessayer')) as HTMLButtonElement;
    retry.click();
    fixture.detectChanges();
    expect(api.getInvoice).toHaveBeenCalledTimes(2);
  });

  it('shows only non-zero cash rounding, with its persisted sign', () => {
    for (const [policy, delta, label] of [
      ['CASH_0_05', '2', '+0.02 CHF'],
      ['CASH_0_05', '-2', '-0.02 CHF'],
      ['CASH_0_05', '0', null],
      ['CENT', '0', null],
    ] as const) {
      api.getInvoice.and.returnValue(of({ ...invoice(), totals: { ...invoice().totals, totalTtcRoundingPolicy: policy, cashRoundingCents: delta } }));
      const fixture = TestBed.createComponent(ClientInvoicePage);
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

  it('renders zero, partial and full credit settlements without recomputing the amount due', () => {
    for (const [credit, due, expectedCredit, expectedDue] of [
      ['0', '1000', null, '10.00 CHF'],
      ['103', '897', '-1.03 CHF', '8.97 CHF'],
      ['1000', '0', '-10.00 CHF', '0.00 CHF'],
    ] as const) {
      api.getInvoice.and.returnValue(of({
        ...invoice(),
        totals: { ...invoice().totals, totalTtcCents: '1000', creditAppliedCents: credit, amountDueCents: due },
      }));
      const fixture = TestBed.createComponent(ClientInvoicePage);
      fixture.detectChanges();
      const applied = fixture.nativeElement.querySelector('.credit-applied') as HTMLElement | null;
      const amountDue = fixture.nativeElement.querySelector('.amount-due') as HTMLElement;
      if (expectedCredit === null) expect(applied).toBeNull();
      else expect(normalizeSpaces(applied?.textContent ?? '')).toContain(expectedCredit);
      expect(normalizeSpaces(amountDue.textContent)).toContain(expectedDue);
      expect(normalizeSpaces(amountDue.textContent)).not.toContain('8.95 CHF');
      expect(normalizeSpaces(amountDue.textContent)).not.toContain('9.00 CHF');
      fixture.destroy();
    }
  });

  it('renders PACKAGE_V2 KG snapshots and keeps discrete and LEGACY invoice lines distinct', () => {
    const current = invoice();
    api.getInvoice.and.returnValue(of({
      ...current,
      items: [
        { ...current.items[0], id: '1', productName: 'Ail AGLIONE x7', pricingModel: 'PACKAGE_V2', productUnit: 'KG', quantity: '2.000', packageWeightKg: '1.500', unitPriceCents: '3500', totalHtCents: '10500' },
        { ...current.items[0], id: '2', productName: 'Colis snapshot', pricingModel: 'PACKAGE_V2', productUnit: 'COLIS', quantity: '2.000', packageWeightKg: null, unitPriceCents: '2500', totalHtCents: '5000' },
        { ...current.items[0], id: '3', productName: 'Ancien KG', pricingModel: 'LEGACY', productUnit: 'KG', quantity: '1.500', packageWeightKg: null, unitPriceCents: '3500', totalHtCents: '5250' },
      ],
    }));
    const fixture = TestBed.createComponent(ClientInvoicePage);
    fixture.detectChanges();
    const table = fixture.nativeElement.querySelector('.invoice-items') as HTMLTableElement;
    const headers = [...table.querySelectorAll('thead th')].map((header) => header.textContent?.trim());
    const rows = table.querySelectorAll('tbody tr') as NodeListOf<HTMLElement>;
    expect(headers).toEqual(['Article', 'Quantité', 'Poids', 'Poids total', 'Prix HT', 'Montant HT']);
    expect(rows[0].querySelector('[data-label="Article"]')?.textContent).toContain('Ail AGLIONE x7');
    expect(rows[0].querySelector('[data-label="Quantité"]')?.textContent).toContain('2');
    expect(rows[0].querySelector('[data-label="Poids"]')?.textContent).toContain('1,5 kg');
    expect(rows[0].querySelector('[data-label="Poids total"]')?.textContent).toContain('3 kg');
    expect(normalizeSpaces(rows[0].querySelector('[data-label="Prix HT"]')?.textContent ?? '')).toContain('35.00 CHF/kg');
    expect(normalizeSpaces(rows[0].querySelector('[data-label="Montant HT"]')?.textContent ?? '')).toContain('105.00 CHF');
    expect(normalizeSpaces(rows[1].querySelector('[data-label="Prix HT"]')?.textContent ?? '')).toContain('25.00 CHF/colis');
    expect(rows[1].querySelector('[data-label="Poids"]')?.textContent?.trim()).toBe('—');
    expect(rows[1].querySelector('[data-label="Poids total"]')?.textContent?.trim()).toBe('—');
    expect(rows[2].querySelector('[data-label="Quantité"]')?.textContent).toContain('1,5 kg');
    expect(rows[2].querySelector('[data-label="Poids total"]')?.textContent?.trim()).toBe('—');
    expect(fixture.nativeElement.querySelector('.totals .amount-due')).toBeTruthy();
  });
});

function invoice(): ClientInvoice {
  return {
    id: '9223372036854775807', invoiceNumber: 'INV-20260908-A1B2C3', invoiceDate: '2026-09-08', issuedAt: new Date('2026-09-08T10:00:00Z'), orderNumber: 'FS-48C',
    seller: { legalName: 'Vendeur snapshot SA', address: 'Rue historique 1', postalCode: '1000', locality: 'Lausanne', country: 'CH', uid: 'CHE-111.222.333', vatNumber: 'CHE-111.222.333 TVA', email: 'seller@example.invalid', phone: '+41000', hasLogo: true },
    customer: { number: 'C-HIST', name: 'Client snapshot', email: null, phone: null }, billingAddress: { address: 'Rue historique 2', postalCode: '2000', locality: 'Neuchâtel', country: 'CH' },
    paymentMode: 'INVOICE', paymentStatus: 'PENDING', items: [{ id: '9007199254740993', productId: null, productReference: 'REF-HIST', productName: 'Produit snapshot supprimé', productDetail: 'Détail historique', productOrigin: 'Suisse', productUnit: 'KG', quantity: '0.125', unitPriceCents: '6551', vatRate: '8.10', lineHtExactCents: '6551.000', totalHtCents: '6551', totalVatCents: '531', totalTtcCents: '7082', pricingModel: 'LEGACY', packageWeightKg: null }],
    vatSummaries: [{ vatRate: '8.10', taxableBaseExactCents: '6551.000', taxableBaseCents: '6551', vatAmountCents: '531' }], totals: { totalHtCents: '6551', totalVatCents: '531', cashRoundingCents: '0', totalTtcCents: '7082', creditAppliedCents: '0', amountDueCents: '7082', totalTtcRoundingPolicy: 'CENT' }, hasPdf: true,
  };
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
