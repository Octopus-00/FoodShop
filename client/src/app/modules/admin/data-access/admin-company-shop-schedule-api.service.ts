import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { CompanyShopSchedule, mapCompanyShopSchedule, UpdateCompanyShopScheduleRequest } from './admin-company-shop-schedule.models';

@Injectable({ providedIn: 'root' })
/** Frontière HTTP du planning Shop récurrent commun aux Company. */
export class AdminCompanyShopScheduleApiService {
  private readonly http = inject(HttpClient);
  getCompanyShopSchedule(): Observable<CompanyShopSchedule> {
    return this.http.get<unknown>('/admin/settings/company-shop-schedule').pipe(map(mapCompanyShopSchedule));
  }
  updateCompanyShopSchedule(input: UpdateCompanyShopScheduleRequest): Observable<CompanyShopSchedule> {
    return this.http.put<unknown>('/admin/settings/company-shop-schedule', input).pipe(map(mapCompanyShopSchedule));
  }
}
