// Une Company est l'entité cliente ; son compte principal et ses Employees sont des relations distinctes.
export interface AdminCompanyDto {
  id: string; name: string;
  main_account: { id: string; email: string; first_name: string; last_name: string; active: boolean };
  employee_count: string; address: string; postal_code: string; locality: string; country: string;
  phone: string | null; email: string | null; active: boolean; created_at: string; updated_at: string;
}
export interface AdminCompany {
  id: string; name: string;
  mainAccount: { id: string; email: string; firstName: string; lastName: string; active: boolean };
  employeeCount: bigint; address: string; postalCode: string; locality: string; country: string;
  phone: string | null; email: string | null; active: boolean; createdAt: Date; updatedAt: Date;
}
export interface AdminCompanyPageDto { items: AdminCompanyDto[]; page: number; limit: number; total: string }
export interface AdminCompanyPage { items: AdminCompany[]; page: number; limit: number; total: bigint }
export interface AdminCompanyQuery { page: number; limit: number; search: string; active: '' | 'true' | 'false' }

export interface AdminCreateCompanyRequest {
  main_account: { customer_number: string | null; email: string; first_name: string; last_name: string; phone: string | null };
  company: { name: string; email: string | null; phone: string | null; address: string; postal_code: string; locality: string; country: string };
}
export interface AdminCreatedCompanyDto {
  company: {
    id: string; name: string; email: string | null; phone: string | null; address: string; postal_code: string;
    locality: string; country: string; active: boolean; created_at: string; updated_at: string;
    main_account: { id: string; customer_number: string | null; email: string; first_name: string; last_name: string; phone: string | null; active: boolean };
    password_setup_status?: 'INVITATION_SENT' | 'DELIVERY_FAILED';
  };
}
export interface AdminCreatedCompany {
  id: string; name: string; email: string | null; phone: string | null; address: string; postalCode: string;
  locality: string; country: string; active: boolean; createdAt: Date; updatedAt: Date;
  mainAccount: { id: string; customerNumber: string | null; email: string; firstName: string; lastName: string; phone: string | null; active: boolean };
  passwordSetupStatus?: 'INVITATION_SENT' | 'DELIVERY_FAILED';
}

export type AdminCompanyDetailDto = AdminCreatedCompanyDto;
export interface AdminCompanyDetail {
  id: string; name: string; email: string | null; phone: string | null; address: string; postalCode: string;
  locality: string; country: string; active: boolean; createdAt: Date; updatedAt: string;
  mainAccount: { id: string; customerNumber: string | null; email: string; firstName: string; lastName: string; phone: string | null; active: boolean };
}
export interface AdminUpdateCompanyRequest {
  name: string; email: string | null; phone: string | null; address: string; postal_code: string;
  locality: string; country: string; expected_updated_at: string;
}

export interface AdminCompanyEmployeeAssociationDto {
  employee: { id: string; first_name: string; last_name: string; email: string; active: boolean };
  active: boolean;
  created_at: string;
  updated_at: string;
}
export interface AdminCompanyEmployeeAssociation {
  employee: { id: string; firstName: string; lastName: string; email: string; active: boolean };
  active: boolean;
  createdAt: Date;
  updatedAt: string;
}
