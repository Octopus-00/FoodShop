import { inject, Injectable } from '@angular/core';
import { Observable, tap } from 'rxjs';

import { AuthSessionCoordinator } from '../../../core/auth/auth-session-coordinator';
import { CartSessionCoordinator } from './cart-session-coordinator';
import { ShopContextService } from './shop-context';

@Injectable({ providedIn: 'root' })
export class ShopSessionCoordinator {
  private readonly auth = inject(AuthSessionCoordinator);
  private readonly cartSession = inject(CartSessionCoordinator);
  private readonly context = inject(ShopContextService);

  synchronizeCart(): void {
    this.cartSession.synchronize();
  }

  logout(): Observable<void> {
    return this.auth.logout().pipe(
      tap(() => this.context.reset()),
    );
  }
}
