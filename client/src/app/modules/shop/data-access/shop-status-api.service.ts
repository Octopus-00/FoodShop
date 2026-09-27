import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { ShopStatus, ShopStatusDto } from './shop-status-api.models';

@Injectable({ providedIn: 'root' })
/** Lit l'ouverture temporelle autoritaire du Shop Company. */
export class ShopStatusApiService {
  private readonly http = inject(HttpClient);

  getStatus(companyId?: string): Observable<ShopStatus> {
    return this.http
      .get<ShopStatusDto>('/shop/company-status', {
        params: companyId === undefined ? undefined : new HttpParams().set('company_id', companyId),
      })
      .pipe(map(shopStatusFromDto));
  }
}

export function shopStatusFromDto(dto: ShopStatusDto): ShopStatus {
  // Le DTO est validé à l'exécution avant d'alimenter l'état réactif du shell.
  if (typeof dto !== 'object' || dto === null || typeof dto.open !== 'boolean' ||
      typeof dto.timezone !== 'string' || dto.timezone.length === 0 || dto.timezone.length > 100) {
    throw new TypeError('Invalid Shop status response');
  }
  return { open: dto.open, timezone: dto.timezone };
}
