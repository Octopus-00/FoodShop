import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { mapAdminClaim, mapAdminClaimDetail, mapAdminClaimsPage } from './admin-claims-api.mapper';
import {
  AdminClaim, AdminClaimDetail, AdminClaimDetailDto, AdminClaimDto, AdminClaimsPage,
  AdminClaimsPageDto, AdminClaimsQuery, AdminCreateClaimRequest,
} from './admin-claims-api.models';

@Injectable({ providedIn: 'root' })
export class AdminClaimsApiService {
  private readonly http = inject(HttpClient);

  list(query: AdminClaimsQuery): Observable<AdminClaimsPage> {
    let params = new HttpParams().set('page', query.page).set('limit', query.limit);
    if (query.status !== null) params = params.set('status', query.status);
    if (query.orderId !== null) params = params.set('order_id', query.orderId);
    return this.http.get<AdminClaimsPageDto>('/admin/claims', { params }).pipe(map(mapAdminClaimsPage));
  }
  getClaim(id: string): Observable<AdminClaimDetail> {
    return this.http.get<AdminClaimDetailDto>(`/admin/claims/${id}`).pipe(map(mapAdminClaimDetail));
  }
  createClaim(request: AdminCreateClaimRequest): Observable<AdminClaim> {
    return this.http.post<AdminClaimDto>('/admin/claims', request, {
      headers: { 'Content-Type': 'application/json' },
    }).pipe(map(mapAdminClaim));
  }
}
