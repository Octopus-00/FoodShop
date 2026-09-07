import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { destinationForIdentity } from '../auth/auth-destination';
import { SessionState } from '../session/session-state';

export const adminGuard: CanActivateFn = () => {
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

  return identity.role === 'ADMIN'
    ? true
    : router.parseUrl(destinationForIdentity(identity));
};
