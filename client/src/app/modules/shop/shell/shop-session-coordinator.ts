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

// Le binding définit le propriétaire effectif du panier local : identité authentifiée et,
// pour un Employee, Company au nom de laquelle il agit.
const UNINITIALIZED_CART_BINDING = Symbol('uninitialized-cart-binding');

@Injectable({ providedIn: 'root' })
/** Centralise la traduction Session + contexte Company vers le panier à attacher. */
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
      // applyCartBinding lit CartState de façon impérative. untracked empêche ces lectures
      // internes de devenir des dépendances accidentelles de l'effet Session/Company.
      untracked(() => this.applyCartBinding(binding));
    }, { injector: this.environmentInjector });
  }

  synchronizeCart(): void {
    // L'effet couvre les changements réactifs ; cet appel explicite garantit l'attachement initial
    // au moment exact où CartPage doit restaurer ses lignes avant leur revalidation.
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
    // Ne pas rattacher un binding identique évite une relecture du storage et la perte d'un état
    // mémoire plus récent pour le même utilisateur et la même Company.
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
