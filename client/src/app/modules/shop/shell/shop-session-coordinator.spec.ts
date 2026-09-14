import { TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';

import { AuthSessionCoordinator } from '../../../core/auth/auth-session-coordinator';
import { CartSessionCoordinator } from './cart-session-coordinator';
import { ShopContextService } from './shop-context';
import { ShopSessionCoordinator } from './shop-session-coordinator';

describe('ShopSessionCoordinator', () => {
  let auth: jasmine.SpyObj<AuthSessionCoordinator>;
  let cartSession: jasmine.SpyObj<CartSessionCoordinator>;
  let context: jasmine.SpyObj<ShopContextService>;
  let coordinator: ShopSessionCoordinator;

  beforeEach(() => {
    auth = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']);
    cartSession = jasmine.createSpyObj<CartSessionCoordinator>('CartSessionCoordinator', [
      'synchronize',
    ]);
    context = jasmine.createSpyObj<ShopContextService>('ShopContextService', ['reset']);
    TestBed.configureTestingModule({
      providers: [
        { provide: AuthSessionCoordinator, useValue: auth },
        { provide: CartSessionCoordinator, useValue: cartSession },
        { provide: ShopContextService, useValue: context },
      ],
    });
    coordinator = TestBed.inject(ShopSessionCoordinator);
  });

  it('delegates cart synchronization exactly once', () => {
    coordinator.synchronizeCart();

    expect(cartSession.synchronize).toHaveBeenCalledOnceWith();
    expect(auth.logout).not.toHaveBeenCalled();
    expect(context.reset).not.toHaveBeenCalled();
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
