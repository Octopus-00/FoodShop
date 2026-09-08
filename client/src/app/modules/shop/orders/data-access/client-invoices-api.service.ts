import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { ClientInvoice } from '../models/client-invoices.models';
import { mapClientInvoice } from './client-invoices-api.mapper';

@Injectable({ providedIn: 'root' })
export class ClientInvoicesApiService {
  private readonly http = inject(HttpClient);

  getInvoice(orderId: string): Observable<ClientInvoice> {
    return this.http.get<unknown>(`/orders/${encodeURIComponent(orderId)}/invoice`).pipe(map(mapClientInvoice));
  }

  invoiceLogoUrl(orderId: string): string {
    return `/orders/${encodeURIComponent(orderId)}/invoice/logo`;
  }

  invoicePdfUrl(orderId: string): string {
    return `/orders/${encodeURIComponent(orderId)}/invoice/pdf`;
  }
}
