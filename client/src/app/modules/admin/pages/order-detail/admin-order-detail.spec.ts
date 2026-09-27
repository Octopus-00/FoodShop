import { HttpErrorResponse } from '@angular/common/http';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, ParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminOrderDetail } from '../../data-access/admin-order-detail-api.models';
import { AdminOrdersApiService } from '../../data-access/admin-orders-api.service';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminInvoicesApiService } from '../../data-access/admin-invoices-api.service';
import { AdminInvoice } from '../../data-access/admin-invoices-api.models';
import { AdminPackagingTypesApiService } from '../../data-access/admin-packaging-types-api.service';
import {
  AdminOrderDetailPage,
  adminOrderEventLabel,
  formatOrderEventQuantity,
} from './admin-order-detail';

// The Product service double carries stock projections so this suite can verify option filtering, mutations and authoritative reloads without bypassing the backend contract.
describe('AdminOrderDetailPage', () => {
  let api: jasmine.SpyObj<AdminOrdersApiService>;
  let productsApi: jasmine.SpyObj<AdminProductsApiService>;
  let invoicesApi: jasmine.SpyObj<AdminInvoicesApiService>;
  let packagingApi: jasmine.SpyObj<AdminPackagingTypesApiService>;
  let routeStub: { snapshot: { paramMap: ParamMap; queryParamMap: ParamMap } };
  beforeEach(async () => {
    routeStub = { snapshot: {
      paramMap: convertToParamMap({ id: '3466' }),
      queryParamMap: convertToParamMap({}),
    } };
    api = jasmine.createSpyObj<AdminOrdersApiService>('AdminOrdersApiService', [
      'getOrder',
      'validateOrder',
      'markPaid',
      'startPreparation',
      'startDelivery',
      'markDelivered',
      'cancelOrder',
      'addOrderItem',
      'updateOrderItem',
      'removeOrderItem',
    ]);
    productsApi = jasmine.createSpyObj<AdminProductsApiService>('AdminProductsApiService', [
      'search',
    ]);
    productsApi.search.and.returnValue(of([]));
    invoicesApi = jasmine.createSpyObj<AdminInvoicesApiService>('AdminInvoicesApiService', [
      'getByOrder',
    ]);
    invoicesApi.getByOrder.and.returnValue(of(invoiceFixture()));
    packagingApi = jasmine.createSpyObj<AdminPackagingTypesApiService>('AdminPackagingTypesApiService', ['listActive']);
    packagingApi.listActive.and.returnValue(of([]));
    await TestBed.configureTestingModule({
      imports: [AdminOrderDetailPage],
      providers: [
        provideRouter([]),
        { provide: AdminOrdersApiService, useValue: api },
        { provide: AdminProductsApiService, useValue: productsApi },
        { provide: AdminInvoicesApiService, useValue: invoicesApi },
        { provide: AdminPackagingTypesApiService, useValue: packagingApi },
        { provide: ActivatedRoute, useValue: routeStub },
      ],
    }).compileComponents();
  });
  it('preserves only allowed list filters on the return link', () => {
    routeStub.snapshot.queryParamMap = convertToParamMap({
      view: 'pending', q: 'FS-2026', customer_type: 'COMPANY',
      period: 'custom', created_from: '2026-01-01', created_to: '2026-02-01',
      cursor: 'opaque', unexpected: 'discard',
    });
    api.getOrder.and.returnValue(of(detail()));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const returnLink = fixture.nativeElement.querySelector('a.back') as HTMLAnchorElement;
    expect(returnLink.getAttribute('href')).toContain('view=pending');
    expect(returnLink.getAttribute('href')).toContain('cursor=opaque');
    expect(returnLink.getAttribute('href')).not.toContain('unexpected');
  });
  it('returns a directly opened detail to the short default list URL', () => {
    api.getOrder.and.returnValue(of(detail()));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const returnLink = fixture.nativeElement.querySelector('a.back') as HTMLAnchorElement;
    expect(returnLink.getAttribute('href')).toBe('/admin/orders');
  });
  it('shows loading then complete snapshots, lines, totals and events', () => {
    const pending = new Subject<AdminOrderDetail>();
    api.getOrder.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement');
    pending.next({ ...detail(), plannedDeliveryDate: '2026-09-22' });
    pending.complete();
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    expect(text).toContain('FS-20260907-BH47VY');
    expect(text).toContain('Client Individual Dev');
    expect(text).toContain('Rue Exemple 1');
    expect(text).toContain('Produit A');
    expect(text).toContain('5 KG');
    expect(text).not.toContain('5.000 KG');
    expect(text).toContain('65.51 CHF');
    expect(text).toContain('22.09.2026');
    expect(text).toContain('Commande créée');
    expect(text).toContain('VALIDER LA COMMANDE');
    expect(text).toContain('Ajouter un produit');
    expect(text).toContain('Annuler la commande');
    expect(text).not.toContain('Refuser');
    const sections = [...fixture.nativeElement.querySelectorAll('.grid, .lines, .totals, .history, .order-actions')] as HTMLElement[];
    expect(sections.map((section) => section.className)).toEqual(['grid', 'lines', 'totals', 'history', 'order-actions']);
    expect(fixture.nativeElement.querySelectorAll('.lines th[scope="col"]').length).toBe(6);
    expect(fixture.nativeElement.querySelector('.order-actions .danger-action')?.textContent).toContain('Annuler la commande');
  });
  it('renders invoice and planned delivery civil dates without timezone conversion', () => {
    api.getOrder.and.returnValue(of({
      ...detail(),
      status: 'DELIVERED',
      plannedDeliveryDate: '2026-09-22',
    }));
    invoicesApi.getByOrder.and.returnValue(of({ ...invoiceFixture(), invoice_date: '2026-09-17' }));

    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('17.09.2026');
    expect(fixture.nativeElement.textContent).toContain('22.09.2026');
  });
  it('renders order 41469 quantities compactly without changing their units', () => {
    const current = detail();
    const quantities = [
      ['10.000', 'PIECE'],
      ['10.000', 'PIECE'],
      ['5.000', 'PIECE'],
      ['1.500', 'KG'],
      ['2.050', 'KG'],
      ['2.125', 'KG'],
      ['0.125', 'L'],
    ] as const;
    api.getOrder.and.returnValue(
      of({
        ...current,
        id: '41469',
        items: quantities.map(([quantity, unit], index) => ({
          ...current.items[0],
          id: `${index + 1}`,
          product_name: `Produit ${index + 1}`,
          quantity,
          product_unit: unit,
        })),
      }),
    );

    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;

    expect(text).toContain('10 PIECE');
    expect(text).toContain('5 PIECE');
    expect(text).toContain('1.5 KG');
    expect(text).toContain('2.05 KG');
    expect(text).toContain('2.125 KG');
    expect(text).toContain('0.125 L');
    expect(text).not.toContain('10.000 PIECE');
  });
  it('shows Claim actions with exact IDs only for a delivered order', () => {
    const current = detail();
    api.getOrder.and.returnValue(of({ ...current, status: 'DELIVERED' }));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const link = fixture.nativeElement.querySelector('a[href="/admin/claims/new?order_id=3466&order_item_id=2"]') as HTMLAnchorElement;
    expect(link).not.toBeNull();
    expect(link.textContent).toContain('Créer une réclamation');
    expect(link.getAttribute('aria-label')).toContain('Produit A');
    expect(fixture.nativeElement.querySelector('th:last-child').textContent).toContain('Actions');
    fixture.destroy();

    api.getOrder.and.returnValue(of({ ...current, status: 'VALIDATED' }));
    const other = TestBed.createComponent(AdminOrderDetailPage);
    other.detectChanges();
    expect(other.nativeElement.textContent).not.toContain('Créer une réclamation');
  });
  it('shows only non-zero cash rounding, with its persisted sign', () => {
    for (const [policy, delta, label] of [
      ['CASH_0_05', '2', '+0.02 CHF'],
      ['CASH_0_05', '-2', '-0.02 CHF'],
      ['CASH_0_05', '0', null],
      ['CENT', '0', null],
    ] as const) {
      const current = detail();
      api.getOrder.and.returnValue(of({
        ...current,
        totals: { ...current.totals, total_ttc_rounding_policy: policy, cash_rounding_cents: delta },
      }));
      const fixture = TestBed.createComponent(AdminOrderDetailPage);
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
  it('cancels a pending unpaid order once, reloads it and prioritizes the cancelled payment label', () => {
    const mutation = new Subject<void>();
    const cancelled = {
      ...detail(),
      status: 'CANCELLED',
      updatedAt: '2026-09-07T10:01:00Z',
      events: [
        ...detail().events,
        {
          id: '10',
          event_type: 'CANCELLED' as const,
          created_by_user_id: '9',
          created_at: '2026-09-07T10:01:00Z',
          item: null,
        },
      ],
    };
    api.getOrder.and.returnValues(of(detail()), of(cancelled));
    api.cancelOrder.and.returnValue(mutation);
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Annuler la commande'))!;
    trigger.click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    expect(dialog.textContent).toContain('Cette commande sera annulée définitivement.');
    expect(dialog.textContent).not.toContain('stock sera restauré');
    expect(dialog.textContent).not.toContain('remboursement');
    expect(dialog.contains(document.activeElement)).toBeTrue();
    fixture.componentInstance.confirmCancellation();
    fixture.componentInstance.confirmCancellation();
    expect(api.cancelOrder).toHaveBeenCalledOnceWith('3466', '2026-09-07T10:00:00Z');
    mutation.next();
    mutation.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Commande annulée.');
    expect(fixture.nativeElement.textContent).toContain('Sans paiement — commande annulée');
    expect(fixture.nativeElement.querySelector('.status').textContent).toContain('Annulée');
    expect(fixture.nativeElement.querySelector('.history').textContent).toContain('Commande annulée');
    expect(fixture.nativeElement.querySelector('.history').textContent).toContain('Acteur 9');
    expect(fixture.nativeElement.textContent).not.toContain('Annuler la commande');
  });
  it('offers cancellation only for PENDING/PENDING and closes with Escape', fakeAsync(() => {
    api.getOrder.and.returnValue(of(detail()));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Annuler la commande'))!;
    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    fixture.nativeElement
      .querySelector('[role="alertdialog"]')
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);

    for (const value of [
      { status: 'PENDING', paymentStatus: 'PAID' },
      { status: 'VALIDATED', paymentStatus: 'PENDING' },
      { status: 'PREPARATION', paymentStatus: 'PENDING' },
      { status: 'DELIVERY', paymentStatus: 'PENDING' },
      { status: 'DELIVERED', paymentStatus: 'PENDING' },
      { status: 'CANCELLED', paymentStatus: 'PENDING' },
    ]) {
      api.getOrder.and.returnValue(of({ ...detail(), ...value }));
      fixture.componentInstance.retry();
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).not.toContain('Annuler la commande');
    }
  }));
  it('confirms once, disables duplicate submission, then reloads the validated detail', () => {
    const validation = new Subject<void>();
    api.getOrder.and.returnValues(
      of(detail()),
      of({
        ...detail(),
        status: 'VALIDATED',
        events: [
          ...detail().events,
          {
            id: '4',
            event_type: 'VALIDATED',
            created_by_user_id: '9',
            created_at: '2026-09-07T11:00:00Z',
            item: null,
          },
        ],
      }),
    );
    api.validateOrder.and.returnValue(validation);
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.requestValidation();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('déduire les quantités du stock');
    fixture.componentInstance.confirmValidation();
    fixture.componentInstance.confirmValidation();
    expect(api.validateOrder).toHaveBeenCalledTimes(1);
    validation.next();
    validation.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Commande validée');
    expect(fixture.nativeElement.textContent).not.toContain('VALIDER LA COMMANDE');
    expect(fixture.nativeElement.textContent).toContain('Voir la facture');
  });
  it('does not call HTTP when confirmation is cancelled and shows stock errors', () => {
    api.getOrder.and.returnValue(of(detail()));
    api.validateOrder.and.returnValue(
      throwError(
        () =>
          new HttpErrorResponse({ status: 409, error: { error: { code: 'insufficient_stock' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.requestValidation();
    fixture.componentInstance.cancelValidation();
    expect(api.validateOrder).not.toHaveBeenCalled();
    fixture.componentInstance.requestValidation();
    fixture.componentInstance.confirmValidation();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Stock insuffisant');
  });
  it('shows Company ownership and creator separately', () => {
    api.getOrder.and.returnValue(
      of({
        ...detail(),
        customerType: 'COMPANY',
        companyId: '4',
        customerUserId: '2',
        createdByUserId: '7',
        customer: { ...detail().customer, name: 'Entreprise Test' },
      }),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Entreprise Test');
    expect(fixture.nativeElement.textContent).toContain('Compte propriétaire');
    expect(fixture.nativeElement.textContent).toContain('Créée par');
  });
  it('renders the three item history events and exposes editing actions while pending', () => {
    api.getOrder.and.returnValue(
      of({
        ...detail(),
        events: [
          orderItemEvent('4', 'ITEM_ADDED', null, '2.000'),
          orderItemEvent('5', 'ITEM_UPDATED', '2.000', '2.500'),
          orderItemEvent('6', 'ITEM_REMOVED', '2.500', null),
        ],
      }),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    expect(text).toContain('Produit ajouté');
    expect(text).toContain('Quantité modifiée');
    expect(text).toContain('Produit retiré');
    expect(text).toContain('Produit snapshot · REF-SNAPSHOT');
    expect(text).toContain('Quantité : 2');
    expect(text).toContain('Quantité : 2 → 2.5');
    expect(text).toContain('Quantité retirée : 2.5');
    expect(text).toContain('Ajouter un produit');
    expect(text).toContain('Modifier la quantité');
    expect(text).toContain('Retirer');
  });
  it('formats every item history event with its exact French label', () => {
    expect(adminOrderEventLabel('ITEM_ADDED')).toBe('Produit ajouté');
    expect(adminOrderEventLabel('ITEM_UPDATED')).toBe('Quantité modifiée');
    expect(adminOrderEventLabel('ITEM_REMOVED')).toBe('Produit retiré');
    expect(adminOrderEventLabel('PAYMENT_RECEIVED')).toBe('Paiement reçu');
    expect(adminOrderEventLabel('PAYMENT_SETTLED_BY_CREDIT')).toBe('Solde réglé par avoir');
    expect(formatOrderEventQuantity('2.000')).toBe('2');
    expect(formatOrderEventQuantity('2.500')).toBe('2.5');
    expect(formatOrderEventQuantity('0.125')).toBe('0.125');
  });
  it('renders credit settlement and payment events with distinct labels in wire order', () => {
    api.getOrder.and.returnValue(
      of({
        ...detail(),
        events: [
          {
            id: '8',
            event_type: 'VALIDATED',
            created_by_user_id: '9',
            created_at: '2026-09-07T10:01:00Z',
            item: null,
          },
          {
            id: '9',
            event_type: 'PAYMENT_SETTLED_BY_CREDIT',
            created_by_user_id: null,
            created_at: '2026-09-07T10:02:00Z',
            item: null,
          },
          {
            id: '10',
            event_type: 'PAYMENT_RECEIVED',
            created_by_user_id: '9',
            created_at: '2026-09-07T10:03:00Z',
            item: null,
          },
        ],
      }),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const labels = [...fixture.nativeElement.querySelectorAll('.history li strong')].map(
      (element: Element) => element.textContent?.trim(),
    );
    expect(labels).toEqual(['Commande validée', 'Solde réglé par avoir', 'Paiement reçu']);
  });
  it('opens an accessible add dialog, enforces integer quantity and prevents double submit', () => {
    const mutation = new Subject<AdminOrderDetail>();
    productsApi.search.and.returnValue(
      of([{ id: '77', reference: 'REF-77', name: 'Produit B', priceCents: 500, active: true, stockQuantity: '3.000' }]),
    );
    api.getOrder.and.returnValue(of(detail()));
    api.addOrderItem.and.returnValue(mutation);
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const add = [...fixture.nativeElement.querySelectorAll('button')].find(
      (button: HTMLButtonElement) => button.textContent?.includes('Ajouter un produit'),
    ) as HTMLButtonElement;
    add.click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog).not.toBeNull();
    expect(dialog.contains(document.activeElement)).toBeTrue();
    fixture.componentInstance.chooseProduct(productsApiResult());
    fixture.componentInstance.quantity.setValue('3.5');
    expect(fixture.componentInstance.validIntegerQuantity()).toBeFalse();
    fixture.componentInstance.quantity.setValue('3');
    fixture.componentInstance.submitAdd();
    fixture.componentInstance.submitAdd();
    expect(api.addOrderItem).toHaveBeenCalledOnceWith('3466', '77', '3', '2026-09-07T10:00:00Z');
    mutation.next({ ...detail(), updatedAt: '2026-09-07T10:01:00Z' });
    mutation.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Produit ajouté à la commande.');
  });
  it('only proposes active products with an exact positive stock in one search request', () => {
    productsApi.search.and.returnValue(of([
      productOption('1', 'Zéro pièce', '0'),
      productOption('2', 'Une pièce', '1'),
      productOption('3', 'Trois pièces', '3'),
      productOption('4', 'Zéro kilo', '0.000', 'KG'),
      productOption('5', 'Quart de kilo', '0.250', 'KG'),
      productOption('6', 'Inactif', '5', 'PIECE', false),
    ]));
    api.getOrder.and.returnValue(of(detail()));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();

    fixture.componentInstance.searchProducts();

    expect(productsApi.search).toHaveBeenCalledOnceWith('');
    expect(fixture.componentInstance.productOptions().map((product) => product.id)).toEqual(['2', '3', '5']);
    fixture.componentInstance.chooseProduct(productOption('1', 'Zéro pièce', '0'));
    expect(fixture.componentInstance.selectedProduct()).toBeNull();
  });
  it('shows the available-products empty state when search only returns unavailable products', () => {
    productsApi.search.and.returnValue(of([productOption('1', 'Zéro pièce', '0')]));
    api.getOrder.and.returnValue(of(detail()));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const add = [...fixture.nativeElement.querySelectorAll('button')].find(
      (button: HTMLButtonElement) => button.textContent?.includes('Ajouter un produit'),
    ) as HTMLButtonElement;

    add.click();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Aucun produit disponible trouvé.');
  });
  it('keeps the backend authoritative when the requested quantity exceeds current stock', () => {
    api.getOrder.and.returnValue(of(detail()));
    api.addOrderItem.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'insufficient_stock' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const add = [...fixture.nativeElement.querySelectorAll('button')].find(
      (button: HTMLButtonElement) => button.textContent?.includes('Ajouter un produit'),
    ) as HTMLButtonElement;
    add.click();
    fixture.componentInstance.chooseProduct(productOption('3', 'Trois pièces', '3'));
    fixture.componentInstance.quantity.setValue('4');

    fixture.componentInstance.submitAdd();
    fixture.detectChanges();

    expect(api.addOrderItem).toHaveBeenCalledOnceWith('3466', '3', '4', '2026-09-07T10:00:00Z');
    expect(fixture.nativeElement.textContent).toContain('Stock insuffisant pour cette quantité.');
  });
  it('hides every edit action once the order is no longer pending', () => {
    api.getOrder.and.returnValue(of({ ...detail(), status: 'VALIDATED' }));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    expect(text).not.toContain('Ajouter un produit');
    expect(text).not.toContain('Modifier la quantité');
    expect(text).not.toContain('Retirer');
  });
  it('offers payment only for an invoiced admissible order still awaiting payment', () => {
    api.getOrder.and.returnValue(of({ ...detail(), status: 'VALIDATED' }));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Marquer comme payé');

    api.getOrder.and.returnValue(of({ ...detail(), status: 'PENDING' }));
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('Marquer comme payé');

    api.getOrder.and.returnValue(of({ ...detail(), status: 'VALIDATED', paymentStatus: 'PAID' }));
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('Marquer comme payé');
  });
  it('confirms payment once, sends the exact version, reloads and shows its event', () => {
    const mutation = new Subject<void>();
    const validated = { ...detail(), status: 'VALIDATED' };
    const paid = {
      ...validated,
      paymentStatus: 'PAID',
      updatedAt: '2026-09-07T10:01:00Z',
      events: [
        ...validated.events,
        {
          id: '8',
          event_type: 'PAYMENT_RECEIVED' as const,
          created_by_user_id: '9',
          created_at: '2026-09-07T10:01:00Z',
          item: null,
        },
      ],
    };
    api.getOrder.and.returnValues(of(validated), of(paid));
    api.markPaid.and.returnValue(mutation);
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Marquer comme payé'))!;
    trigger.click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    expect(dialog.textContent).toContain('INV-20260908-A1B2C3');
    expect(dialog.textContent).toContain('65.51 CHF');
    expect(dialog.contains(document.activeElement)).toBeTrue();
    fixture.componentInstance.confirmPayment();
    fixture.componentInstance.confirmPayment();
    expect(api.markPaid).toHaveBeenCalledOnceWith('3466', '2026-09-07T10:00:00Z');
    mutation.next();
    mutation.complete();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Paiement enregistré.');
    expect(fixture.nativeElement.textContent).toContain('Paiement reçu');
    expect(fixture.nativeElement.textContent).toContain('À la livraison · payé');
    expect(fixture.nativeElement.textContent).not.toContain('Marquer comme payé');
  });
  it('closes payment with Escape and reloads controlled conflicts', fakeAsync(() => {
    const validated = { ...detail(), status: 'VALIDATED' };
    api.getOrder.and.returnValues(of(validated), of({ ...validated, paymentStatus: 'PAID' }));
    api.markPaid.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'already_paid' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Marquer comme payé'))!;
    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    fixture.nativeElement
      .querySelector('[role="alertdialog"]')
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);

    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.confirmPayment();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain(
      'Cette commande est déjà marquée comme payée.',
    );
  }));
  it('offers preparation for validated pending or paid orders only', () => {
    api.getOrder.and.returnValue(of({ ...detail(), status: 'VALIDATED' }));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Mettre en préparation');

    api.getOrder.and.returnValue(of({ ...detail(), status: 'VALIDATED', paymentStatus: 'PAID' }));
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Mettre en préparation');

    for (const status of ['PENDING', 'PREPARATION', 'DELIVERY', 'DELIVERED', 'CANCELLED']) {
      api.getOrder.and.returnValue(of({ ...detail(), status }));
      fixture.componentInstance.retry();
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).not.toContain('Mettre en préparation');
    }
  });
  it('starts preparation once, reloads, updates badge and timeline, then hides the action', () => {
    const mutation = new Subject<void>();
    const validated = { ...detail(), status: 'VALIDATED' };
    const prepared = {
      ...validated,
      status: 'PREPARATION',
      updatedAt: '2026-09-07T10:01:00Z',
      events: [
        ...validated.events,
        {
          id: '9',
          event_type: 'PREPARATION_STARTED' as const,
          created_by_user_id: '9',
          created_at: '2026-09-07T10:01:00Z',
          item: null,
        },
      ],
    };
    api.getOrder.and.returnValues(of(validated), of(prepared));
    api.startPreparation.and.returnValue(mutation);
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Mettre en préparation'))!;
    trigger.click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    expect(dialog.textContent).toContain('Mettre cette commande en préparation ?');
    expect(dialog.textContent).not.toContain('stock');
    expect(dialog.textContent).not.toContain('paiement');
    expect(dialog.textContent).not.toContain('facture');
    expect(dialog.contains(document.activeElement)).toBeTrue();
    fixture.componentInstance.confirmPreparation();
    fixture.componentInstance.confirmPreparation();
    expect(api.startPreparation).toHaveBeenCalledOnceWith('3466', '2026-09-07T10:00:00Z');
    mutation.next();
    mutation.complete();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Commande mise en préparation.');
    expect(fixture.nativeElement.textContent).toContain('En préparation');
    expect(fixture.nativeElement.textContent).toContain('Préparation commencée');
    expect(fixture.nativeElement.textContent).not.toContain('Mettre en préparation');
  });
  it('cancels preparation with Escape, restores focus and reloads stale state', fakeAsync(() => {
    const validated = { ...detail(), status: 'VALIDATED' };
    api.getOrder.and.returnValues(of(validated), of({ ...validated, status: 'PREPARATION' }));
    api.startPreparation.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'stale_order' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Mettre en préparation'))!;
    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    fixture.nativeElement
      .querySelector('[role="alertdialog"]')
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);

    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.confirmPreparation();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain(
      'Cette commande a été modifiée entre-temps.',
    );
  }));
  it('shows controlled preparation state and generic errors', () => {
    const validated = { ...detail(), status: 'VALIDATED' };
    api.getOrder.and.returnValues(of(validated), of({ ...validated, status: 'PREPARATION' }));
    api.startPreparation.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'invalid_state' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.requestPreparation({
      currentTarget: document.createElement('button'),
    } as unknown as Event);
    fixture.componentInstance.confirmPreparation();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Cette commande ne peut plus être mise en préparation.',
    );

    api.getOrder.and.returnValue(of(validated));
    api.startPreparation.and.returnValue(throwError(() => new HttpErrorResponse({ status: 500 })));
    fixture.componentInstance.retry();
    fixture.componentInstance.requestPreparation({
      currentTarget: document.createElement('button'),
    } as unknown as Event);
    fixture.componentInstance.confirmPreparation();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Impossible de mettre la commande en préparation. Réessayez.',
    );
  });
  it('offers delivery for preparation orders regardless of payment state only', () => {
    api.getOrder.and.returnValue(of({ ...detail(), status: 'PREPARATION' }));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Démarrer la livraison');

    api.getOrder.and.returnValue(of({ ...detail(), status: 'PREPARATION', paymentStatus: 'PAID' }));
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Démarrer la livraison');

    for (const status of ['PENDING', 'VALIDATED', 'DELIVERY', 'DELIVERED', 'CANCELLED']) {
      api.getOrder.and.returnValue(of({ ...detail(), status }));
      fixture.componentInstance.retry();
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).not.toContain('Démarrer la livraison');
    }
  });
  it('starts delivery once, reloads, updates badge and timeline, then hides the action', () => {
    const mutation = new Subject<void>();
    const prepared = { ...detail(), status: 'PREPARATION' };
    const delivering = {
      ...prepared,
      status: 'DELIVERY',
      updatedAt: '2026-09-07T10:01:00Z',
      events: [
        ...prepared.events,
        {
          id: '10',
          event_type: 'DELIVERY_STARTED' as const,
          created_by_user_id: '9',
          created_at: '2026-09-07T10:01:00Z',
          item: null,
        },
      ],
    };
    api.getOrder.and.returnValues(of(prepared), of(delivering));
    api.startDelivery.and.returnValue(mutation);
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Démarrer la livraison'))!;
    trigger.click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    expect(dialog.textContent).toContain('Démarrer la livraison de cette commande ?');
    expect(dialog.textContent).not.toContain('stock');
    expect(dialog.textContent).not.toContain('paiement');
    expect(dialog.textContent).not.toContain('facture');
    expect(dialog.contains(document.activeElement)).toBeTrue();
    fixture.componentInstance.confirmDelivery();
    fixture.componentInstance.confirmDelivery();
    expect(api.startDelivery).toHaveBeenCalledOnceWith('3466', '2026-09-07T10:00:00Z');
    mutation.next();
    mutation.complete();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Livraison démarrée.');
    expect(fixture.nativeElement.textContent).toContain('En livraison');
    expect(fixture.nativeElement.textContent).toContain('Livraison commencée');
    expect(fixture.nativeElement.textContent).not.toContain('Démarrer la livraison');
  });
  it('cancels delivery with Escape, restores focus and reloads stale state', fakeAsync(() => {
    const prepared = { ...detail(), status: 'PREPARATION' };
    api.getOrder.and.returnValues(of(prepared), of({ ...prepared, status: 'DELIVERY' }));
    api.startDelivery.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'stale_order' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Démarrer la livraison'))!;
    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.cancelDelivery();
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);

    trigger.click();
    fixture.detectChanges();
    fixture.nativeElement
      .querySelector('[role="alertdialog"]')
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);

    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.confirmDelivery();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain(
      'Cette commande a été modifiée entre-temps.',
    );
  }));
  it('shows controlled delivery state and generic errors', () => {
    const prepared = { ...detail(), status: 'PREPARATION' };
    api.getOrder.and.returnValues(of(prepared), of({ ...prepared, status: 'DELIVERY' }));
    api.startDelivery.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'invalid_state' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.requestDelivery({
      currentTarget: document.createElement('button'),
    } as unknown as Event);
    fixture.componentInstance.confirmDelivery();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Cette commande ne peut pas être mise en livraison.',
    );

    api.getOrder.and.returnValue(of(prepared));
    api.startDelivery.and.returnValue(throwError(() => new HttpErrorResponse({ status: 500 })));
    fixture.componentInstance.retry();
    fixture.componentInstance.requestDelivery({
      currentTarget: document.createElement('button'),
    } as unknown as Event);
    fixture.componentInstance.confirmDelivery();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Impossible de démarrer la livraison. Réessayez.',
    );
  });
  it('offers delivered action for delivery orders regardless of payment state only', () => {
    api.getOrder.and.returnValue(of({ ...detail(), status: 'DELIVERY' }));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Marquer comme livrée');

    api.getOrder.and.returnValue(of({ ...detail(), status: 'DELIVERY', paymentStatus: 'PAID' }));
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Marquer comme livrée');

    for (const status of ['PENDING', 'VALIDATED', 'PREPARATION', 'DELIVERED', 'CANCELLED']) {
      api.getOrder.and.returnValue(of({ ...detail(), status }));
      fixture.componentInstance.retry();
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).not.toContain('Marquer comme livrée');
    }
  });
  it('marks delivered once, reloads, updates badge and timeline, then hides the action', () => {
    const mutation = new Subject<void>();
    const delivering = { ...detail(), status: 'DELIVERY' };
    const delivered = {
      ...delivering,
      status: 'DELIVERED',
      updatedAt: '2026-09-07T10:01:00Z',
      events: [
        ...delivering.events,
        {
          id: '11',
          event_type: 'DELIVERED' as const,
          created_by_user_id: '9',
          created_at: '2026-09-07T10:01:00Z',
          item: null,
        },
      ],
    };
    api.getOrder.and.returnValues(of(delivering), of(delivered));
    api.markDelivered.and.returnValue(mutation);
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Marquer comme livrée'))!;
    trigger.click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    expect(dialog.textContent).toContain('Confirmer que cette commande a été livrée ?');
    expect(dialog.textContent).not.toContain('stock');
    expect(dialog.textContent).not.toContain('paiement automatique');
    expect(dialog.contains(document.activeElement)).toBeTrue();
    fixture.componentInstance.confirmDelivered();
    fixture.componentInstance.confirmDelivered();
    expect(api.markDelivered).toHaveBeenCalledOnceWith('3466', '2026-09-07T10:00:00Z', undefined);
    mutation.next();
    mutation.complete();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Commande marquée comme livrée.');
    expect(fixture.nativeElement.textContent).toContain('Livrée');
    expect(fixture.nativeElement.textContent).toContain('Commande livrée');
    expect(fixture.nativeElement.textContent).not.toContain('Marquer comme livrée');
  });
  it('collects all active packaging types for a Company and accepts returns above deliveries', () => {
    const delivering = { ...detail(), status: 'DELIVERY', companyId: '9007199254740993', customerType: 'COMPANY' as const };
    api.getOrder.and.returnValues(of(delivering), of({ ...delivering, status: 'DELIVERED' }));
    api.markDelivered.and.returnValue(of(undefined));
    packagingApi.listActive.and.returnValue(of([
      { id: '1', name: 'IFCO LL', unitValueCents: 320, sortOrder: 1 },
      { id: '2', name: 'G1', unitValueCents: 1000, sortOrder: 2 },
    ]));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.requestDelivered({ currentTarget: document.createElement('button') } as unknown as Event);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Emballages consignés');
    expect(fixture.nativeElement.textContent).toContain('IFCO LL');
    expect(fixture.nativeElement.textContent).toContain('CHF 3.20');
    expect(fixture.nativeElement.querySelector('fieldset legend').textContent).toContain('Emballages consignés');
    expect(fixture.nativeElement.querySelectorAll('.packaging-entry label').length).toBe(4);
    expect(fixture.nativeElement.querySelector('.packaging-entry input').getAttribute('aria-describedby')).toContain('packaging-help-1');
    fixture.componentInstance.updatePackagingQuantity('1', 'delivered', { target: Object.assign(document.createElement('input'), { value: '14' }) } as unknown as Event);
    fixture.componentInstance.updatePackagingQuantity('1', 'returned', { target: Object.assign(document.createElement('input'), { value: '17' }) } as unknown as Event);
    fixture.componentInstance.confirmDelivered();
    expect(api.markDelivered).toHaveBeenCalledOnceWith('3466', '2026-09-07T10:00:00Z', [
      { packagingTypeId: '1', deliveredQuantity: 14, returnedQuantity: 17 },
      { packagingTypeId: '2', deliveredQuantity: 0, returnedQuantity: 0 },
    ]);
  });
  it('blocks Company confirmation when packaging types cannot be loaded', () => {
    const delivering = { ...detail(), status: 'DELIVERY', companyId: '9007199254740993', customerType: 'COMPANY' as const };
    api.getOrder.and.returnValue(of(delivering));
    packagingApi.listActive.and.returnValue(throwError(() => new HttpErrorResponse({ status: 500 })));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.requestDelivered({ currentTarget: document.createElement('button') } as unknown as Event);
    fixture.detectChanges();
    const confirm = ([...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[])
      .find((button) => button.textContent?.trim() === 'Confirmer')!;
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger les emballages consignés. Réessayez.');
    expect(confirm.disabled).toBeTrue();
    fixture.componentInstance.confirmDelivered();
    expect(api.markDelivered).not.toHaveBeenCalled();
  });
  it('accepts only non-negative safe integer packaging quantities', () => {
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    expect(fixture.componentInstance.packagingQuantityInvalid('0')).toBeFalse();
    expect(fixture.componentInstance.packagingQuantityInvalid('1')).toBeFalse();
    expect(fixture.componentInstance.packagingQuantityInvalid('9007199254740991')).toBeFalse();
    for (const invalid of ['-1', '1.5', '01', '9007199254740992']) {
      expect(fixture.componentInstance.packagingQuantityInvalid(invalid)).toBeTrue();
    }
  });
  it('cancels delivered confirmation, restores focus and reloads stale state', fakeAsync(() => {
    const delivering = { ...detail(), status: 'DELIVERY' };
    api.getOrder.and.returnValues(of(delivering), of({ ...delivering, status: 'DELIVERED' }));
    api.markDelivered.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'stale_order' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const trigger = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.includes('Marquer comme livrée'))!;
    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.cancelDelivered();
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);

    trigger.click();
    fixture.detectChanges();
    fixture.nativeElement
      .querySelector('[role="alertdialog"]')
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);

    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.confirmDelivered();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain(
      'Cette commande a été modifiée entre-temps.',
    );
  }));
  it('shows controlled delivered state and generic errors', () => {
    const delivering = { ...detail(), status: 'DELIVERY' };
    api.getOrder.and.returnValues(of(delivering), of({ ...delivering, status: 'DELIVERED' }));
    api.markDelivered.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'invalid_state' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.requestDelivered({
      currentTarget: document.createElement('button'),
    } as unknown as Event);
    fixture.componentInstance.confirmDelivered();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Cette commande ne peut pas être marquée comme livrée.',
    );

    api.getOrder.and.returnValue(of(delivering));
    api.markDelivered.and.returnValue(throwError(() => new HttpErrorResponse({ status: 500 })));
    fixture.componentInstance.retry();
    fixture.componentInstance.requestDelivered({
      currentTarget: document.createElement('button'),
    } as unknown as Event);
    fixture.componentInstance.confirmDelivered();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Impossible de confirmer la livraison. Réessayez.',
    );
  });
  it('opens update and remove dialogs, closes with Escape and restores focus', fakeAsync(() => {
    api.getOrder.and.returnValue(of(detail()));
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    const buttons = [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[];
    const update = buttons.find((button) => button.textContent?.includes('Modifier la quantité'))!;
    update.focus();
    update.click();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]').textContent).toContain(
      'Quantité actuelle',
    );
    expect(fixture.nativeElement.querySelector('[role="dialog"]').textContent).toContain(
      'Quantité actuelle : 5',
    );
    fixture.nativeElement
      .querySelector('[role="dialog"]')
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(update);
    const remove = (
      [...fixture.nativeElement.querySelectorAll('button')] as HTMLButtonElement[]
    ).find((button) => button.textContent?.trim() === 'Retirer')!;
    remove.click();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alertdialog"]').textContent).toContain(
      'Retirer ce produit',
    );
  }));
  it('reloads and exposes a controlled message after a stale edit', () => {
    api.getOrder.and.returnValues(
      of(detail()),
      of({ ...detail(), updatedAt: '2026-09-07T10:01:00Z' }),
    );
    api.updateOrderItem.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { error: { code: 'stale_order' } } }),
      ),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.openUpdate(detail().items[0], {
      currentTarget: document.createElement('button'),
    } as unknown as Event);
    fixture.componentInstance.quantity.setValue('5');
    fixture.componentInstance.submitUpdate();
    fixture.detectChanges();
    expect(api.getOrder).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain(
      'Cette commande a été modifiée entre-temps.',
    );
  });
  it('distinguishes not found and supports retry after an internal error', () => {
    api.getOrder.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500 })),
      of(detail()),
    );
    const fixture = TestBed.createComponent(AdminOrderDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger la commande.');
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('FS-20260907-BH47VY');
    api.getOrder.and.returnValue(throwError(() => new HttpErrorResponse({ status: 404 })));
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Commande introuvable');
  });
});

