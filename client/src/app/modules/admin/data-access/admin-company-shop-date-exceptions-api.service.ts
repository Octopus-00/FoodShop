import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { CompanyShopDateException, CompanyShopDateExceptionList, CreateCompanyShopDateExceptionRequest, mapCompanyShopDateException, mapCompanyShopDateExceptionList, UpdateCompanyShopDateExceptionRequest } from './admin-company-shop-date-exceptions.models';

@Injectable({ providedIn: 'root' })
/** Expose les exceptions datées qui prennent le relais du planning Shop récurrent. */
export class AdminCompanyShopDateExceptionsApiService {
  private readonly http = inject(HttpClient);
  listCompanyShopDateExceptions(): Observable<CompanyShopDateExceptionList> { return this.http.get<unknown>('/admin/settings/company-shop-date-exceptions').pipe(map(mapCompanyShopDateExceptionList)); }
  createCompanyShopDateException(input: CreateCompanyShopDateExceptionRequest): Observable<CompanyShopDateException> { return this.http.post<unknown>('/admin/settings/company-shop-date-exceptions', input).pipe(map(mapCompanyShopDateException)); }
  updateCompanyShopDateException(id: string, input: UpdateCompanyShopDateExceptionRequest): Observable<CompanyShopDateException> { return this.http.put<unknown>(`/admin/settings/company-shop-date-exceptions/${id}`, input).pipe(map(mapCompanyShopDateException)); }
  deleteCompanyShopDateException(id: string, expectedUpdatedAt: string): Observable<void> { return this.http.delete<void>(`/admin/settings/company-shop-date-exceptions/${id}`, { body: { expected_updated_at: expectedUpdatedAt } }); }
}
