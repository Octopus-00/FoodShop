import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { ClientOrderDetail, ClientOrderPage } from '../models/client-orders.models';
import { mapClientOrderDetail, mapClientOrderPage } from './client-orders-api.mapper';

@Injectable({ providedIn: 'root' })
/** Transporte la liste et le détail des Orders historiques visibles par la session courante. */
export class ClientOrdersApiService {
  private readonly http = inject(HttpClient);

  listOrders(page: number, limit: number): Observable<ClientOrderPage> {
    const params = new HttpParams().set('page', page).set('limit', limit);
    return this.http.get<unknown>('/orders', { params }).pipe(map(mapClientOrderPage));
  }

  getOrder(id: string): Observable<ClientOrderDetail> {
    return this.http.get<unknown>(`/orders/${id}`).pipe(map(mapClientOrderDetail));
  }
}
