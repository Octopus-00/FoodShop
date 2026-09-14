import { TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';

import { AuthSessionCoordinator } from '../../../core/auth/auth-session-coordinator';
import { AuthIdentity } from '../../../core/auth/auth.models';
import { SessionState } from '../../../core/session/session-state';
import { CART_LOCAL_STORAGE } from '../data-access/cart-storage';
import { CartState } from '../state/cart-state';
import { ShopContextService } from './shop-context';
import { ShopSessionCoordinator } from './shop-session-coordinator';

describe('ShopSessionCoordinator', () => {
  let auth: jasmine.SpyObj<AuthSessionCoordinator>;
  let context: jasmine.SpyObj<ShopContextService>;
  let session: SessionState;
  let cart: CartState;
  let coordinator: ShopSessionCoordinator;

  beforeEach(() => {
    auth = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']);
    context = jasmine.createSpyObj<ShopContextService>('ShopContextService', ['reset']);
    TestBed.configureTestingModule({
      providers: [
        { provide: AuthSessionCoordinator, useValue: auth },
        { provide: ShopContextService, useValue: context },
        { provide: CART_LOCAL_STORAGE, useValue: new MemoryStorage() },
      ],
    });
    session = TestBed.inject(SessionState);
    cart = TestBed.inject(CartState);
    coordinator = TestBed.inject(ShopSessionCoordinator);
  });

  it('attaches the exact authenticated user ID without logging out or resetting context', () => {
    session.setAuthenticated(identity('9007199254740993'));
    coordinator.synchronizeCart();
    cart.setQuantity(product('7'), '3');
    cart.detachUser();
    cart.attachUser('9007199254740993');

    expect(cart.lineFor('7')?.quantity).toBe('3');
    expect(auth.logout).not.toHaveBeenCalled();
    expect(context.reset).not.toHaveBeenCalled();
  });

  it('detaches for anonymous and unknown sessions without deleting saved carts', () => {
    session.setAuthenticated(identity('42'));
    coordinator.synchronizeCart();
    cart.setQuantity(product('7'), '3');

    session.setAnonymous();
    coordinator.synchronizeCart();
    expect(cart.isEmpty()).toBeTrue();

    session.setAuthenticated(identity('42'));
    coordinator.synchronizeCart();
    expect(cart.lineFor('7')?.quantity).toBe('3');

    session.reset();
    coordinator.synchronizeCart();
    expect(cart.isEmpty()).toBeTrue();
  });

  it('preserves an explicitly attached Employee Company cart and rejects a missing context', () => {
    session.setAuthenticated({
      userId: '42',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'INDIVIDUAL',
    });
    cart.attachUser('42', '9007199254740993');
    cart.setQuantity(product('7'), '3');

    coordinator.synchronizeCart();
    expect(cart.activeCompanyId()).toBe('9007199254740993');
    expect(cart.lineFor('7')?.quantity).toBe('3');

    cart.detachUser();
    coordinator.synchronizeCart();
    expect(cart.activeCompanyId()).toBeNull();
    expect(cart.isEmpty()).toBeTrue();
  });

  it('detaches an Employee with an unexpected Company classification', () => {
    session.setAuthenticated(identity('42'));
    coordinator.synchronizeCart();
    cart.setQuantity(product('7'), '3');
    session.setAuthenticated({
      userId: '42',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'COMPANY',
    });

    coordinator.synchronizeCart();

    expect(cart.isEmpty()).toBeTrue();
    expect(cart.activeCompanyId()).toBeNull();
  });

  it('switches directly between authenticated users without exposing or deleting their carts', () => {
    session.setAuthenticated(identity('42'));
    coordinator.synchronizeCart();
    cart.setQuantity(product('7'), '3');

    session.setAuthenticated(identity('84'));
    coordinator.synchronizeCart();
    expect(cart.isEmpty()).toBeTrue();
    expect(cart.lineFor('7')).toBeNull();
    cart.setQuantity(product('8'), '5');

    session.setAuthenticated(identity('42'));
    coordinator.synchronizeCart();
    expect(cart.lineFor('7')?.quantity).toBe('3');
    expect(cart.lineFor('8')).toBeNull();

    session.setAuthenticated(identity('84'));
    coordinator.synchronizeCart();
    expect(cart.lineFor('7')).toBeNull();
    expect(cart.lineFor('8')?.quantity).toBe('5');
  });

  it('attaches a Company main account to its standard user cart without a Company context', () => {
    const attachUser = spyOn(cart, 'attachUser').and.callThrough();
    session.setAuthenticated({
      userId: '9007199254740993',
      email: 'company@example.invalid',
      role: 'USER',
      customerType: 'COMPANY',
    });

    coordinator.synchronizeCart();
    expect(attachUser).toHaveBeenCalledOnceWith('9007199254740993');
    expect(cart.activeCompanyId()).toBeNull();
    cart.setQuantity(product('7'), '3');

    cart.detachUser();
    coordinator.synchronizeCart();
    expect(attachUser.calls.allArgs()).toEqual([
      ['9007199254740993'],
      ['9007199254740993'],
    ]);
    expect(cart.activeCompanyId()).toBeNull();
    expect(cart.lineFor('7')?.quantity).toBe('3');
  });

  it('resets the Shop context exactly once after logout succeeds', () => {
    const response = new Subject<void>();
    let succeeded = false;
    auth.logout.and.returnValue(response);

    coordinator.logout().subscribe(() => (succeeded = true));

    expect(auth.logout).toHaveBeenCalledOnceWith();
    expect(context.reset).not.toHaveBeenCalled();
    expect(succeeded).toBeFalse();

    response.next();

    expect(context.reset).toHaveBeenCalledOnceWith();
    expect(succeeded).toBeTrue();
  });

  it('does not reset the Shop context when logout fails', () => {
    const response = new Subject<void>();
    const failure = new Error('logout failed');
    let receivedError: unknown;
    auth.logout.and.returnValue(response);

    coordinator.logout().subscribe({ error: (error: unknown) => (receivedError = error) });
    response.error(failure);

    expect(auth.logout).toHaveBeenCalledOnceWith();
    expect(receivedError).toBe(failure);
    expect(context.reset).not.toHaveBeenCalled();
  });
});

function identity(userId: string): AuthIdentity {
  return {
    userId,
    email: 'user@example.invalid',
    role: 'USER',
    customerType: 'INDIVIDUAL',
  };
}

function product(id: string) {
  return {
    id,
    reference: `REF-${id}`,
    name: `Produit ${id}`,
    detail: null,
    categoryId: '10',
    subcategoryId: '11',
    price: {
      normalNetCents: 500,
      effectiveNetCents: 450,
      normalGrossCents: 540,
      effectiveGrossCents: 486,
      vatRate: '8.10',
      isPromotional: true,
    },
    unit: 'KG' as const,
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
