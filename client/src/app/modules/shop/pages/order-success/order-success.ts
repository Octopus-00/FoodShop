import { DOCUMENT } from '@angular/common';
import { Component, computed, inject } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';

import { FormatService } from '../../../../core/i18n/format.service';
import { LocaleService } from '../../../../core/i18n/locale.service';
import { ShopHeader } from '../../shell/shop-header/shop-header';

@Component({
  selector: 'app-order-success',
  imports: [MatButtonModule, RouterLink, ShopHeader, TranslocoPipe],
  templateUrl: './order-success.html',
  styleUrl: './order-success.scss',
})
export class OrderSuccessPage {
  private readonly route = inject(ActivatedRoute);
  private readonly document = inject(DOCUMENT);
  private readonly format = inject(FormatService);
  private readonly locale = inject(LocaleService);
  readonly orderNumber = this.route.snapshot.paramMap.get('orderNumber') ?? '';
  private readonly navigationState = this.document.defaultView?.history.state;
  // Le paramètre rend la référence durable après refresh, tandis que history.state distingue
  // une navigation issue du Checkout d'une URL de succès saisie directement.
  readonly confirmed = confirmedOrderFromHistory(this.navigationState) === this.orderNumber;
  readonly orderId = this.confirmed ? confirmedOrderIDFromHistory(this.navigationState) : null;
  private readonly definitiveTotalCents = this.confirmed
    ? definitiveTotalCentsFromHistory(this.navigationState)
    : null;
  readonly definitiveTotal = computed(() => {
    this.locale.activeLanguage();
    return this.definitiveTotalCents === null
      ? null
      : this.format.formatCurrency(this.definitiveTotalCents);
  });
}

function confirmedOrderIDFromHistory(value: unknown): string | null {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) return null;
  const id = (value as Record<string, unknown>)['confirmedOrderId'];
  return typeof id === 'string' && /^[1-9][0-9]*$/.test(id) ? id : null;
}

function confirmedOrderFromHistory(value: unknown): string | null {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return null;
  }
  const orderNumber = (value as Record<string, unknown>)['confirmedOrderNumber'];
  return typeof orderNumber === 'string' && orderNumber !== '' ? orderNumber : null;
}

function definitiveTotalCentsFromHistory(value: unknown): string | null {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return null;
  }
  const total = (value as Record<string, unknown>)['totalTtcCents'];
  if (typeof total !== 'string' || !/^(0|[1-9][0-9]*)$/.test(total)) {
    return null;
  }
  return total;
}
