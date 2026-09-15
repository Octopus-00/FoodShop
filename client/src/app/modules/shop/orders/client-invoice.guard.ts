import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { SessionState } from '../../../core/session/session-state';

export const clientInvoiceGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const identity = session.identity();

  if (session.status() === 'authenticated' && identity?.role === 'EMPLOYEE') {
    return inject(Router).parseUrl('/shop/orders');
  }

  return true;
};
