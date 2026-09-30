import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';

import { FormatService } from '../../../../../core/i18n/format.service';
import { LocaleService } from '../../../../../core/i18n/locale.service';
import { SessionState } from '../../../../../core/session/session-state';
import { ShopHeader } from '../../../shell/shop-header/shop-header';
import { ClientOrdersApiService } from '../../data-access/client-orders-api.service';
import {
  clientOrderStatusKey,
  clientPaymentModeKey,
  clientPaymentStatusKey,
  clientTotalWeightValue,
  publicOrderEventKey,
} from '../../models/client-order-formatters';
import { ClientOrderDetail, ClientOrderItem } from '../../models/client-orders.models';

@Component({
  selector: 'app-client-order-detail',
  imports: [MatButtonModule, MatProgressSpinnerModule, RouterLink, ShopHeader, TranslocoPipe],
  templateUrl: './client-order-detail.html',
  styleUrl: './client-order-detail.scss',
})
/** Présente l'Order historique identifiée par l'ID technique de la route. */
export class ClientOrderDetailPage {
  private readonly api = inject(ClientOrdersApiService);
  private readonly session = inject(SessionState);
  private readonly format = inject(FormatService);
  private readonly locale = inject(LocaleService);
  private readonly transloco = inject(TranslocoService);
  private readonly id = inject(ActivatedRoute).snapshot.paramMap.get('id') ?? '';
  private requestVersion = 0;
  readonly order = signal<ClientOrderDetail | null>(null);
  readonly loading = signal(true);
  readonly notFound = signal(false);
  readonly error = signal(false);
  readonly title = computed(() => {
    this.locale.activeLanguage();
    return this.order()?.orderNumber ?? this.transloco.translate('shop.orders.detail.fallbackTitle');
  });
  readonly canViewInvoice = computed(() => {
    // Le lien adapte la navigation au profil ; le guard et surtout l'API restent autoritaires.
    const identity = this.session.identity();
    return identity?.role === 'USER'
      && (identity.customerType === 'INDIVIDUAL' || identity.customerType === 'COMPANY');
  });

  constructor() { this.load(); }

  refresh(): void { if (!this.loading()) this.load(); }
  money(cents: string | number): string { return this.format.formatCurrency(cents); }
  dateTime(value: Date): string { return this.format.formatDateTime(value); }
  percent(value: string): string { return this.format.formatPercent(value); }
  statusLabel(status: string): string { return this.translate(clientOrderStatusKey(status)); }
  eventLabel(event: string): string { return this.translate(publicOrderEventKey(event)); }
  paymentLabel(mode: string, status: string, orderStatus: string): string {
    if (orderStatus === 'CANCELLED') return this.translate('shop.orders.payment.cancelled');
    return this.translate('shop.orders.payment.combined', {
      mode: this.translate(clientPaymentModeKey(mode)),
      status: this.translate(clientPaymentStatusKey(status)),
    });
  }
  cashRounding(cents: string): string {
    const value = BigInt(cents);
    return value > 0n ? `+${this.format.formatCurrency(value)}` : this.format.formatCurrency(value);
  }
  lineQuantity(item: ClientOrderItem): string {
    return item.pricingModel === 'PACKAGE_V2'
      ? this.format.formatDecimal(item.quantity)
      : this.format.formatQuantity(item.quantity, item.productUnit);
  }
  linePrice(item: ClientOrderItem): string {
    const money = this.format.formatCurrency(item.unitPriceCents);
    return item.pricingModel === 'PACKAGE_V2'
      ? `${money}/${this.format.unitLabel(item.productUnit)}`
      : money;
  }
  packageWeight(item: ClientOrderItem): string | null {
    return item.pricingModel === 'PACKAGE_V2'
      && item.productUnit === 'KG'
      && item.packageWeightKg !== null
      ? this.format.formatQuantity(item.packageWeightKg, 'KG')
      : null;
  }
  totalWeight(item: ClientOrderItem): string | null {
    const value = clientTotalWeightValue(item);
    return value === null ? null : this.format.formatQuantity(value, 'KG');
  }

  private translate(key: string, params?: Record<string, string>): string {
    this.locale.activeLanguage();
    return this.transloco.translate(key, params);
  }

  private load(): void {
    // Version et userId empêchent une réponse tardive d'une ancienne session d'alimenter le
    // détail visible après un changement d'utilisateur.
    const requestVersion = ++this.requestVersion;
    const userId = this.session.identity()?.userId ?? null;
    this.order.set(null);
    this.loading.set(true);
    this.notFound.set(false);
    this.error.set(false);
    this.api.getOrder(this.id).subscribe({
      next: (order) => {
        if (!this.isCurrent(requestVersion, userId)) return;
        this.order.set(order);
        this.loading.set(false);
      },
      error: (failure: HttpErrorResponse) => {
        if (!this.isCurrent(requestVersion, userId)) return;
        this.loading.set(false);
        if (failure.status === 404) this.notFound.set(true);
        else this.error.set(true);
      },
    });
  }

  private isCurrent(requestVersion: number, userId: string | null): boolean {
    return requestVersion === this.requestVersion && this.session.identity()?.userId === userId;
  }
}
