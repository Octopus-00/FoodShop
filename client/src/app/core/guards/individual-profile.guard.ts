import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { destinationForIdentity } from '../auth/auth-destination';
import { SessionState } from '../session/session-state';

/**
 * Le profil individuel exige plus qu'une session USER : le type client doit aussi
 * être INDIVIDUAL, car un compte principal Company suit un autre parcours.
 */
export const individualProfileGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const router = inject(Router);
  if (session.status() === 'anonymous') return router.parseUrl('/login');
  const identity = session.identity();
  if (session.status() !== 'authenticated' || identity === null) return router.parseUrl('/');
  if (identity.role === 'USER' && identity.customerType === 'INDIVIDUAL') return true;
  return router.parseUrl(destinationForIdentity(identity));
};
