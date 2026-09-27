import {
  AdminCreatedUser,
  AdminCreatableUserRole,
  AdminUser,
  AdminUserDetail,
  AdminUserDto,
  AdminUserPage,
  AdminUserPageDto,
} from './admin-users-api.models';

/** Valide et normalise les unions de rôle et de type client reçues à la frontière HTTP. */
export function mapAdminUser(value: AdminUserDto): AdminUser {
  return {
    id: value.id,
    email: value.email,
    firstName: value.first_name,
    lastName: value.last_name,
    role: value.role,
    customerType: value.customer_type,
    active: value.active,
    company: value.company,
    createdAt: new Date(value.created_at),
    updatedAt: new Date(value.updated_at),
  };
}

export function mapAdminUserPage(value: AdminUserPageDto): AdminUserPage {
  return { items: value.items.map(mapAdminUser), page: value.page, limit: value.limit, total: BigInt(value.total) };
}

// L'enveloppe de création contient aussi l'état d'envoi de l'invitation, jamais son secret.
export function mapAdminCreatedUserEnvelope(value: unknown): AdminCreatedUser {
  const envelope = record(value);
  exactKeys(envelope, ['user']);
  const user = record(envelope['user']);
  const fields = [
    'id', 'customer_number', 'email', 'first_name', 'last_name', 'phone',
    'customer_type', 'role', 'address', 'postal_code', 'locality', 'country',
    'active', 'created_at', 'updated_at',
  ];
  if ('password_setup_status' in user) fields.push('password_setup_status');
  exactKeys(user, fields);
  const role = requiredString(user, 'role');
  if (!isCreatableRole(role) || requiredString(user, 'customer_type') !== 'INDIVIDUAL') {
    throw new Error('Invalid created user role');
  }
  const id = requiredString(user, 'id');
  if (!/^[1-9]\d*$/.test(id)) {
    throw new Error('Invalid created user id');
  }
  const active = user['active'];
  if (typeof active !== 'boolean') {
    throw new Error('Invalid created user active state');
  }
  const passwordSetupStatus = optionalPasswordSetupStatus(user['password_setup_status']);
  return {
    id,
    customerNumber: nullableString(user, 'customer_number'),
    email: requiredString(user, 'email'),
    firstName: requiredString(user, 'first_name'),
    lastName: requiredString(user, 'last_name'),
    phone: nullableString(user, 'phone'),
    customerType: 'INDIVIDUAL',
    role,
    address: nullableString(user, 'address'),
    postalCode: nullableString(user, 'postal_code'),
    locality: nullableString(user, 'locality'),
    country: nullableString(user, 'country'),
    active,
    createdAt: requiredDate(user, 'created_at'),
    updatedAt: requiredDate(user, 'updated_at'),
    ...(passwordSetupStatus === undefined ? {} : { passwordSetupStatus }),
  };
}

export function mapAdminUserDetailEnvelope(value: unknown): AdminUserDetail {
  const envelope = record(value);
  exactKeys(envelope, ['user']);
  const user = record(envelope['user']);
  exactKeys(user, [
    'id', 'customer_number', 'email', 'first_name', 'last_name', 'phone',
    'customer_type', 'role', 'address', 'postal_code', 'locality', 'country',
    'active', 'created_at', 'updated_at', 'password_set', 'invitation_status',
  ]);
  const id = requiredString(user, 'id');
  if (!/^[1-9]\d*$/.test(id)) throw new Error('Invalid admin user id');
  const role = requiredString(user, 'role');
  const customerType = requiredString(user, 'customer_type');
  if (!isAdminRole(role) || !isCustomerType(customerType)) throw new Error('Invalid admin user identity');
  const active = user['active'];
  if (typeof active !== 'boolean') throw new Error('Invalid admin user active state');
  const passwordSet = user['password_set'];
  const invitationStatus = user['invitation_status'];
  if (typeof passwordSet !== 'boolean' || !isInvitationStatus(invitationStatus)) {
    throw new Error('Invalid admin user credential state');
  }
  const createdAt = requiredString(user, 'created_at');
  const updatedAt = requiredString(user, 'updated_at');
  if (Number.isNaN(Date.parse(createdAt)) || Number.isNaN(Date.parse(updatedAt))) {
    throw new Error('Invalid admin user timestamp');
  }
  return {
    id,
    customerNumber: nullableString(user, 'customer_number'),
    email: requiredString(user, 'email'),
    firstName: requiredString(user, 'first_name'),
    lastName: requiredString(user, 'last_name'),
    phone: nullableString(user, 'phone'),
    customerType,
    role,
    address: nullableString(user, 'address'),
    postalCode: nullableString(user, 'postal_code'),
    locality: nullableString(user, 'locality'),
    country: nullableString(user, 'country'),
    active,
    createdAt,
    updatedAt,
    passwordSet,
    invitationStatus,
  };
}

function record(value: unknown): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new Error('Invalid created user response');
  }
  return value as Record<string, unknown>;
}

function exactKeys(value: Record<string, unknown>, expected: readonly string[]): void {
  const actual = Object.keys(value).sort();
  const wanted = [...expected].sort();
  if (actual.length !== wanted.length || actual.some((key, index) => key !== wanted[index])) {
    throw new Error('Invalid created user fields');
  }
}

function requiredString(value: Record<string, unknown>, key: string): string {
  const field = value[key];
  if (typeof field !== 'string') {
    throw new Error(`Invalid created user ${key}`);
  }
  return field;
}

function nullableString(value: Record<string, unknown>, key: string): string | null {
  const field = value[key];
  if (field !== null && typeof field !== 'string') {
    throw new Error(`Invalid created user ${key}`);
  }
  return field;
}

function requiredDate(value: Record<string, unknown>, key: string): Date {
  const date = new Date(requiredString(value, key));
  if (Number.isNaN(date.getTime())) {
    throw new Error(`Invalid created user ${key}`);
  }
  return date;
}

function isCreatableRole(value: string): value is AdminCreatableUserRole {
  return value === 'USER' || value === 'EMPLOYEE' || value === 'ADMIN';
}

function isAdminRole(value: string): value is 'USER' | 'EMPLOYEE' | 'ADMIN' {
  return value === 'USER' || value === 'EMPLOYEE' || value === 'ADMIN';
}

function isCustomerType(value: string): value is 'INDIVIDUAL' | 'COMPANY' {
  return value === 'INDIVIDUAL' || value === 'COMPANY';
}

function optionalPasswordSetupStatus(value: unknown): 'INVITATION_SENT' | 'DELIVERY_FAILED' | undefined {
  if (value === undefined) return undefined;
  if (value === 'INVITATION_SENT' || value === 'DELIVERY_FAILED') return value;
  throw new Error('Invalid password setup status');
}

function isInvitationStatus(value: unknown): value is 'NONE' | 'PENDING' | 'EXPIRED' {
  return value === 'NONE' || value === 'PENDING' || value === 'EXPIRED';
}
