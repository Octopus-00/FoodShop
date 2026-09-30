import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { AdminInvoice } from './admin-invoices-api.models';
import { apiUrl } from '../../../core/http/api-url';

@Injectable({ providedIn: 'root' })
/** Charge la facture d'une Order et pilote la génération de son PDF côté serveur. */
export class AdminInvoicesApiService {
  private readonly http = inject(HttpClient);
  getByOrder(orderId: string): Observable<AdminInvoice> {
    return this.http.get<AdminInvoice>(`/admin/orders/${orderId}/invoice`).pipe(map(validateInvoice));
  }

  generatePdf(orderId: string): Observable<{ readonly has_pdf: boolean }> {
    return this.http.post<{ readonly has_pdf: boolean }>(`/admin/orders/${orderId}/invoice/pdf`, null);
  }

  pdfUrl(orderId: string): string {
    return apiUrl(`/admin/orders/${encodeURIComponent(orderId)}/invoice/pdf`);
  }
}

const CENTS = /^(0|[1-9][0-9]{0,20})$/;
const PACKAGE_QUANTITY = /^[1-9][0-9]*(?:\.0+)?$/;

// La validation protège les invariants de totaux et la coexistence des quantités LEGACY/PACKAGE_V2.
function validateInvoice(invoice: AdminInvoice): AdminInvoice {
  const delta = invoice.totals?.cash_rounding_cents;
  const policy = invoice.totals?.total_ttc_rounding_policy;
  const total = invoice.totals?.total_ttc_cents;
  const credit = invoice.totals?.credit_applied_cents;
  const due = invoice.totals?.amount_due_cents;
  if (
    typeof delta !== 'string' ||
    !/^-?[0-2]$/.test(delta) ||
    (policy !== 'CENT' && policy !== 'CASH_0_05') ||
    (policy === 'CENT' && delta !== '0') ||
    typeof total !== 'string' ||
    !CENTS.test(total) ||
    typeof credit !== 'string' ||
    !CENTS.test(credit) ||
    typeof due !== 'string' ||
    !CENTS.test(due) ||
    BigInt(credit) + BigInt(due) !== BigInt(total)
  ) {
    throw new TypeError('Invalid admin invoice totals');
  }
  if (!Array.isArray(invoice.items)) throw new TypeError('Invalid admin invoice items');
  for (const item of invoice.items) {
    if (item.pricing_model !== 'LEGACY' && item.pricing_model !== 'PACKAGE_V2') {
      throw new TypeError('Invalid admin invoice pricing model');
    }
    if (typeof item.quantity !== 'string' || (item.pricing_model === 'PACKAGE_V2' && !PACKAGE_QUANTITY.test(item.quantity))) {
      throw new TypeError('Invalid admin invoice quantity');
    }
  }
  const logoUrl = invoice.seller?.logo_url;
  if (logoUrl === undefined || logoUrl === null) return invoice;
  return {
    ...invoice,
    seller: {
      ...invoice.seller,
      logo_url: apiUrl(logoUrl),
    },
  };
}
