import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';

import { FormatService } from '../../../../../core/i18n/format.service';
import { LocaleService } from '../../../../../core/i18n/locale.service';
import { ShopHeader } from '../../../shell/shop-header/shop-header';
import { ClientInvoicesApiService } from '../../data-access/client-invoices-api.service';
import {
  clientPaymentModeKey,
  clientPaymentStatusKey,
  clientTotalWeightValue,
} from '../../models/client-order-formatters';
import { ClientInvoice, ClientInvoiceItem } from '../../models/client-invoices.models';

@Component({
  selector: 'app-client-invoice',
  imports: [MatButtonModule, MatProgressSpinnerModule, RouterLink, ShopHeader, TranslocoPipe],
  templateUrl: './client-invoice.html',
  styleUrl: './client-invoice.scss',
})
/** Affiche le document financier historique associé à l'Order de la route. */
export class ClientInvoicePage {
  private readonly api = inject(ClientInvoicesApiService);
  private readonly format = inject(FormatService);
  private readonly locale = inject(LocaleService);
  private readonly transloco = inject(TranslocoService);
  readonly orderId = inject(ActivatedRoute).snapshot.paramMap.get('id') ?? '';
  readonly invoice = signal<ClientInvoice | null>(null);
  readonly loading = signal(true);
  readonly notFound = signal(false);
  readonly error = signal(false);
  readonly logoFailed = signal(false);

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

  money(cents: string): string { return this.format.formatCurrency(cents); }
  civilDate(value: string): string { return this.format.formatDate(value); }
  percent(value: string): string { return this.format.formatPercent(value); }
  paymentLabel(mode: string, status: string): string {
    return this.translate('shop.orders.payment.combined', {
      mode: this.translate(clientPaymentModeKey(mode)),
      status: this.translate(clientPaymentStatusKey(status)),
    });
  }
  cashRounding(cents: string): string {
    const value = BigInt(cents);
    return value > 0n ? `+${this.format.formatCurrency(value)}` : this.format.formatCurrency(value);
  }
  creditApplied(cents: string): string {
    return this.format.formatCurrency(-BigInt(cents));
  }
  lineQuantity(item: ClientInvoiceItem): string {
    return item.pricingModel === 'PACKAGE_V2'
      ? this.format.formatDecimal(item.quantity)
      : this.format.formatQuantity(item.quantity, item.productUnit);
  }
  linePrice(item: ClientInvoiceItem): string {
    const money = this.format.formatCurrency(item.unitPriceCents);
    return item.pricingModel === 'PACKAGE_V2'
      ? `${money}/${this.format.unitLabel(item.productUnit)}`
      : money;
  }
  packageWeight(item: ClientInvoiceItem): string | null {
    return item.pricingModel === 'PACKAGE_V2'
      && item.productUnit === 'KG'
      && item.packageWeightKg !== null
      ? this.format.formatQuantity(item.packageWeightKg, 'KG')
      : null;
  }
  totalWeight(item: ClientInvoiceItem): string | null {
    const value = clientTotalWeightValue(item);
    return value === null ? null : this.format.formatQuantity(value, 'KG');
  }

  private translate(key: string, params?: Record<string, string>): string {
    this.locale.activeLanguage();
    return this.transloco.translate(key, params);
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
