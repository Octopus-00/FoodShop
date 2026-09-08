import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { destinationForIdentity } from '../auth/auth-destination';
import { SessionState } from '../session/session-state';

export const customerOrdersGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const router = inject(Router);
  if (session.status() === 'anonymous') return router.parseUrl('/login');
  const identity = session.identity();
  if (session.status() !== 'authenticated' || identity === null) return router.parseUrl('/');
  if (identity.role === 'EMPLOYEE') return true;
  if (identity.role === 'USER' && (identity.customerType === 'INDIVIDUAL' || identity.customerType === 'COMPANY')) return true;
  return router.parseUrl(destinationForIdentity(identity));
};
