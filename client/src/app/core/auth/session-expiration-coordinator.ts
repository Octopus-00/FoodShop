import { inject, Injectable } from '@angular/core';
import { Router } from '@angular/router';

import { SessionState } from '../session/session-state';

export const SESSION_EXPIRED_MESSAGE =
  'Votre session a expiré. Veuillez vous reconnecter.';

@Injectable({ providedIn: 'root' })
export class SessionExpirationCoordinator {
  private readonly session = inject(SessionState);
  private readonly router = inject(Router);
  private pendingMessage: string | null = null;

  expire(): void {
    if (this.session.status() !== 'authenticated') {
      return;
    }

    // The synchronous transition deduplicates concurrent 401 responses and
    // immediately activates the existing reactive Shop cleanup.
    this.session.setAnonymous();
    this.pendingMessage = SESSION_EXPIRED_MESSAGE;
    void this.router.navigate(['/login'], { replaceUrl: true }).catch(() => undefined);
  }

  consumeMessage(): string | null {
    const message = this.pendingMessage;
    this.pendingMessage = null;
    return message;
  }
}
