import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { mapAdminOrdersCursorPage, mapAdminOrdersPage } from './admin-orders-api.mapper';
import { mapAdminOrderDetail } from './admin-order-detail-api.mapper';
import { AdminOrderDetail, AdminOrderDetailDto } from './admin-order-detail-api.models';
import {
  AdminOrdersPage,
  AdminOrdersPageDto,
  AdminOrderStatusFilter,
  AdminOrdersCursorPage,
  AdminOrdersCursorPageDto,
  AdminOrdersCursorRequest,
} from './admin-orders-api.models';
import { AdminDeliveredPackagingInput } from './admin-packaging-types-api.models';

@Injectable({ providedIn: 'root' })
/** Frontière HTTP des projections Order Admin, de leur workflow et des mutations de lignes. */
export class AdminOrdersApiService {
  private readonly http = inject(HttpClient);

  list(page: number, limit: number, status: AdminOrderStatusFilter): Observable<AdminOrdersPage> {
    let params = new HttpParams().set('page', page).set('limit', limit);
    if (status !== null) {
      params = params.set('status', status);
    }
    return this.http
      .get<AdminOrdersPageDto>('/admin/orders', { params })
      .pipe(map(mapAdminOrdersPage));
  }

  // Seuls les filtres présents sont sérialisés ; le curseur demeure opaque pour le frontend.
  listCursor(filter: AdminOrdersCursorRequest): Observable<AdminOrdersCursorPage> {
    let params = new HttpParams().set('mode', 'cursor').set('limit', filter.limit);
    if (filter.cursor !== undefined) params = params.set('cursor', filter.cursor);
    if (filter.status !== undefined) params = params.set('status', filter.status);
    if (filter.q !== undefined) params = params.set('q', filter.q);
    if (filter.customerType !== undefined) params = params.set('customer_type', filter.customerType);
    if (filter.createdFrom !== undefined) params = params.set('created_from', filter.createdFrom);
    if (filter.createdTo !== undefined) params = params.set('created_to', filter.createdTo);
    return this.http.get<AdminOrdersCursorPageDto>('/admin/orders', { params })
      .pipe(map(mapAdminOrdersCursorPage));
  }

  getOrder(id: string): Observable<AdminOrderDetail> {
    return this.http.get<AdminOrderDetailDto>(`/admin/orders/${id}`).pipe(map(mapAdminOrderDetail));
  }

  validateOrder(id: string): Observable<void> {
    return this.http.post<void>(`/admin/orders/${id}/validate`, null);
  }

  // expected_updated_at empêche une transition fondée sur une version devenue obsolète.
  markPaid(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/orders/${id}/mark-paid`, {
      expected_updated_at: expectedUpdatedAt,
    });
  }

  startPreparation(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/orders/${id}/start-preparation`, {
      expected_updated_at: expectedUpdatedAt,
    });
  }

  startDelivery(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/orders/${id}/start-delivery`, {
      expected_updated_at: expectedUpdatedAt,
    });
  }

  markDelivered(id: string, expectedUpdatedAt: string, packaging?: readonly AdminDeliveredPackagingInput[]): Observable<void> {
    const body: { expected_updated_at: string; packaging?: readonly { packaging_type_id: string; delivered_quantity: number; returned_quantity: number }[] } = {
      expected_updated_at: expectedUpdatedAt,
    };
    if (packaging !== undefined) {
      body.packaging = packaging.map((item) => ({
        packaging_type_id: item.packagingTypeId,
        delivered_quantity: item.deliveredQuantity,
        returned_quantity: item.returnedQuantity,
      }));
    }
    return this.http.post<void>(`/admin/orders/${id}/mark-delivered`, body);
  }

  cancelOrder(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.post<void>(`/admin/orders/${id}/cancel`, {
      expected_updated_at: expectedUpdatedAt,
    });
  }

  // Chaque mutation renvoie le snapshot Order complet recalculé par l'autorité backend.
  addOrderItem(
    orderId: string,
    productId: string,
    quantity: string,
    expectedUpdatedAt: string,
  ): Observable<AdminOrderDetail> {
    return this.http
      .post<AdminOrderDetailDto>(`/admin/orders/${orderId}/items`, {
        product_id: productId,
        quantity,
        expected_updated_at: expectedUpdatedAt,
      })
      .pipe(map(mapAdminOrderDetail));
  }

  updateOrderItem(
    orderId: string,
    itemId: string,
    quantity: string,
    expectedUpdatedAt: string,
  ): Observable<AdminOrderDetail> {
    return this.http
      .patch<AdminOrderDetailDto>(`/admin/orders/${orderId}/items/${itemId}`, {
        quantity,
        expected_updated_at: expectedUpdatedAt,
      })
      .pipe(map(mapAdminOrderDetail));
  }

  removeOrderItem(
    orderId: string,
    itemId: string,
    expectedUpdatedAt: string,
  ): Observable<AdminOrderDetail> {
    return this.http
      .request<AdminOrderDetailDto>('DELETE', `/admin/orders/${orderId}/items/${itemId}`, {
        body: { expected_updated_at: expectedUpdatedAt },
      })
      .pipe(map(mapAdminOrderDetail));
  }
}
