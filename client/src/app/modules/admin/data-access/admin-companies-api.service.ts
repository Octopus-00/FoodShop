import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { mapAdminCompanyDetail, mapAdminCompanyPage, mapAdminCreatedCompany, mapCompanyEmployeeAssociation, mapCompanyEmployeeAssociations } from './admin-companies-api.mapper';
import { AdminCompanyDetail, AdminCompanyDetailDto, AdminCompanyEmployeeAssociation, AdminCompanyPage, AdminCompanyPageDto, AdminCompanyQuery, AdminCreateCompanyRequest, AdminCreatedCompany, AdminCreatedCompanyDto, AdminUpdateCompanyRequest } from './admin-companies-api.models';

@Injectable({ providedIn: 'root' })
/** Frontière HTTP des Company, de leur compte principal et de leurs associations Employee. */
export class AdminCompaniesApiService {
  private readonly http = inject(HttpClient);
  list(query: AdminCompanyQuery): Observable<AdminCompanyPage> {
    let params = new HttpParams().set('page', query.page).set('limit', query.limit);
    if (query.search) params = params.set('q', query.search);
    if (query.active) params = params.set('active', query.active);
    return this.http.get<AdminCompanyPageDto>('/admin/companies', { params }).pipe(map(mapAdminCompanyPage));
  }
  createCompany(request: AdminCreateCompanyRequest): Observable<AdminCreatedCompany> {
    return this.http.post<AdminCreatedCompanyDto>('/admin/companies', request).pipe(map(mapAdminCreatedCompany));
  }
  getCompany(id: string): Observable<AdminCompanyDetail> {
    return this.http.get<AdminCompanyDetailDto>(`/admin/companies/${id}`).pipe(map(mapAdminCompanyDetail));
  }
  updateCompany(id: string, request: AdminUpdateCompanyRequest): Observable<AdminCompanyDetail> {
    return this.http.put<AdminCompanyDetailDto>(`/admin/companies/${id}`, request).pipe(map(mapAdminCompanyDetail));
  }
  deactivateCompany(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/companies/${id}/deactivate`, { expected_updated_at: expectedUpdatedAt });
  }
  activateCompany(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/companies/${id}/activate`, { expected_updated_at: expectedUpdatedAt });
  }
  listCompanyEmployees(companyId: string): Observable<AdminCompanyEmployeeAssociation[]> {
    return this.http.get<unknown>(`/admin/companies/${companyId}/employees`).pipe(map(mapCompanyEmployeeAssociations));
  }
  associateCompanyEmployee(companyId: string, employeeUserId: string): Observable<AdminCompanyEmployeeAssociation> {
    return this.http.post<unknown>(`/admin/companies/${companyId}/employees`, { employee_user_id: employeeUserId }).pipe(map(mapCompanyEmployeeAssociation));
  }
  deactivateCompanyEmployee(companyId: string, employeeUserId: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/companies/${companyId}/employees/${employeeUserId}/deactivate`, { expected_updated_at: expectedUpdatedAt });
  }
  activateCompanyEmployee(companyId: string, employeeUserId: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/companies/${companyId}/employees/${employeeUserId}/activate`, { expected_updated_at: expectedUpdatedAt });
  }
}
