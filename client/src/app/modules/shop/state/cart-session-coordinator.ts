import { inject, Injectable } from '@angular/core';

import { SessionState } from '../../../core/session/session-state';
import { CartState } from './cart-state';

@Injectable({ providedIn: 'root' })
export class CartSessionCoordinator {
  private readonly session = inject(SessionState);
  private readonly cart = inject(CartState);

  synchronize(): void {
    const identity = this.session.identity();
    if (this.session.status() === 'authenticated' && identity !== null) {
      this.cart.attachUser(identity.userId);
      return;
    }
    this.cart.detachUser();
  }

  detachUser(): void {
    this.cart.detachUser();
  }
}
