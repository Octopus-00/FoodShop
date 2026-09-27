import { TestBed } from '@angular/core/testing';
import { of, Subject } from 'rxjs';

import { AuthSessionCoordinator } from '../../../core/auth/auth-session-coordinator';
import { AuthIdentity } from '../../../core/auth/auth.models';
import { SessionState } from '../../../core/session/session-state';
import { CART_LOCAL_STORAGE } from '../data-access/cart-storage';
import { EmployeeCompaniesApiService } from '../data-access/employee-companies-api.service';
import { EmployeeCompany } from '../data-access/employee-companies-api.models';
import { CartState } from '../state/cart-state';
import { ShopContextService } from './shop-context';
import { ShopSessionCoordinator } from './shop-session-coordinator';

// Effects are flushed explicitly after session and Company transitions so assertions observe the resulting CartBinding side effect.
describe('ShopSessionCoordinator', () => {
  let api: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let auth: jasmine.SpyObj<AuthSessionCoordinator>;
  let session: SessionState;
  let cart: CartState;
  let context: ShopContextService;
  let coordinator: ShopSessionCoordinator;
  let storage: MemoryStorage;
  let attachUser: jasmine.Spy;
  let detachUser: jasmine.Spy;

  beforeEach(() => {
    api = jasmine.createSpyObj<EmployeeCompaniesApiService>('EmployeeCompaniesApiService', [
      'listEmployeeCompanies',
    ]);
    auth = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']);
    storage = new MemoryStorage();
    TestBed.configureTestingModule({
      providers: [
        { provide: AuthSessionCoordinator, useValue: auth },
        { provide: EmployeeCompaniesApiService, useValue: api },
        { provide: CART_LOCAL_STORAGE, useValue: storage },
      ],
    });
    session = TestBed.inject(SessionState);
    cart = TestBed.inject(CartState);
    context = TestBed.inject(ShopContextService);
    attachUser = spyOn(cart, 'attachUser').and.callThrough();
    detachUser = spyOn(cart, 'detachUser').and.callThrough();
    coordinator = TestBed.inject(ShopSessionCoordinator);
    TestBed.flushEffects();
    attachUser.calls.reset();
    detachUser.calls.reset();
  });

  it('attaches a USER Individual cart to the exact user ID', () => {
    session.setAuthenticated(identity('9007199254740993'));
    TestBed.flushEffects();

    expect(attachUser).toHaveBeenCalledOnceWith('9007199254740993');
    expect(cart.activeCompanyId()).toBeNull();
  });

  it('attaches a USER Company main account without a Company context', () => {
    session.setAuthenticated(companyIdentity('9007199254740993'));
    TestBed.flushEffects();

    expect(attachUser).toHaveBeenCalledOnceWith('9007199254740993');
    expect(cart.activeCompanyId()).toBeNull();
  });

  it('attaches an ADMIN to its standard user cart', () => {
    session.setAuthenticated({
      userId: '42', email: 'admin@example.invalid', role: 'ADMIN', customerType: 'INDIVIDUAL',
    });
    TestBed.flushEffects();

    expect(attachUser).toHaveBeenCalledOnceWith('42');
  });

  it('detaches automatically when the session becomes anonymous', () => {
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();
    cart.setQuantity(product('7'), '3');
    const persistedCart = storage.getItem('foodshop_cart:v1:42');
    detachUser.calls.reset();

    session.setAnonymous();
    TestBed.flushEffects();

    expect(detachUser).toHaveBeenCalledOnceWith();
    expect(cart.isEmpty()).toBeTrue();
    expect(storage.getItem('foodshop_cart:v1:42')).toBe(persistedCart);
  });

  it('detaches when the session becomes unknown', () => {
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();
    detachUser.calls.reset();

    session.reset();
    TestBed.flushEffects();

    expect(detachUser).toHaveBeenCalledOnceWith();
    expect(cart.isEmpty()).toBeTrue();
  });

  it('detaches an Employee with an unexpected Company classification', () => {
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();
    detachUser.calls.reset();

    session.setAuthenticated({
      userId: '42', email: 'employee@example.invalid', role: 'EMPLOYEE', customerType: 'COMPANY',
    });
    TestBed.flushEffects();

    expect(detachUser).toHaveBeenCalledOnceWith();
    expect(cart.isEmpty()).toBeTrue();
  });

  it('attaches an Employee cart to the selected Company', () => {
    initializeEmployee([company('10', 'A'), company('20', 'B')]);
    expect(context.selectCompany('20')).toBeTrue();
    TestBed.flushEffects();

    expect(attachUser).toHaveBeenCalledOnceWith('42', '20');
    expect(cart.activeCompanyId()).toBe('20');
  });

  it('does not reattach the same USER binding', () => {
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();

    coordinator.synchronizeCart();
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();

    expect(attachUser).toHaveBeenCalledOnceWith('42');
  });

  it('does not reattach the same Employee Company binding', () => {
    initializeEmployee([company('10', 'A'), company('20', 'B')]);
    expect(context.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();

    coordinator.synchronizeCart();
    expect(context.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();

    expect(attachUser).toHaveBeenCalledOnceWith('42', '10');
  });

  it('switches Employee Company carts without deleting the previous persisted cart', () => {
    initializeEmployee([company('10', 'A'), company('20', 'B')]);
    expect(context.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();
    cart.setQuantity(product('7'), '3');
    const persistedA = storage.getItem('foodshop_cart:v1:42:company:10');

    expect(context.selectCompany('20')).toBeTrue();
    TestBed.flushEffects();

    expect(cart.activeCompanyId()).toBe('20');
    expect(cart.isEmpty()).toBeTrue();
    expect(storage.getItem('foodshop_cart:v1:42:company:10')).toBe(persistedA);
  });

  it('detaches when the selected Company becomes null', () => {
    api.listEmployeeCompanies.and.returnValues(
      of([company('10', 'A'), company('20', 'B')]), of([]),
    );
    session.setAuthenticated(employee('42'));
    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();
    detachUser.calls.reset();

    context.refresh();
    TestBed.flushEffects();

    expect(context.selectedCompanyId()).toBeNull();
    expect(detachUser).toHaveBeenCalledOnceWith();
    expect(cart.isEmpty()).toBeTrue();
  });

  it('does not reattach when refresh preserves the selected Company', () => {
    api.listEmployeeCompanies.and.returnValues(
      of([company('10', 'A'), company('20', 'B')]),
      of([company('10', 'A'), company('20', 'B')]),
    );
    session.setAuthenticated(employee('42'));
    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();

    context.refresh();
    TestBed.flushEffects();

    expect(context.selectedCompanyId()).toBe('10');
    expect(attachUser).toHaveBeenCalledOnceWith('42', '10');
  });

  it('attaches the replacement when the selected Company disappears', () => {
    api.listEmployeeCompanies.and.returnValues(
      of([company('10', 'A'), company('20', 'B')]), of([company('20', 'B')]),
    );
    session.setAuthenticated(employee('42'));
    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();

    context.refresh();
    TestBed.flushEffects();

    expect(context.selectedCompanyId()).toBe('20');
    expect(cart.activeCompanyId()).toBe('20');
    expect(attachUser.calls.allArgs()).toEqual([['42', '10'], ['42', '20']]);
  });

  it('detaches when the selected Company disappears without a replacement', () => {
    api.listEmployeeCompanies.and.returnValues(
      of([company('10', 'A'), company('20', 'B')]),
      of([company('20', 'B'), company('30', 'C')]),
    );
    session.setAuthenticated(employee('42'));
    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();
    TestBed.flushEffects();
    detachUser.calls.reset();

    context.refresh();
    TestBed.flushEffects();

    expect(context.selectedCompanyId()).toBeNull();
    expect(detachUser).toHaveBeenCalledOnceWith();
    expect(cart.isEmpty()).toBeTrue();
  });

  it('switches authenticated users automatically without exposing or deleting their carts', () => {
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();
    cart.setQuantity(product('7'), '3');
    const persistedA = storage.getItem('foodshop_cart:v1:42');

    session.setAuthenticated(identity('84'));
    TestBed.flushEffects();
    expect(cart.isEmpty()).toBeTrue();
    expect(storage.getItem('foodshop_cart:v1:42')).toBe(persistedA);
    cart.setQuantity(product('8'), '5');

    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();
    expect(cart.lineFor('7')?.quantity).toBe('3');
    expect(cart.lineFor('8')).toBeNull();
  });

  it('detaches automatically when an authenticated session ends', () => {
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();
    detachUser.calls.reset();

    session.setAnonymous();
    TestBed.flushEffects();

    expect(detachUser).toHaveBeenCalledOnceWith();
    expect(cart.isEmpty()).toBeTrue();
  });

  it('resets context once and detaches once synchronously after logout succeeds', () => {
    const response = new Subject<void>();
    let succeeded = false;
    auth.logout.and.returnValue(response);
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();
    cart.setQuantity(product('7'), '3');
    const reset = spyOn(context, 'reset').and.callThrough();
    detachUser.calls.reset();

    coordinator.logout().subscribe(() => (succeeded = true));
    session.setAnonymous();
    response.next();

    expect(reset).toHaveBeenCalledOnceWith();
    expect(detachUser).toHaveBeenCalledOnceWith();
    expect(succeeded).toBeTrue();
    TestBed.flushEffects();
    expect(detachUser).toHaveBeenCalledTimes(1);
  });

  it('does not reset context or detach again when logout fails', () => {
    const response = new Subject<void>();
    const failure = new Error('logout failed');
    let receivedError: unknown;
    auth.logout.and.returnValue(response);
    session.setAuthenticated(identity('42'));
    TestBed.flushEffects();
    cart.setQuantity(product('7'), '3');
    const reset = spyOn(context, 'reset').and.callThrough();
    detachUser.calls.reset();

    coordinator.logout().subscribe({ error: (error: unknown) => (receivedError = error) });
    response.error(failure);

    expect(receivedError).toBe(failure);
    expect(reset).not.toHaveBeenCalled();
    expect(detachUser).not.toHaveBeenCalled();
    expect(cart.isEmpty()).toBeFalse();
  });

  function initializeEmployee(companies: readonly EmployeeCompany[]): void {
    api.listEmployeeCompanies.and.returnValue(of(companies));
    session.setAuthenticated(employee('42'));
    context.initialize();
  }
});

function identity(userId: string): AuthIdentity {
  return { userId, email: 'user@example.invalid', role: 'USER', customerType: 'INDIVIDUAL' };
}

function companyIdentity(userId: string): AuthIdentity {
  return { userId, email: 'company@example.invalid', role: 'USER', customerType: 'COMPANY' };
}

function employee(userId: string): AuthIdentity {
  return { userId, email: 'employee@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL' };
}

function company(companyId: string, name: string): EmployeeCompany {
  return { companyId, name };
}

function product(id: string) {
  return {
    id, reference: `REF-${id}`, name: `Produit ${id}`, detail: null,
    categoryId: '10', subcategoryId: '11',
    price: {
      normalNetCents: 500, effectiveNetCents: 450, normalGrossCents: 540,
      effectiveGrossCents: 486, vatRate: '8.10', isPromotional: true,
    },
    unit: 'KG' as const, unitQuantity: null, unitContentValue: null,
    unitContentUnit: null, weightKg: '1.000', origin: null, available: true,
    imageUrl: `/catalog/products/${id}/image`,
    hasImage: false,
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
