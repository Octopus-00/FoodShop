import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { mapAdminCompanyPage, mapAdminCreatedCompany } from './admin-companies-api.mapper';
import { AdminCompanyPage, AdminCompanyPageDto, AdminCompanyQuery, AdminCreateCompanyRequest, AdminCreatedCompany, AdminCreatedCompanyDto } from './admin-companies-api.models';

@Injectable({ providedIn: 'root' })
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
}
