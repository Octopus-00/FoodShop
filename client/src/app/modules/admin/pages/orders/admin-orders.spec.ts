import { HttpErrorResponse } from '@angular/common/http';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { of, Subject, throwError } from 'rxjs';

import { AdminOrdersCursorPage } from '../../data-access/admin-orders-api.models';
import { AdminOrdersApiService } from '../../data-access/admin-orders-api.service';
import { periodRange, zurichToday } from './admin-orders-date';
import { AdminOrdersPage } from './admin-orders';

@Component({ template: '' })
class DetailStub {}

// RouterTestingHarness exercises URL-driven filters and cursors through the real route configuration rather than calling page methods directly.
describe('AdminOrdersPage cursor listing', () => {
  let api: jasmine.SpyObj<AdminOrdersApiService>;
  let harness: RouterTestingHarness;
  let router: Router;

  beforeEach(async () => {
    api = jasmine.createSpyObj<AdminOrdersApiService>('AdminOrdersApiService', ['list', 'listCursor']);
    api.listCursor.and.returnValue(of(cursorPage()));
    await TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'admin/orders', component: AdminOrdersPage },
          { path: 'admin/orders/:id', component: DetailStub },
        ]),
        { provide: AdminOrdersApiService, useValue: api },
      ],
    }).compileComponents();
    router = TestBed.inject(Router);
    harness = await RouterTestingHarness.create();
  });

  async function open(url = '/admin/orders'): Promise<AdminOrdersPage> {
    const page = await harness.navigateByUrl(url, AdminOrdersPage);
    harness.detectChanges();
    return page;
  }

  it('defaults to cursor mode, 40 items and the last 30 Zurich civil days', async () => {
    const page = await open();
    const range = periodRange('30d', zurichToday())!;
    expect(api.listCursor).toHaveBeenCalledWith({
      limit: 40, createdFrom: range.from, createdTo: range.to,
    });
    expect(api.list).not.toHaveBeenCalled();
    expect(router.url).toBe('/admin/orders');
    expect(harness.routeNativeElement?.textContent).toContain('1 commande(s) affichée(s) sur cette page');
    expect(harness.routeNativeElement?.textContent).not.toContain('Page 1');
    expect(page.items()[0].customerType).toBe('INDIVIDUAL');
  });

  it('loads Pending across every date while preserving the All period in the URL', async () => {
    await open('/admin/orders?view=pending&period=custom&created_from=2026-01-01&created_to=2026-02-01');
    expect(api.listCursor).toHaveBeenCalledWith({ limit: 40, status: 'PENDING' });
    expect(router.url).toContain('created_from=2026-01-01');
    expect(harness.routeNativeElement?.textContent).toContain('Toutes les dates de création');
  });

  it('maps customer type, search and custom dates and keeps them in a detail link', async () => {
    await open('/admin/orders?q=FS-2026&customer_type=COMPANY&period=custom&created_from=2026-09-01&created_to=2026-09-19');
    expect(api.listCursor).toHaveBeenCalledWith({
      limit: 40, q: 'FS-2026', customerType: 'COMPANY',
      createdFrom: '2026-09-01', createdTo: '2026-09-19',
    });
    const link = harness.routeNativeElement?.querySelector('a[href^="/admin/orders/1?"]') as HTMLAnchorElement;
    expect(link).toBeTruthy();
    expect(link.getAttribute('href')).toContain('customer_type=COMPANY');
    expect(link.getAttribute('href')).toContain('created_from=2026-09-01');
  });

  it('maps both customer types and omits the filter for Tous', async () => {
    const page = await open();
    page.selectCustomerType('INDIVIDUAL');
    await harness.fixture.whenStable();
    expect(api.listCursor).toHaveBeenCalledWith(jasmine.objectContaining({ customerType: 'INDIVIDUAL' }));
    page.selectCustomerType('COMPANY');
    await harness.fixture.whenStable();
    expect(api.listCursor).toHaveBeenCalledWith(jasmine.objectContaining({ customerType: 'COMPANY' }));
    page.selectCustomerType('');
    await harness.fixture.whenStable();
    expect(router.url).not.toContain('customer_type');
    expect(api.listCursor.calls.mostRecent().args[0].customerType).toBeUndefined();
  });

  it('debounces search, rejects one or over 100 Unicode characters and clears immediately', async () => {
    const page = await open();
    const initialCalls = api.listCursor.calls.count();
    page.search.setValue('x');
    harness.detectChanges();
    expect(harness.routeNativeElement?.textContent).toContain('Saisissez au moins 2 caractères.');
    await new Promise((resolve) => setTimeout(resolve, 320));
    expect(api.listCursor.calls.count()).toBe(initialCalls);
    page.search.setValue('AB');
    await new Promise((resolve) => setTimeout(resolve, 320));
    await harness.fixture.whenStable();
    expect(api.listCursor.calls.mostRecent().args[0].q).toBe('AB');
    expect(router.url).toContain('q=AB');
    page.search.setValue('😀'.repeat(101));
    await new Promise((resolve) => setTimeout(resolve, 320));
    expect(api.listCursor.calls.mostRecent().args[0].q).toBe('AB');
    page.search.setValue('😀'.repeat(100));
    await new Promise((resolve) => setTimeout(resolve, 320));
    await harness.fixture.whenStable();
    expect(api.listCursor.calls.mostRecent().args[0].q).toBe('😀'.repeat(100));
    page.search.setValue('');
    await harness.fixture.whenStable();
    expect(router.url).not.toContain('q=');
    expect(api.listCursor.calls.mostRecent().args[0].q).toBeUndefined();
  });

  it('keeps a custom period dormant in Pending and restores it in All', async () => {
    const page = await open('/admin/orders?period=custom&created_from=2026-01-01&created_to=2026-02-01');
    page.selectView('pending');
    await harness.fixture.whenStable();
    expect(router.url).toContain('period=custom');
    expect(api.listCursor.calls.mostRecent().args[0]).toEqual({ limit: 40, status: 'PENDING' });
    page.selectView('all');
    await harness.fixture.whenStable();
    expect(api.listCursor.calls.mostRecent().args[0]).toEqual({
      limit: 40, createdFrom: '2026-01-01', createdTo: '2026-02-01',
    });
  });

  it('uses next and previous cursors without a page number', async () => {
    api.listCursor.and.returnValues(of(cursorPage('next-one')), of(cursorPage(null, 'previous-one')), of(cursorPage('next-one')));
    const page = await open();
    page.next();
    await harness.fixture.whenStable();
    harness.detectChanges();
    expect(router.url).toContain('cursor=next-one');
    expect(api.listCursor).toHaveBeenCalledWith(jasmine.objectContaining({ cursor: 'next-one' }));
    page.previous();
    await harness.fixture.whenStable();
    harness.detectChanges();
    expect(api.listCursor).toHaveBeenCalledWith(jasmine.objectContaining({ cursor: 'previous-one' }));
  });

  it('keeps prior rows during loading and disables pagination', async () => {
    const pending = new Subject<AdminOrdersCursorPage>();
    api.listCursor.and.returnValues(of(cursorPage('next-one')), pending);
    const page = await open();
    page.next();
    await harness.fixture.whenStable();
    harness.detectChanges();
    expect(page.loading()).toBeTrue();
    expect(harness.routeNativeElement?.textContent).toContain('FS-20260919-ABC123');
    expect(harness.routeNativeElement?.querySelector('[aria-busy="true"]')).toBeTruthy();
    const buttons = harness.routeNativeElement?.querySelectorAll('.pagination button');
    expect((buttons?.[0] as HTMLButtonElement).disabled).toBeTrue();
    expect((buttons?.[1] as HTMLButtonElement).disabled).toBeTrue();
    pending.next(cursorPage());
    pending.complete();
    harness.detectChanges();
    expect(page.loading()).toBeFalse();
  });

  it('removes cursor on filter change and restores state from a previous URL', async () => {
    const page = await open('/admin/orders?cursor=opaque');
    page.selectCustomerType('COMPANY');
    await harness.fixture.whenStable();
    expect(router.url).toContain('customer_type=COMPANY');
    expect(router.url).not.toContain('cursor=');
    await router.navigateByUrl('/admin/orders?view=pending');
    await router.navigateByUrl('/admin/orders?customer_type=COMPANY');
    harness.detectChanges();
    expect(page.state().customerType).toBe('COMPANY');
  });

  it('normalizes invalid URL parameters before requesting', async () => {
    await open('/admin/orders?view=wrong&customer_type=EMPLOYEE&period=wrong&q=x&extra=ignored');
    await harness.fixture.whenStable();
    harness.detectChanges();
    expect(router.url).toBe('/admin/orders');
    expect(api.listCursor).toHaveBeenCalledWith(jasmine.objectContaining({ limit: 40 }));
    expect(api.listCursor).not.toHaveBeenCalledWith(jasmine.objectContaining({ q: 'x' }));
  });

  it('blocks invalid custom ranges without sending HTTP', async () => {
    const page = await open('/admin/orders?period=custom&created_from=2026-09-20&created_to=2026-09-19');
    expect(api.listCursor).not.toHaveBeenCalled();
    expect(page.customError()).toContain('précéder');
    expect(harness.routeNativeElement?.textContent).toContain('La date « Du »');
  });

  it('recovers once from cursor 400 and leaves a second 400 visible', async () => {
    api.listCursor.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 400 })),
      throwError(() => new HttpErrorResponse({ status: 400 })),
    );
    const page = await open('/admin/orders?cursor=bad');
    await harness.fixture.whenStable();
    harness.detectChanges();
    expect(router.url).toBe('/admin/orders');
    expect(api.listCursor).toHaveBeenCalledTimes(2);
    expect(page.error()).toBeTrue();
  });

  it('cancels stale responses when URL filters change', async () => {
    const first = new Subject<AdminOrdersCursorPage>();
    const second = new Subject<AdminOrdersCursorPage>();
    api.listCursor.and.returnValues(first, second);
    const page = await open();
    await router.navigateByUrl('/admin/orders?customer_type=COMPANY');
    second.next(cursorPage());
    second.complete();
    first.next({ ...cursorPage(), items: [{ ...cursorPage().items[0], orderNumber: 'STALE' }] });
    first.complete();
    harness.detectChanges();
    expect(page.items()[0].orderNumber).not.toBe('STALE');
    expect(page.loading()).toBeFalse();
  });

  it('keeps only the latest debounced search response', async () => {
    const first = new Subject<AdminOrdersCursorPage>();
    const second = new Subject<AdminOrdersCursorPage>();
    api.listCursor.and.returnValues(of(cursorPage()), first, second);
    const page = await open();
    page.search.setValue('Alpha');
    await new Promise((resolve) => setTimeout(resolve, 320));
    await harness.fixture.whenStable();
    page.search.setValue('Bravo');
    await new Promise((resolve) => setTimeout(resolve, 320));
    await harness.fixture.whenStable();
    second.next({ ...cursorPage(), items: [{ ...cursorPage().items[0], orderNumber: 'BRAVO' }] });
    first.next({ ...cursorPage(), items: [{ ...cursorPage().items[0], orderNumber: 'ALPHA' }] });
    harness.detectChanges();
    expect(page.items()[0].orderNumber).toBe('BRAVO');
    expect(router.url).toContain('q=Bravo');
  });

  it('shows Pending, filtered and global empty states plus neutral retry', async () => {
    api.listCursor.and.returnValues(
      of({ ...cursorPage(), items: [] }),
      of({ ...cursorPage(), items: [] }),
      of({ ...cursorPage(), items: [] }),
      throwError(() => new Error('SQL detail')),
      of(cursorPage()),
    );
    const page = await open('/admin/orders?view=pending');
    expect(harness.routeNativeElement?.textContent).toContain('Aucune commande à traiter.');
    await router.navigateByUrl('/admin/orders');
    harness.detectChanges();
    expect(harness.routeNativeElement?.textContent).toContain('Aucune commande ne correspond aux filtres.');
    await router.navigateByUrl('/admin/orders?period=all');
    harness.detectChanges();
    expect(harness.routeNativeElement?.textContent).toContain('Aucune commande.');
    await router.navigateByUrl('/admin/orders?period=today');
    harness.detectChanges();
    expect(harness.routeNativeElement?.textContent).toContain('Impossible de charger les commandes.');
    expect(harness.routeNativeElement?.textContent).not.toContain('SQL detail');
    page.retry();
    harness.detectChanges();
    expect(page.items().length).toBe(1);
  });

  it('resets a filtered empty view to the short default URL', async () => {
    api.listCursor.and.returnValue(of({ ...cursorPage(), items: [] }));
    const page = await open('/admin/orders?view=pending&q=Client&customer_type=COMPANY');
    page.reset();
    await harness.fixture.whenStable();
    expect(router.url).toBe('/admin/orders');
    expect(page.state().view).toBe('all');
    expect(page.state().q).toBe('');
    expect(page.state().customerType).toBeNull();
    expect(page.state().cursor).toBeNull();
  });

  it('renders creation time explicitly in Zurich and retains responsive table labels', async () => {
    await open();
    expect(harness.routeNativeElement?.textContent).toContain('19.09.2026 12:00');
    expect(harness.routeNativeElement?.querySelector('td[data-label="Commande"]')).toBeTruthy();
    expect(harness.routeNativeElement?.querySelector('td[data-label="Statut"] .status.pending')?.textContent).toContain('À traiter');
    expect([...harness.routeNativeElement!.querySelectorAll('th[scope="col"]')].length).toBe(8);
    expect(harness.routeNativeElement?.querySelector('.page-header .intro')?.textContent).toContain('FoodShop');
    expect(harness.routeNativeElement?.querySelector('.view-filter button[aria-pressed="true"]')?.textContent).toContain('Toutes');
    expect(harness.routeNativeElement?.querySelector('[aria-busy="false"]')).toBeTruthy();
  });
});

function cursorPage(next: string | null = null, previous: string | null = null): AdminOrdersCursorPage {
  return {
    items: [{
      id: '1', orderNumber: 'FS-20260919-ABC123', customerType: 'INDIVIDUAL',
      customerDisplayName: 'Client Test', companyName: null, status: 'PENDING',
      paymentMode: 'DELIVERY', paymentStatus: 'PENDING', totalTtcCents: '6551',
      createdAt: new Date('2026-09-19T10:00:00Z'), plannedDeliveryDate: '2026-09-20',
    }],
    limit: 40, nextCursor: next, previousCursor: previous,
    hasNext: next !== null, hasPrevious: previous !== null,
  };
}
