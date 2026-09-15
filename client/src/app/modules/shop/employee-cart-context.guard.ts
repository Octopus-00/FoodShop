import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { SessionState } from '../../core/session/session-state';
import { ShopContextService } from './shell/shop-context';

export const employeeCartContextGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const context = inject(ShopContextService);
  const router = inject(Router);
  const identity = session.identity();

  if (
    session.status() !== 'authenticated' ||
    identity === null ||
    identity.role !== 'EMPLOYEE' ||
    identity.customerType !== 'INDIVIDUAL'
  ) {
    return true;
  }

  return context.selectedCompanyId() !== null ? true : router.parseUrl('/shop');
};
