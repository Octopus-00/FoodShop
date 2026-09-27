import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { destinationForIdentity } from '../auth/auth-destination';
import { SessionState } from '../session/session-state';

/**
 * Réserve Login aux visiteurs anonymes. Une identité déjà authentifiée retrouve
 * sa destination centralisée au lieu de rester sur un formulaire devenu inutile.
 */
export const guestGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const router = inject(Router);
  const status = session.status();

  if (status === 'anonymous') {
    return true;
  }

  const identity = session.identity();
  if (status === 'authenticated' && identity !== null) {
    return router.parseUrl(destinationForIdentity(identity));
  }

  return router.parseUrl('/');
};
