export type AdminUserRole='ADMIN'|'USER'|'EMPLOYEE';export type AdminCustomerType='INDIVIDUAL'|'COMPANY';
export interface AdminUserDto{id:string;email:string;first_name:string;last_name:string;role:AdminUserRole;customer_type:AdminCustomerType;active:boolean;company:{id:string;name:string}|null;created_at:string;updated_at:string}
export interface AdminUser{id:string;email:string;firstName:string;lastName:string;role:AdminUserRole;customerType:AdminCustomerType;active:boolean;company:{id:string;name:string}|null;createdAt:Date;updatedAt:Date}
export interface AdminUserPageDto{items:AdminUserDto[];page:number;limit:number;total:string}export interface AdminUserPage{items:AdminUser[];page:number;limit:number;total:bigint}
export interface AdminUserQuery{page:number;limit:number;search:string;role:''|AdminUserRole;customerType:''|AdminCustomerType;active:''|'true'|'false'}
