import { AuthIdentity } from './auth.models';

export function destinationForIdentity(identity: AuthIdentity): string {
  if (identity.role === 'ADMIN') {
    return '/admin';
  }

  if (
    identity.role === 'USER' &&
    (identity.customerType === 'INDIVIDUAL' || identity.customerType === 'COMPANY')
  ) {
    return '/shop';
  }

  if (identity.role === 'EMPLOYEE') {
    return '/shop/orders';
  }

  return '/';
}
