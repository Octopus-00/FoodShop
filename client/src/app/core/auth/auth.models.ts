export type ApiId = string;

export type UserRole = 'USER' | 'EMPLOYEE' | 'ADMIN';

export type CustomerType = 'INDIVIDUAL' | 'COMPANY';

export interface AuthIdentity {
  readonly userId: ApiId;
  readonly email: string;
  readonly role: UserRole;
  readonly customerType: CustomerType;
}
