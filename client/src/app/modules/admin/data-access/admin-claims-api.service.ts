import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { mapAdminClaim, mapAdminClaimDetail, mapAdminClaimsPage } from './admin-claims-api.mapper';
import {
  AdminAcceptClaimRequest, AdminClaim, AdminClaimDetail, AdminClaimDetailDto, AdminClaimDto,
  AdminClaimsPage, AdminClaimsPageDto, AdminClaimsQuery, AdminCreateClaimRequest,
  AdminRefuseClaimRequest,
} from './admin-claims-api.models';

@Injectable({ providedIn: 'root' })
/** Frontière HTTP de création, lecture, décision et suivi logistique des Claims Admin. */
export class AdminClaimsApiService {
  private readonly http = inject(HttpClient);

  list(query: AdminClaimsQuery): Observable<AdminClaimsPage> {
    let params = new HttpParams().set('page', query.page).set('limit', query.limit);
    if (query.status !== null) params = params.set('status', query.status);
    // L'API reçoit la référence métier FS-… afin d'aligner le filtre avec ce que l'Admin voit.
    if (query.orderNumber !== null) params = params.set('order_number', query.orderNumber);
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
  // Accept/Refuse portent la décision ; l'outcome demandé à Accept choisit son traitement concret.
  acceptClaim(id: string, request: AdminAcceptClaimRequest): Observable<AdminClaimDetail> {
    return this.http.post<AdminClaimDetailDto>(`/admin/claims/${id}/accept`, request, {
      headers: { 'Content-Type': 'application/json' },
    }).pipe(map(mapAdminClaimDetail));
  }
  refuseClaim(id: string, request: AdminRefuseClaimRequest): Observable<AdminClaimDetail> {
    return this.http.post<AdminClaimDetailDto>(`/admin/claims/${id}/refuse`, request, {
      headers: { 'Content-Type': 'application/json' },
    }).pipe(map(mapAdminClaimDetail));
  }
  // Les transitions Replacement retournent le détail complet, incluant la chronologie mise à jour.
  prepareReplacement(id: string): Observable<AdminClaimDetail> {
    return this.http.post<AdminClaimDetailDto>(`/admin/replacements/${id}/prepare`, {}, {
      headers: { 'Content-Type': 'application/json' },
    }).pipe(map(mapAdminClaimDetail));
  }
  deliverReplacement(id: string): Observable<AdminClaimDetail> {
    return this.http.post<AdminClaimDetailDto>(`/admin/replacements/${id}/deliver`, {}, {
      headers: { 'Content-Type': 'application/json' },
    }).pipe(map(mapAdminClaimDetail));
  }
}