function detail(): AdminOrderDetail {
  return {
    id: '3466',
    orderNumber: 'FS-20260907-BH47VY',
    customerUserId: '1',
    companyId: null,
    createdByUserId: '1',
    customerType: 'INDIVIDUAL',
    status: 'PENDING',
    paymentMode: 'DELIVERY',
    paymentStatus: 'PENDING',
    plannedDeliveryDate: '2026-09-08',
    customer: { number: null, name: 'Client Individual Dev', email: null, phone: null },
    deliveryAddress: {
      address: 'Rue Exemple 1',
      postal_code: '1000',
      locality: 'Lausanne',
      country: 'CH',
    },
    totals: {
      total_ht_exact_cents: '6060.000',
      total_ht_cents: '6060',
      total_vat_cents: '491',
      cash_rounding_cents: '0',
      total_ttc_cents: '6551',
      total_ttc_rounding_policy: 'CENT',
    },
    createdAt: new Date('2026-09-07T10:00:00Z'),
    updatedAt: '2026-09-07T10:00:00Z',
    items: [
      {
        id: '2',
        product_id: '70',
        product_reference: 'REF',
        product_name: 'Produit A',
        product_detail: null,
        product_origin: null,
        product_unit: 'KG',
        quantity: '5.000',
        unit_price_cents: 1212,
        vat_rate: '8.10',
        line_ht_exact_cents: '6060.000',
        line_total_cents: '6060',
        created_at: '2026-09-07T10:00:00Z',
      },
    ],
    events: [
      {
        id: '3',
        event_type: 'CREATED',
        created_by_user_id: '1',
        created_at: '2026-09-07T10:00:00Z',
        item: null,
      },
    ],
  };
}

