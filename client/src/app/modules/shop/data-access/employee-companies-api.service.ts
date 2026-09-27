import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { employeeCompaniesFromDto } from './employee-companies-api.mapper';
import { EmployeeCompany } from './employee-companies-api.models';

@Injectable({ providedIn: 'root' })
/** Charge les Companies que le backend autorise pour l'Employee authentifié. */
export class EmployeeCompaniesApiService {
  private readonly http = inject(HttpClient);

  listEmployeeCompanies(): Observable<readonly EmployeeCompany[]> {
    return this.http
      .get<unknown>('/shop/employee-companies')
      .pipe(map(employeeCompaniesFromDto));
  }
}
