import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { mapAdminCreatedUserEnvelope, mapAdminUserDetailEnvelope, mapAdminUserPage } from './admin-users-api.mapper';
import {
  AdminCreatedUser,
  AdminCreateUserRequest,
  AdminUpdateUserRequest,
  AdminUserDetail,
  AdminUserPage,
  AdminUserPageDto,
  AdminUserQuery,
} from './admin-users-api.models';

@Injectable({ providedIn: 'root' })
/** Regroupe les lectures et mutations Admin des comptes, invitations, mots de passe et statuts. */
export class AdminUsersApiService {
  private readonly http = inject(HttpClient);

  list(query: AdminUserQuery): Observable<AdminUserPage> {
    let params = new HttpParams().set('page', query.page).set('limit', query.limit);
    if (query.search) params = params.set('q', query.search);
    if (query.role) params = params.set('role', query.role);
    if (query.customerType) params = params.set('customer_type', query.customerType);
    if (query.active) params = params.set('active', query.active);
    return this.http.get<AdminUserPageDto>('/admin/users', { params }).pipe(map(mapAdminUserPage));
  }

  createUser(input: AdminCreateUserRequest): Observable<AdminCreatedUser> {
    return this.http.post<unknown>('/admin/users', input).pipe(map(mapAdminCreatedUserEnvelope));
  }

  getUser(id: string): Observable<AdminUserDetail> {
    return this.http.get<unknown>(`/admin/users/${id}`).pipe(map(mapAdminUserDetailEnvelope));
  }

  updateUser(id: string, input: AdminUpdateUserRequest): Observable<AdminUserDetail> {
    return this.http.put<unknown>(`/admin/users/${id}`, input).pipe(map(mapAdminUserDetailEnvelope));
  }

  deactivateUser(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/users/${id}/deactivate`, { expected_updated_at: expectedUpdatedAt });
  }

  activateUser(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/users/${id}/activate`, { expected_updated_at: expectedUpdatedAt });
  }

  resendPasswordInvitation(id: string): Observable<void> {
    return this.http.post<void>(`/admin/users/${id}/password-invitation`, null);
  }

  sendPasswordReset(id: string): Observable<void> {
    return this.http.post<void>(`/admin/users/${id}/password-reset`, null);
  }
}
