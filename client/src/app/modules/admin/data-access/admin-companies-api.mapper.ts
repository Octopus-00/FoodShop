import { AdminCompany, AdminCompanyDetail, AdminCompanyDetailDto, AdminCompanyDto, AdminCompanyPage, AdminCompanyPageDto, AdminCreatedCompany, AdminCreatedCompanyDto } from './admin-companies-api.models';

export function mapAdminCompany(x: AdminCompanyDto): AdminCompany {
  return { id: x.id, name: x.name, mainAccount: { id: x.main_account.id, email: x.main_account.email, firstName: x.main_account.first_name, lastName: x.main_account.last_name, active: x.main_account.active }, employeeCount: BigInt(x.employee_count), address: x.address, postalCode: x.postal_code, locality: x.locality, country: x.country, phone: x.phone, email: x.email, active: x.active, createdAt: new Date(x.created_at), updatedAt: new Date(x.updated_at) };
}
export function mapAdminCompanyPage(x: AdminCompanyPageDto): AdminCompanyPage {
  return { items: x.items.map(mapAdminCompany), page: x.page, limit: x.limit, total: BigInt(x.total) };
}
export function mapAdminCreatedCompany(envelope: AdminCreatedCompanyDto): AdminCreatedCompany {
  const x = envelope.company;
  requireCanonicalID(x.id); requireCanonicalID(x.main_account.id);
  for (const value of [x.name, x.address, x.postal_code, x.locality, x.country, x.created_at, x.updated_at, x.main_account.email, x.main_account.first_name, x.main_account.last_name]) requireString(value);
  for (const value of [x.email, x.phone, x.main_account.customer_number, x.main_account.phone]) requireNullableString(value);
  requireBoolean(x.active); requireBoolean(x.main_account.active);
  const createdAt = new Date(x.created_at), updatedAt = new Date(x.updated_at);
  if (Number.isNaN(createdAt.getTime()) || Number.isNaN(updatedAt.getTime())) throw new Error('Invalid company timestamp');
  return { id: x.id, name: x.name, email: x.email, phone: x.phone, address: x.address, postalCode: x.postal_code, locality: x.locality, country: x.country, active: x.active, createdAt, updatedAt, mainAccount: { id: x.main_account.id, customerNumber: x.main_account.customer_number, email: x.main_account.email, firstName: x.main_account.first_name, lastName: x.main_account.last_name, phone: x.main_account.phone, active: x.main_account.active } };
}

export function mapAdminCompanyDetail(envelope: AdminCompanyDetailDto): AdminCompanyDetail {
  const x = envelope.company;
  validateCompanyEnvelope(x);
  return {
    id: x.id, name: x.name, email: x.email, phone: x.phone, address: x.address,
    postalCode: x.postal_code, locality: x.locality, country: x.country, active: x.active,
    createdAt: new Date(x.created_at), updatedAt: x.updated_at,
    mainAccount: { id: x.main_account.id, customerNumber: x.main_account.customer_number, email: x.main_account.email, firstName: x.main_account.first_name, lastName: x.main_account.last_name, phone: x.main_account.phone, active: x.main_account.active },
  };
}

function validateCompanyEnvelope(x: AdminCreatedCompanyDto['company']): void {
  requireCanonicalID(x.id); requireCanonicalID(x.main_account.id);
  for (const value of [x.name, x.address, x.postal_code, x.locality, x.country, x.created_at, x.updated_at, x.main_account.email, x.main_account.first_name, x.main_account.last_name]) requireString(value);
  for (const value of [x.email, x.phone, x.main_account.customer_number, x.main_account.phone]) requireNullableString(value);
  requireBoolean(x.active); requireBoolean(x.main_account.active);
  if (Number.isNaN(new Date(x.created_at).getTime()) || Number.isNaN(new Date(x.updated_at).getTime())) throw new Error('Invalid company timestamp');
}
function requireCanonicalID(value: unknown): asserts value is string { if (typeof value !== 'string' || !/^[1-9][0-9]*$/.test(value)) throw new Error('Invalid company identifier'); }
function requireString(value: unknown): asserts value is string { if (typeof value !== 'string') throw new Error('Invalid company response'); }
function requireNullableString(value: unknown): asserts value is string | null { if (value !== null && typeof value !== 'string') throw new Error('Invalid company response'); }
function requireBoolean(value: unknown): asserts value is boolean { if (typeof value !== 'boolean') throw new Error('Invalid company response'); }
