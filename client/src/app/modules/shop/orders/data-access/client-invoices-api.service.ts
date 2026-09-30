import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { ClientInvoice } from '../models/client-invoices.models';
import { mapClientInvoice } from './client-invoices-api.mapper';
import { apiUrl } from '../../../../core/http/api-url';

@Injectable({ providedIn: 'root' })
/** Charge l'Invoice persistée et construit les routes binaires associées à cette Order. */
export class ClientInvoicesApiService {
  private readonly http = inject(HttpClient);

  getInvoice(orderId: string): Observable<ClientInvoice> {
    return this.http.get<unknown>(`/orders/${encodeURIComponent(orderId)}/invoice`).pipe(map(mapClientInvoice));
  }

  invoiceLogoUrl(orderId: string): string {
    // Logo et PDF restent des ressources HTTP séparées du JSON pour conserver leur transport
    // et leur cache de fichiers binaires.
    return apiUrl(`/orders/${encodeURIComponent(orderId)}/invoice/logo`);
  }

  invoicePdfUrl(orderId: string): string {
    return apiUrl(`/orders/${encodeURIComponent(orderId)}/invoice/pdf`);
  }
}
