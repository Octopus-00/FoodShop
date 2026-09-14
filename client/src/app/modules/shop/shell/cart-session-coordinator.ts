import { inject, Injectable } from '@angular/core';

import { SessionState } from '../../../core/session/session-state';
import { CartState } from '../state/cart-state';

@Injectable({ providedIn: 'root' })
export class CartSessionCoordinator {
  private readonly session = inject(SessionState);
  private readonly cart = inject(CartState);

  synchronize(): void {
    const identity = this.session.identity();
    if (this.session.status() === 'authenticated' && identity !== null) {
      if (identity.role === 'EMPLOYEE') {
        if (identity.customerType !== 'INDIVIDUAL' || this.cart.activeCompanyId() === null) {
          this.cart.detachUser();
        }
        return;
      }
      this.cart.attachUser(identity.userId);
      return;
    }
    this.cart.detachUser();
  }

  detachUser(): void {
    this.cart.detachUser();
  }
}
