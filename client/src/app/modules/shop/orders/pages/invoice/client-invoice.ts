import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { ActivatedRoute, RouterLink } from '@angular/router';

import { ShopHeader } from '../../../shell/shop-header/shop-header';
import { ClientInvoicesApiService } from '../../data-access/client-invoices-api.service';
import { clientCashRounding, clientCivilDate, clientLinePrice, clientLineQuantity, clientMoney, clientPackageWeight, clientQuantity, clientTotalWeight } from '../../models/client-order-formatters';
import { ClientInvoice } from '../../models/client-invoices.models';

@Component({
  selector: 'app-client-invoice',
  imports: [MatButtonModule, MatProgressSpinnerModule, RouterLink, ShopHeader],
  templateUrl: './client-invoice.html',
  styleUrl: './client-invoice.scss',
})
/** Affiche le document financier historique associé à l'Order de la route. */
export class ClientInvoicePage {
  private readonly api = inject(ClientInvoicesApiService);
  readonly orderId = inject(ActivatedRoute).snapshot.paramMap.get('id') ?? '';
  readonly invoice = signal<ClientInvoice | null>(null);
  readonly loading = signal(true);
  readonly notFound = signal(false);
  readonly error = signal(false);
  readonly logoFailed = signal(false);
  readonly money = clientMoney;
  readonly civilDate = clientCivilDate;
  readonly cashRounding = clientCashRounding;
  readonly quantity = clientQuantity;
  readonly lineQuantity = clientLineQuantity;
  readonly linePrice = clientLinePrice;
  readonly packageWeight = clientPackageWeight;
  readonly totalWeight = clientTotalWeight;

  constructor() {
    this.load();
  }

  refresh(): void {
    if (!this.loading()) this.load();
  }

  logoUrl(): string {
    // Le navigateur charge le logo depuis son endpoint seulement si le snapshot annonce sa présence.
    return this.api.invoiceLogoUrl(this.orderId);
  }

  pdfUrl(): string {
    // Le lien laisse le backend servir le PDF persistant ; Angular ne régénère pas la facture.
    return this.api.invoicePdfUrl(this.orderId);
  }

  private load(): void {
    // Un 404 couvre de façon neutre une facture absente ou inaccessible ; les autres erreurs
    // restent réessayables sans fabriquer de document depuis l'Order.
    this.loading.set(true);
    this.notFound.set(false);
    this.error.set(false);
    this.logoFailed.set(false);
    this.api.getInvoice(this.orderId).subscribe({
      next: (invoice) => {
        this.invoice.set(invoice);
        this.loading.set(false);
      },
      error: (failure: HttpErrorResponse) => {
        this.invoice.set(null);
        this.loading.set(false);
        if (failure.status === 404) this.notFound.set(true);
        else this.error.set(true);
      },
    });
  }
}
