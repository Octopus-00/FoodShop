import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { mapCreatedPackagingMovement, mapPackagingBalance, mapPackagingMovements } from './admin-company-packaging-api.mapper';
import { CreatePackagingMovementRequest, CreatedPackagingMovement, PackagingBalanceItem, PackagingMovement } from './admin-company-packaging-api.models';

@Injectable({ providedIn: 'root' })
/** Isole les endpoints d'emballages d'une Company du service qui gère son identité administrative. */
export class AdminCompanyPackagingApiService {
  private readonly http = inject(HttpClient);

  getBalance(companyId: string): Observable<readonly PackagingBalanceItem[]> {
    return this.http.get<unknown>(`/admin/companies/${companyId}/packaging-balance`).pipe(map(mapPackagingBalance));
  }

  getMovements(companyId: string): Observable<readonly PackagingMovement[]> {
    return this.http.get<unknown>(`/admin/companies/${companyId}/packaging-movements`).pipe(map(mapPackagingMovements));
  }

  createMovement(companyId: string, request: CreatePackagingMovementRequest): Observable<CreatedPackagingMovement> {
    return this.http.post<unknown>(`/admin/companies/${companyId}/packaging-movements`, request).pipe(map(mapCreatedPackagingMovement));
  }
}
