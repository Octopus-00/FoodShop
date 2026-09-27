import { AuthIdentity } from './auth.models';

/**
 * Centralise la destination normale d'une identité afin que Login et les guards
 * n'implémentent pas chacun des règles de redirection potentiellement divergentes.
 */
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
