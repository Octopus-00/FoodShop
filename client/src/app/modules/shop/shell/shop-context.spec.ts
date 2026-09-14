import { TestBed } from '@angular/core/testing';
import { of, Subject } from 'rxjs';

import { AuthIdentity } from '../../../core/auth/auth.models';
import { SessionState } from '../../../core/session/session-state';
import { CART_LOCAL_STORAGE } from '../data-access/cart-storage';
import { EmployeeCompaniesApiService } from '../data-access/employee-companies-api.service';
import { EmployeeCompany } from '../data-access/employee-companies-api.models';
import { CatalogProduct } from '../models/catalog.models';
import { CartState } from '../state/cart-state';
import { ShopContextService } from './shop-context';

describe('ShopContextService', () => {
  let api: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let session: SessionState;
  let cart: CartState;
  let context: ShopContextService;
  let storage: MemoryStorage;

  beforeEach(() => {
    api = jasmine.createSpyObj<EmployeeCompaniesApiService>('EmployeeCompaniesApiService', [
      'listEmployeeCompanies',
    ]);
    storage = new MemoryStorage();
    TestBed.configureTestingModule({
      providers: [
        { provide: EmployeeCompaniesApiService, useValue: api },
        { provide: CART_LOCAL_STORAGE, useValue: storage },
      ],
    });
    session = TestBed.inject(SessionState);
    cart = TestBed.inject(CartState);
    context = TestBed.inject(ShopContextService);
    session.setAuthenticated(employee('42'));
  });

  it('keeps zero Companies as a valid ready state without cart context', () => {
    api.listEmployeeCompanies.and.returnValue(completed([]));
    context.initialize();

    expect(context.status()).toBe('ready');
    expect(context.companies()).toEqual([]);
    expect(context.selectedCompanyId()).toBeNull();
    expect(cart.activeCompanyId()).toBeNull();
  });

  it('automatically selects the single accessible Company explicitly', () => {
    api.listEmployeeCompanies.and.returnValue(completed([company('9007199254740993', 'A')]));
    context.initialize();

    expect(context.selectedCompanyId()).toBe('9007199254740993');
    expect(context.selectedCompany()?.name).toBe('A');
    expect(cart.activeCompanyId()).toBe('9007199254740993');
  });

  it('requires an explicit choice when several Companies are accessible', () => {
    api.listEmployeeCompanies.and.returnValue(
      completed([company('10', 'A'), company('20', 'B')]),
    );
    context.initialize();

    expect(context.selectedCompanyId()).toBeNull();
    expect(context.selectCompany('20')).toBeTrue();
    expect(context.selectedCompany()?.name).toBe('B');
    expect(cart.activeCompanyId()).toBe('20');
  });

  it('keeps a distinct non-empty cart for every selected Company', () => {
    api.listEmployeeCompanies.and.returnValue(
      completed([company('10', 'A'), company('20', 'B')]),
    );
    context.initialize();
    context.selectCompany('10');
    cart.setQuantity(product('1'), '2');

    context.selectCompany('20');
    expect(cart.isEmpty()).toBeTrue();
    cart.setQuantity(product('2'), '3');

    context.selectCompany('10');
    expect(cart.lines().map((line) => `${line.productId}:${line.quantity}`)).toEqual(['1:2']);
    context.selectCompany('20');
    expect(cart.lines().map((line) => `${line.productId}:${line.quantity}`)).toEqual(['2:3']);
  });

  it('rejects a stale or malformed Company selection', () => {
    api.listEmployeeCompanies.and.returnValue(completed([company('10', 'A')]));
    context.initialize();

    expect(context.selectCompany('20')).toBeFalse();
    expect(context.selectCompany('01')).toBeFalse();
    expect(context.selectedCompanyId()).toBe('10');
  });

  it('removes a stale selection on refresh without deleting its saved cart', () => {
    api.listEmployeeCompanies.and.returnValues(
      completed([company('10', 'A'), company('20', 'B')]),
      completed([company('20', 'B')]),
      completed([company('10', 'A'), company('20', 'B')]),
    );
    context.initialize();
    context.selectCompany('10');
    cart.setQuantity(product('1'), '2');

    context.refresh();
    expect(context.selectedCompanyId()).toBe('20');
    expect(cart.isEmpty()).toBeTrue();

    context.refresh();
    context.selectCompany('10');
    expect(cart.lineFor('1')?.quantity).toBe('2');
  });

  it('fails closed on a technical error and supports a later refresh', () => {
    const first = new Subject<readonly EmployeeCompany[]>();
    api.listEmployeeCompanies.and.returnValues(first, completed([company('10', 'A')]));
    context.initialize();
    expect(context.status()).toBe('loading');
    first.error(new Error('private failure'));

    expect(context.status()).toBe('error');
    expect(context.selectedCompanyId()).toBeNull();
    context.refresh();
    expect(context.status()).toBe('ready');
    expect(context.selectedCompanyId()).toBe('10');
  });

  it('resets context and ignores an old response after logout or another login', () => {
    const pending = new Subject<readonly EmployeeCompany[]>();
    api.listEmployeeCompanies.and.returnValues(pending, completed([company('20', 'B')]));
    context.initialize();
    session.setAnonymous();
    context.reset();
    pending.next([company('10', 'A')]);

    expect(context.status()).toBe('idle');
    expect(context.companies()).toEqual([]);
    session.setAuthenticated(employee('84'));
    context.initialize();
    expect(context.selectedCompanyId()).toBe('20');
  });

  it('reactively clears the selected Company when the authenticated session ends', () => {
    api.listEmployeeCompanies.and.returnValue(completed([company('10', 'A')]));
    context.initialize();
    expect(context.selectedCompanyId()).toBe('10');

    session.setAnonymous();
    TestBed.flushEffects();

    expect(context.status()).toBe('idle');
    expect(context.selectedCompanyId()).toBeNull();
    expect(cart.activeCompanyId()).toBeNull();
  });

  it('reset clears the complete context and preserves the persisted Company cart', () => {
    api.listEmployeeCompanies.and.returnValue(
      completed([company('10', 'A'), company('20', 'B')]),
    );
    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();
    cart.setQuantity(product('1'), '2');
    const persisted = storage.getItem('foodshop_cart:v1:42:company:10');
    expect(persisted).not.toBeNull();
    const detachUser = spyOn(cart, 'detachUser').and.callThrough();

    context.reset();

    expect(detachUser).toHaveBeenCalledOnceWith();
    expect(context.companies()).toEqual([]);
    expect(context.selectedCompanyId()).toBeNull();
    expect(context.selectedCompany()).toBeNull();
    expect(context.status()).toBe('idle');
    expect(cart.isEmpty()).toBeTrue();
    expect(cart.activeCompanyId()).toBeNull();
    expect(storage.getItem('foodshop_cart:v1:42:company:10')).toBe(persisted);

    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();
    expect(cart.lineFor('1')?.quantity).toBe('2');
  });

  it('reset invalidates an in-flight response while the Employee session remains authenticated', () => {
    const pending = new Subject<readonly EmployeeCompany[]>();
    api.listEmployeeCompanies.and.returnValue(pending);
    context.initialize();
    expect(context.status()).toBe('loading');

    context.reset();
    pending.next([company('10', 'A')]);

    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(employee('42'));
    expect(context.status()).toBe('idle');
    expect(context.companies()).toEqual([]);
    expect(context.selectedCompanyId()).toBeNull();
    expect(context.selectedCompany()).toBeNull();
  });

  it('does not call the Employee API for other identities', () => {
    for (const identity of [
      user('USER', 'INDIVIDUAL'),
      user('USER', 'COMPANY'),
      user('ADMIN', 'INDIVIDUAL'),
    ]) {
      session.setAuthenticated(identity);
      context.initialize();
    }
    expect(api.listEmployeeCompanies).not.toHaveBeenCalled();
  });
});

