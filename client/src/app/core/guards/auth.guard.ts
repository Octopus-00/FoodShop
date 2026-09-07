import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { SessionState } from '../session/session-state';

export const authGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const router = inject(Router);

  if (session.status() === 'authenticated' && session.identity() !== null) {
    return true;
  }

  return router.parseUrl(session.status() === 'anonymous' ? '/login' : '/');
};
