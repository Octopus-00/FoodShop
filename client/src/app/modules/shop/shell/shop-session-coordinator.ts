import { inject, Injectable } from '@angular/core';
import { Observable, tap } from 'rxjs';

import { AuthSessionCoordinator } from '../../../core/auth/auth-session-coordinator';
import { SessionState } from '../../../core/session/session-state';
import { CartState } from '../state/cart-state';
import { ShopContextService } from './shop-context';

@Injectable({ providedIn: 'root' })
export class ShopSessionCoordinator {
  private readonly auth = inject(AuthSessionCoordinator);
  private readonly session = inject(SessionState);
  private readonly cart = inject(CartState);
  private readonly context = inject(ShopContextService);

  synchronizeCart(): void {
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

  logout(): Observable<void> {
    return this.auth.logout().pipe(
      tap(() => this.context.reset()),
    );
  }
}