function completed(items: readonly EmployeeCompany[]) {
  return of(items);
}

function company(companyId: string, name: string): EmployeeCompany {
  return { companyId, name };
}

function employee(userId: string): AuthIdentity {
  return { userId, email: 'employee@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL' };
}

function user(role: 'USER' | 'ADMIN', customerType: 'INDIVIDUAL' | 'COMPANY'): AuthIdentity {
  return { userId: '42', email: 'user@example.invalid', role, customerType };
}

function product(id: string): CatalogProduct {
  return {
    id,
    reference: `REF-${id}`,
    name: `Produit ${id}`,
    detail: null,
    categoryId: '10',
    subcategoryId: '11',
    price: {
      normalNetCents: 450,
      effectiveNetCents: 450,
      normalGrossCents: 486,
      effectiveGrossCents: 486,
      vatRate: '8.10',
      isPromotional: false,
    },
    unit: 'KG',
    unitQuantity: null,
    unitContentValue: null,
    unitContentUnit: null,
    weightKg: null,
    origin: null,
    available: true,
    imageUrl: `/catalog/products/${id}/image`,
  };
}

class MemoryStorage implements Storage {
  private readonly values = new Map<string, string>();
  get length(): number { return this.values.size; }
  clear(): void { this.values.clear(); }
  getItem(key: string): string | null { return this.values.get(key) ?? null; }
  key(index: number): string | null { return [...this.values.keys()][index] ?? null; }
  removeItem(key: string): void { this.values.delete(key); }
  setItem(key: string, value: string): void { this.values.set(key, value); }
}
