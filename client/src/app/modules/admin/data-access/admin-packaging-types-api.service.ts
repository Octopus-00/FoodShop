import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { mapAdminPackagingTypes } from './admin-packaging-types-api.mapper';
import { AdminPackagingType } from './admin-packaging-types-api.models';

@Injectable({ providedIn: 'root' })
export class AdminPackagingTypesApiService {
  private readonly http = inject(HttpClient);

  listActive(): Observable<readonly AdminPackagingType[]> {
    return this.http.get<unknown>('/admin/packaging-types').pipe(map(mapAdminPackagingTypes));
  }
}
