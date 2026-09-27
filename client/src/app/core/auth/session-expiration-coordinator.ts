import { inject, Injectable } from '@angular/core';
import { Router } from '@angular/router';

import { SessionState } from '../session/session-state';

export const SESSION_EXPIRED_MESSAGE =
  'Votre session a expiré. Veuillez vous reconnecter.';

/** Réunit en une seule réaction la fin de session détectée par l'interceptor. */
@Injectable({ providedIn: 'root' })
export class SessionExpirationCoordinator {
  private readonly session = inject(SessionState);
  private readonly router = inject(Router);
  private pendingMessage: string | null = null;

  expire(): void {
    // Plusieurs requêtes simultanées peuvent toutes recevoir 401. La première
    // transition synchrone vers anonymous rend les appels suivants inactifs : une
    // seule notification et une seule navigation sont alors produites.
    if (this.session.status() !== 'authenticated') {
      return;
    }

    // Cette transition active aussi immédiatement les nettoyages réactifs du Shop.
    this.session.setAnonymous();
    this.pendingMessage = SESSION_EXPIRED_MESSAGE;
    void this.router.navigate(['/login'], { replaceUrl: true }).catch(() => undefined);
  }

  consumeMessage(): string | null {
    // Le message est consommé une seule fois pour ne pas survivre à une navigation.
    const message = this.pendingMessage;
    this.pendingMessage = null;
    return message;
  }
}
