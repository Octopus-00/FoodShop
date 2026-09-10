import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { BehaviorSubject, of, Subject, throwError } from 'rxjs';

import { AuthSessionCoordinator } from '../../../../../core/auth/auth-session-coordinator';
import { SessionState } from '../../../../../core/session/session-state';
import { ClientOrdersApiService } from '../../data-access/client-orders-api.service';
import { ClientOrderPage } from '../../models/client-orders.models';
import { ShopContextService } from '../../../state/shop-context';
import { ClientOrderListPage } from './client-order-list';

describe('ClientOrderListPage', () => {
  let api: jasmine.SpyObj<ClientOrdersApiService>;
  let query: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
  let shopContext: jasmine.SpyObj<ShopContextService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ClientOrdersApiService>('ClientOrdersApiService', ['listOrders']);
    query = new BehaviorSubject(convertToParamMap({}));
    shopContext = jasmine.createSpyObj<ShopContextService>('ShopContextService', ['reset']);
    await TestBed.configureTestingModule({
      imports: [ClientOrderListPage],
      providers: [
        provideRouter([]),
        { provide: ClientOrdersApiService, useValue: api },
        { provide: ActivatedRoute, useValue: { queryParamMap: query, snapshot: {} } },
        { provide: ShopContextService, useValue: shopContext },
        {
          provide: AuthSessionCoordinator,
          useValue: jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']),
        },
      ],
    }).compileComponents();
    TestBed.inject(SessionState).setAuthenticated({
      userId: '42', email: 'client@example.invalid', role: 'USER', customerType: 'INDIVIDUAL',
    });
  });

  it('shows loading, then exact order data and named pagination', () => {
    const response = new Subject<ClientOrderPage>();
    api.listOrders.and.returnValue(response);
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement de vos commandes');

    response.next(page([summary('9007199254740993', 'CANCELLED')]));
    fixture.detectChanges();

    expect(api.listOrders).toHaveBeenCalledWith(1, 40);
    expect(fixture.nativeElement.textContent).toContain('FS-48B');
    expect(fixture.nativeElement.textContent).toContain('Annulée');
    expect(fixture.nativeElement.textContent).toContain('CHF 65.51');
    expect(fixture.nativeElement.querySelector('nav[aria-label="Pagination des commandes"]')).toBeTruthy();
    expect(linkTo(fixture.nativeElement, '/shop/orders/9007199254740993')).toBeTruthy();
  });

  it('shows the empty state with a catalogue action for a customer', () => {
    api.listOrders.and.returnValue(of(page([])));
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("Vous n'avez aucune commande pour le moment.");
    expect(linkTo(fixture.nativeElement, '/shop')).toBeTruthy();
  });

  it('shows an error and retries', () => {
    api.listOrders.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500 })),
      of(page([summary('1', 'PENDING')])),
    );
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger vos commandes.');

    buttonWithText(fixture.nativeElement, 'Réessayer').click();
    fixture.detectChanges();
    expect(api.listOrders).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Commande reçue');
  });

  it('normalizes an invalid page and paginates through the URL', async () => {
    api.listOrders.and.returnValue(of({ ...page([summary('1', 'PENDING')]), total: '41' }));
    query.next(convertToParamMap({ page: '01' }));
    const router = TestBed.inject(Router);
    spyOn(router, 'navigate').and.resolveTo(true);
    const fixture = TestBed.createComponent(ClientOrderListPage);
    fixture.detectChanges();
    expect(api.listOrders).toHaveBeenCalledWith(1, 40);

    buttonWithText(fixture.nativeElement, 'Suivante').click();
    await fixture.whenStable();
    expect(router.navigate).toHaveBeenCalledWith([], jasmine.objectContaining({ queryParams: { page: 2 } }));
  });
});

function summary(id: string, status: 'PENDING' | 'CANCELLED') {
  return { id, orderNumber: 'FS-48B', createdAt: new Date('2026-09-08T10:00:00Z'), plannedDeliveryDate: '2026-09-10', status, paymentMode: 'DELIVERY' as const, paymentStatus: 'PENDING' as const, totalTtcCents: '6551' };
}

function page(items: ReturnType<typeof summary>[]): ClientOrderPage {
  return { items, page: 1, limit: 40, total: String(items.length) };
}

function linkTo(root: HTMLElement, href: string): HTMLAnchorElement | undefined {
  return [...root.querySelectorAll('a')].find((link) => link.getAttribute('href') === href);
}

function buttonWithText(root: HTMLElement, text: string): HTMLButtonElement {
  const button = [...root.querySelectorAll('button')].find((candidate) => candidate.textContent?.includes(text));
  if (!button) throw new Error(`button not found: ${text}`);
  return button;
}
