import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import { ClientOrdersApiService } from '../../data-access/client-orders-api.service';
import { SessionState } from '../../../../../core/session/session-state';
import { ClientOrderDetail } from '../../models/client-orders.models';
import { ClientOrderDetailPage } from './client-order-detail';

describe('ClientOrderDetailPage', () => {
  let api: jasmine.SpyObj<ClientOrdersApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ClientOrdersApiService>('ClientOrdersApiService', ['getOrder']);
    await TestBed.configureTestingModule({
      imports: [ClientOrderDetailPage],
      providers: [
        provideRouter([]),
        { provide: ClientOrdersApiService, useValue: api },
        { provide: ActivatedRoute, useValue: { snapshot: { paramMap: convertToParamMap({ id: '9007199254740993' }) } } },
      ],
    }).compileComponents();
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42', email: 'client@example.invalid', role: 'USER', customerType: 'INDIVIDUAL',
    });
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
    expect(fixture.nativeElement.textContent).toContain('2.5 kg');
    expect(fixture.nativeElement.textContent).toContain('CHF 65.51');
    expect(fixture.nativeElement.textContent).toContain('Commande reçue');
    expect(fixture.nativeElement.textContent).toContain('Commande livrée');
    expect(fixture.nativeElement.textContent).not.toContain('Livraison prévue');
    expect(fixture.nativeElement.textContent).not.toContain('10.09.2026');
    const invoiceLink = [...fixture.nativeElement.querySelectorAll('a')].find((link: HTMLAnchorElement) => link.textContent?.includes('Consulter la facture')) as HTMLAnchorElement;
    expect(invoiceLink.getAttribute('href')).toBe('/shop/orders/9007199254740993/invoice');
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
        expect(rounding?.textContent).toContain(label);
      }
      fixture.destroy();
    }
  });
});

function detail(): ClientOrderDetail {
  return {
    id: '9007199254740993', orderNumber: 'FS-48B-DETAIL', createdAt: new Date('2026-09-08T10:00:00Z'), status: 'DELIVERED', paymentMode: 'DELIVERY', paymentStatus: 'PAID', totalTtcCents: '6551',
    customer: { number: null, name: 'Client snapshot', email: null, phone: null },
    deliveryAddress: { address: 'Rue historique 1', postalCode: '1000', locality: 'Lausanne', country: 'CH' },
    items: [{ productReference: 'OLD-1', productName: 'Produit snapshot supprimé', productDetail: null, productOrigin: null, productUnit: 'kg', quantity: '2.500', unitPriceCents: 450, vatRate: '8.10', lineHtExactCents: '6060.000', lineTotalCents: '6060' }],
    totals: { totalHtExactCents: '6060.000', totalHtCents: '6060', totalVatCents: '491', cashRoundingCents: '0', totalTtcCents: '6551', totalTtcRoundingPolicy: 'CENT' },
    timeline: [{ eventType: 'CREATED', createdAt: new Date('2026-09-08T10:00:00Z') }, { eventType: 'DELIVERED', createdAt: new Date('2026-09-09T10:00:00Z') }],
  };
}

function buttonWithText(root: HTMLElement, text: string): HTMLButtonElement {
  const button = [...root.querySelectorAll('button')].find((candidate) => candidate.textContent?.includes(text));
  if (!button) throw new Error(`button not found: ${text}`);
  return button;
}
