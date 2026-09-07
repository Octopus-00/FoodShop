import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import { AdminInvoice } from './admin-invoices-api.models';

@Injectable({ providedIn: 'root' })
export class AdminInvoicesApiService {
  private readonly http = inject(HttpClient);
  getByOrder(orderId: string): Observable<AdminInvoice> {
    return this.http.get<AdminInvoice>(`/admin/orders/${orderId}/invoice`);
  }

  generatePdf(orderId: string): Observable<{ readonly has_pdf: boolean }> {
    return this.http.post<{ readonly has_pdf: boolean }>(`/admin/orders/${orderId}/invoice/pdf`, null);
  }

  pdfUrl(orderId: string): string {
    return `/admin/orders/${encodeURIComponent(orderId)}/invoice/pdf`;
  }
}
