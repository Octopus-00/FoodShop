import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { AdminInvoice } from './admin-invoices-api.models';

@Injectable({ providedIn: 'root' })
export class AdminInvoicesApiService {
  private readonly http = inject(HttpClient);
  getByOrder(orderId: string): Observable<AdminInvoice> {
    return this.http.get<AdminInvoice>(`/admin/orders/${orderId}/invoice`).pipe(map(validateInvoiceRounding));
  }

  generatePdf(orderId: string): Observable<{ readonly has_pdf: boolean }> {
    return this.http.post<{ readonly has_pdf: boolean }>(`/admin/orders/${orderId}/invoice/pdf`, null);
  }

  pdfUrl(orderId: string): string {
    return `/admin/orders/${encodeURIComponent(orderId)}/invoice/pdf`;
  }
}

function validateInvoiceRounding(invoice: AdminInvoice): AdminInvoice {
  const delta = invoice.totals?.cash_rounding_cents;
  const policy = invoice.totals?.total_ttc_rounding_policy;
  if (
    typeof delta !== 'string' ||
    !/^-?[0-2]$/.test(delta) ||
    (policy !== 'CENT' && policy !== 'CASH_0_05') ||
    (policy === 'CENT' && delta !== '0')
  ) {
    throw new TypeError('Invalid admin invoice rounding');
  }
  return invoice;
}
