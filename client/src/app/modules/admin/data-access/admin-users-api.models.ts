// Ces modèles décrivent les comptes administrables ; l'Identity de session est définie dans le socle Auth.
export type AdminUserRole = 'ADMIN' | 'USER' | 'EMPLOYEE';
export type AdminCustomerType = 'INDIVIDUAL' | 'COMPANY';
export type AdminCreatableUserRole = 'USER' | 'EMPLOYEE' | 'ADMIN';
export type PasswordSetupStatus = 'INVITATION_SENT' | 'DELIVERY_FAILED';
export type InvitationStatus = 'NONE' | 'PENDING' | 'EXPIRED';

export interface AdminUserDto {
  id: string;
  email: string;
  first_name: string;
  last_name: string;
  role: AdminUserRole;
  customer_type: AdminCustomerType;
  active: boolean;
  company: { id: string; name: string } | null;
  created_at: string;
  updated_at: string;
}

export interface AdminUser {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  role: AdminUserRole;
  customerType: AdminCustomerType;
  active: boolean;
  company: { id: string; name: string } | null;
  createdAt: Date;
  updatedAt: Date;
}

export interface AdminUserPageDto { items: AdminUserDto[]; page: number; limit: number; total: string }
export interface AdminUserPage { items: AdminUser[]; page: number; limit: number; total: bigint }
export interface AdminUserQuery {
  page: number;
  limit: number;
  search: string;
  role: '' | AdminUserRole;
  customerType: '' | AdminCustomerType;
  active: '' | 'true' | 'false';
}

export interface AdminCreateUserRequest {
  role: AdminCreatableUserRole;
  customer_type: 'INDIVIDUAL';
  customer_number: string | null;
  email: string;
  first_name: string;
  last_name: string;
  phone: string | null;
  address: string | null;
  postal_code: string | null;
  locality: string | null;
  country: string | null;
}

export interface AdminCreatedUserDto {
  id: string;
  customer_number: string | null;
  email: string;
  first_name: string;
  last_name: string;
  phone: string | null;
  customer_type: 'INDIVIDUAL';
  role: AdminCreatableUserRole;
  address: string | null;
  postal_code: string | null;
  locality: string | null;
  country: string | null;
  active: boolean;
  created_at: string;
  updated_at: string;
  password_setup_status?: PasswordSetupStatus;
}

export interface AdminCreatedUser {
  id: string;
  customerNumber: string | null;
  email: string;
  firstName: string;
  lastName: string;
  phone: string | null;
  customerType: 'INDIVIDUAL';
  role: AdminCreatableUserRole;
  address: string | null;
  postalCode: string | null;
  locality: string | null;
  country: string | null;
  active: boolean;
  createdAt: Date;
  updatedAt: Date;
  passwordSetupStatus?: PasswordSetupStatus;
}

export interface AdminUserDetailDto {
  id: string;
  customer_number: string | null;
  email: string;
  first_name: string;
  last_name: string;
  phone: string | null;
  customer_type: AdminCustomerType;
  role: AdminUserRole;
  address: string | null;
  postal_code: string | null;
  locality: string | null;
  country: string | null;
  active: boolean;
  created_at: string;
  updated_at: string;
  password_set: boolean;
  invitation_status: InvitationStatus;
}

export interface AdminUserDetail {
  id: string;
  customerNumber: string | null;
  email: string;
  firstName: string;
  lastName: string;
  phone: string | null;
  customerType: AdminCustomerType;
  role: AdminUserRole;
  address: string | null;
  postalCode: string | null;
  locality: string | null;
  country: string | null;
  active: boolean;
  createdAt: string;
  updatedAt: string;
  passwordSet: boolean;
  invitationStatus: InvitationStatus;
}

export interface AdminUpdateUserRequest {
  customer_number: string | null;
  email: string;
  first_name: string;
  last_name: string;
  phone: string | null;
  address: string | null;
  postal_code: string | null;
  locality: string | null;
  country: string | null;
  expected_updated_at: string;
}
