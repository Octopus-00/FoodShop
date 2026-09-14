import { inject, Injectable } from '@angular/core';
import { Observable, tap } from 'rxjs';

import { AuthSessionCoordinator } from '../../../core/auth/auth-session-coordinator';
import { ShopContextService } from './shop-context';

@Injectable({ providedIn: 'root' })
export class ShopSessionCoordinator {
  private readonly auth = inject(AuthSessionCoordinator);
  private readonly context = inject(ShopContextService);

  logout(): Observable<void> {
    return this.auth.logout().pipe(
      tap(() => this.context.reset()),
    );
  }
}
