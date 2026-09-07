import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminOrdersPage as ResultPage } from '../../data-access/admin-orders-api.models';
import { AdminOrdersApiService } from '../../data-access/admin-orders-api.service';
import { AdminOrdersPage } from './admin-orders';

describe('AdminOrdersPage', () => {
  let api: jasmine.SpyObj<AdminOrdersApiService>;
  beforeEach(async () => {
    api = jasmine.createSpyObj<AdminOrdersApiService>('AdminOrdersApiService', ['list']);
    await TestBed.configureTestingModule({
      imports: [AdminOrdersPage],
      providers: [provideRouter([]), { provide: AdminOrdersApiService, useValue: api }],
    }).compileComponents();
  });
  it('shows loading then Individual, Company, status and exact total', () => {
    const pending = new Subject<ResultPage>();
    api.list.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminOrdersPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement');
    pending.next(pageFixture());
    pending.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Particulier');
    expect(fixture.nativeElement.textContent).toContain('Entreprise');
    expect(fixture.nativeElement.textContent).toContain('À traiter');
    expect(fixture.nativeElement.textContent).toContain('65.51 CHF');
    expect(fixture.nativeElement.querySelector('a[href="/admin/orders/1"]')?.textContent).toContain(
      'Voir',
    );
  });
  it('paginates, filters, reports errors and retries to an empty state', () => {
    api.list.and.returnValues(
      of({ items: [], page: 1, limit: 40, total: '41' }),
      of({ items: [], page: 2, limit: 40, total: '41' }),
      throwError(() => new Error('SQL')),
      of({ items: [], page: 1, limit: 40, total: '0' }),
    );
    const fixture = TestBed.createComponent(AdminOrdersPage);
    fixture.detectChanges();
    fixture.componentInstance.next();
    fixture.componentInstance.selectStatus('PENDING');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger les commandes.');
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Aucune commande à traiter.');
  });
  it('shows cancellation before the technical pending payment state', () => {
    const result = pageFixture();
    api.list.and.returnValue(
      of({ ...result, items: [{ ...result.items[0], status: 'CANCELLED' }] }),
    );
    const fixture = TestBed.createComponent(AdminOrdersPage);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    expect(text).toContain('Annulée');
    expect(text).toContain('Sans paiement — commande annulée');
    expect(text).not.toContain('À la livraison · en attente');
  });
});

function pageFixture(): ResultPage {
  const base = {
    id: '1',
    orderNumber: 'FS-20260907-ABC123',
    customerType: 'INDIVIDUAL' as const,
    customerDisplayName: 'Client Test',
    companyName: null,
    status: 'PENDING',
    paymentMode: 'DELIVERY',
    paymentStatus: 'PENDING',
    totalTtcCents: '6551',
    createdAt: new Date('2026-09-07T10:00:00Z'),
    plannedDeliveryDate: '2026-09-08',
  };
  return {
    items: [base, { ...base, id: '2', customerType: 'COMPANY', companyName: 'Entreprise Test' }],
    page: 1,
    limit: 40,
    total: '2',
  };
}
