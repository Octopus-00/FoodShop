import { effect, EnvironmentInjector, inject, Injectable, untracked } from '@angular/core';
import { Observable, tap } from 'rxjs';

import { AuthSessionCoordinator } from '../../../core/auth/auth-session-coordinator';
import { SessionState } from '../../../core/session/session-state';
import { CartState } from '../state/cart-state';
import { ShopContextService } from './shop-context';

type CartBinding =
  | {
      readonly userId: string;
      readonly companyId: string | null;
    }
  | null;

const UNINITIALIZED_CART_BINDING = Symbol('uninitialized-cart-binding');

@Injectable({ providedIn: 'root' })
export class ShopSessionCoordinator {
  private readonly auth = inject(AuthSessionCoordinator);
  private readonly session = inject(SessionState);
  private readonly cart = inject(CartState);
  private readonly context = inject(ShopContextService);
  private readonly environmentInjector = inject(EnvironmentInjector);
  private appliedCartBinding: CartBinding | typeof UNINITIALIZED_CART_BINDING =
    UNINITIALIZED_CART_BINDING;

  constructor() {
    effect(() => {
      const binding = this.currentCartBinding();
      untracked(() => this.applyCartBinding(binding));
    }, { injector: this.environmentInjector });
  }

  synchronizeCart(): void {
    this.applyCartBinding(this.currentCartBinding());
  }

  logout(): Observable<void> {
    return this.auth.logout().pipe(
      tap(() => {
        this.context.reset();
        this.applyCartBinding(null);
      }),
    );
  }

  private currentCartBinding(): CartBinding {
    const identity = this.session.identity();
    if (this.session.status() !== 'authenticated' || identity === null) {
      return null;
    }
    if (identity.role !== 'EMPLOYEE') {
      return { userId: identity.userId, companyId: null };
    }
    if (identity.customerType !== 'INDIVIDUAL') {
      return null;
    }
    const companyId = this.context.selectedCompanyId();
    return companyId === null ? null : { userId: identity.userId, companyId };
  }

  private applyCartBinding(binding: CartBinding): void {
    if (sameCartBinding(this.appliedCartBinding, binding)) {
      return;
    }
    if (binding === null) {
      this.cart.detachUser();
    } else if (binding.companyId === null) {
      this.cart.attachUser(binding.userId);
    } else {
      this.cart.attachUser(binding.userId, binding.companyId);
    }
    this.appliedCartBinding = binding;
  }
}

function sameCartBinding(
  current: CartBinding | typeof UNINITIALIZED_CART_BINDING,
  next: CartBinding,
): boolean {
  return current !== UNINITIALIZED_CART_BINDING &&
    (current === null
      ? next === null
      : next !== null && current.userId === next.userId && current.companyId === next.companyId);
}