function productsApiResult() {
  return productOption('77', 'Produit B', '3');
}

function productOption(id: string, name: string, stockQuantity: string | null, unit = 'PIECE', active = true) {
  return { id, reference: `REF-${id}`, name, priceCents: 500, unit, active, stockQuantity };
}

function invoiceFixture(): AdminInvoice {
  return {
    id: '8',
    invoice_number: 'INV-20260908-A1B2C3',
    order_id: '3466',
    order_number: 'FS-20260907-BH47VY',
    invoice_date: '2026-09-08',
    issued_at: '2026-09-07T22:30:00Z',
    seller: {
      legal_name: 'FOODSHOP SARL',
      address: 'Rue 1',
      postal_code: '1800',
      locality: 'Vevey',
      country: 'Suisse',
      uid: null,
      vat_number: null,
      email: 'info@foodshop.ch',
      phone: '021',
      has_logo: false,
      logo_url: null,
    },
    customer: { number: null, name: 'Client Individual Dev', email: null, phone: null },
    billing_address: {
      address: 'Rue Exemple 1',
      postal_code: '1000',
      locality: 'Lausanne',
      country: 'CH',
    },
    payment_mode: 'DELIVERY',
    payment_status: 'PENDING',
    items: [],
    vat_summaries: [],
    totals: { total_ht_cents: '6060', total_vat_cents: '491', cash_rounding_cents: '0', total_ttc_cents: '6551', credit_applied_cents: '0', amount_due_cents: '6551', total_ttc_rounding_policy: 'CENT' },
    has_pdf: false,
    pdf_status: 'READY_TO_GENERATE',
  };
}

function orderItemEvent(
  id: string,
  eventType: 'ITEM_ADDED' | 'ITEM_UPDATED' | 'ITEM_REMOVED',
  quantityBefore: string | null,
  quantityAfter: string | null,
) {
  return {
    id,
    event_type: eventType,
    created_by_user_id: '9',
    created_at: '2026-09-07T11:00:00Z',
    item: {
      orderItemId: '9007199254740993',
      productId: '9007199254740994',
      reference: 'REF-SNAPSHOT',
      name: 'Produit snapshot',
      quantityBefore,
      quantityAfter,
    },
  };
}
