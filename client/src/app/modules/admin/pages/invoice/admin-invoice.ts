import { Component, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { switchMap } from 'rxjs';
import { formatAdminCashRounding, formatAdminCHF } from '../../shared/admin-formatters';
import { AdminInvoice, AdminInvoiceItem } from '../../data-access/admin-invoices-api.models';
import { AdminInvoicesApiService } from '../../data-access/admin-invoices-api.service';
import { formatCivilDate } from '../../../../shared/civil-date';

@Component({ selector:'app-admin-invoice', imports:[MatButtonModule,RouterLink], templateUrl:'./admin-invoice.html', styleUrl:'./admin-invoice.scss' })
/** Présente la facture liée à l'Order et recharge sa projection après génération du PDF. */
export class AdminInvoicePage implements OnInit {
  private readonly api=inject(AdminInvoicesApiService);
  readonly orderId=inject(ActivatedRoute).snapshot.paramMap.get('id')??'';
  readonly invoice=signal<AdminInvoice|null>(null);
  readonly loading=signal(true);
  readonly error=signal('');
  readonly generating=signal(false);
  readonly pdfMessage=signal('');
  readonly pdfError=signal('');
  readonly formatCHF=formatAdminCHF;
  readonly formatCashRounding=formatAdminCashRounding;
  readonly civilDate=formatCivilDate;
  readonly formatQuantity=formatAdminInvoiceQuantity;
  ngOnInit():void { this.api.getByOrder(this.orderId).subscribe({next:value=>{this.invoice.set(value);this.loading.set(false)},error:failure=>{this.loading.set(false);this.error.set(failure.status===404?'Facture introuvable.':'Impossible de charger la facture.')}}); }

  generatePdf(): void {
    if (this.generating()) return;
    this.generating.set(true);
    this.pdfMessage.set('');
    this.pdfError.set('');
    this.api.generatePdf(this.orderId).pipe(switchMap(() => this.api.getByOrder(this.orderId))).subscribe({
      next: value => {
        this.invoice.set(value);
        this.generating.set(false);
        this.pdfMessage.set('PDF de la facture généré.');
      },
      error: () => {
        this.generating.set(false);
        this.pdfError.set('Impossible de générer le PDF de la facture. Réessayez.');
      },
    });
  }

  pdfUrl(): string { return this.api.pdfUrl(this.orderId); }
}

// Seul PACKAGE_V2 représente une quantité entière ; LEGACY conserve sa représentation historique exacte.
export function formatAdminInvoiceQuantity(item: Pick<AdminInvoiceItem, 'pricing_model' | 'quantity'>): string {
  return item.pricing_model === 'PACKAGE_V2' ? item.quantity.replace(/\.0+$/, '') : item.quantity;
}
