import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { mapAdminDashboard } from './admin-dashboard-api.mapper';
import { AdminDashboard, AdminDashboardDto } from './admin-dashboard-api.models';

@Injectable({ providedIn: 'root' })
/** Frontière HTTP de la synthèse Admin ; les calculs de métriques restent du ressort de l'API. */
export class AdminDashboardApiService {
  private readonly http = inject(HttpClient);
  get(): Observable<AdminDashboard> { return this.http.get<AdminDashboardDto>('/admin/dashboard').pipe(map(mapAdminDashboard)); }
}
