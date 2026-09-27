export type ApiId = string;

export type UserRole = 'USER' | 'EMPLOYEE' | 'ADMIN';

export type CustomerType = 'INDIVIDUAL' | 'COMPANY';

/**
 * Identité commune exposée par la session aux guards et à l'interface.
 * Le rôle distingue ADMIN, USER et EMPLOYEE ; le type client affine ensuite les
 * parcours concernés sans que chaque consommateur reconstruise ces informations.
 */
export interface AuthIdentity {
  readonly userId: ApiId;
  readonly email: string;
  readonly role: UserRole;
  readonly customerType: CustomerType;
}
