import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { destinationForIdentity } from '../auth/auth-destination';
import { SessionState } from '../session/session-state';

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
    return true;
  }

  return router.parseUrl(destinationForIdentity(identity));
};
