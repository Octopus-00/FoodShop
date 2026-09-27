import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { destinationForIdentity } from '../auth/auth-destination';
import { SessionState } from '../session/session-state';

/**
 * Protège le Shop général selon le couple rôle/type client. L'accès aux commandes
 * Employee suit une règle plus large et possède donc son guard spécialisé.
 */
export const shopGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const router = inject(Router);
  const status = session.status();

  if (status === 'anonymous') {
    return router.parseUrl('/login');
  }

  const identity = session.identity();
  if (status !== 'authenticated' || identity === null) {
    return router.parseUrl('/');
  }

  if (
    identity.role === 'USER' &&
    (identity.customerType === 'INDIVIDUAL' || identity.customerType === 'COMPANY')
  ) {
    return true;
  }

  if (identity.role === 'EMPLOYEE' && identity.customerType === 'INDIVIDUAL') {
    // Cette classification permet d'entrer dans l'écran de choix du contexte Company.
    return true;
  }

  return router.parseUrl(destinationForIdentity(identity));
};
