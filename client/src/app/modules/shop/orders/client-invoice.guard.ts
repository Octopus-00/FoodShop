import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { SessionState } from '../../../core/session/session-state';

/**
 * L'Employee peut lire les commandes via le guard parent, mais pas leur facture
 * client. Cette restriction locale complète l'autorisation générale de la branche.
 */
export const clientInvoiceGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const identity = session.identity();

  if (session.status() === 'authenticated' && identity?.role === 'EMPLOYEE') {
    return inject(Router).parseUrl('/shop/orders');
  }

  return true;
};
