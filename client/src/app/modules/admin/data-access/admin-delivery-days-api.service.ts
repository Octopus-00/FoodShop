import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import {
  DeliveryDaysConfiguration,
  mapDeliveryDays,
  UpdateDeliveryDaysRequest,
} from './admin-delivery-days.models';

@Injectable({ providedIn: 'root' })
/** Frontière HTTP de la configuration hebdomadaire générale des livraisons. */
export class AdminDeliveryDaysApiService {
  private readonly http = inject(HttpClient);

  getDeliveryDays(): Observable<DeliveryDaysConfiguration> {
    return this.http
      .get<unknown>('/admin/settings/delivery-days')
      .pipe(map(mapDeliveryDays));
  }

  updateDeliveryDays(input: UpdateDeliveryDaysRequest): Observable<DeliveryDaysConfiguration> {
    return this.http
      .put<unknown>('/admin/settings/delivery-days', input)
      .pipe(map(mapDeliveryDays));
  }
}
