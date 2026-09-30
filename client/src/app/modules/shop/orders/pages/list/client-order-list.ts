import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, OnDestroy, signal } from '@angular/core';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';

import { FormatService } from '../../../../../core/i18n/format.service';
import { SessionState } from '../../../../../core/session/session-state';
import { EmployeeCompanyContext } from '../../../shell/employee-company-context/employee-company-context';
import { ShopHeader } from '../../../shell/shop-header/shop-header';
import { ClientOrdersApiService } from '../../data-access/client-orders-api.service';
import { clientOrderStatusKey, clientPaymentModeKey, clientPaymentStatusKey } from '../../models/client-order-formatters';
import { ClientOrderPage } from '../../models/client-orders.models';

@Component({
  selector: 'app-client-order-list',
  imports: [
    EmployeeCompanyContext,
    MatButtonModule,
    MatProgressSpinnerModule,
    RouterLink,
    ShopHeader,
    TranslocoPipe,
  ],
  templateUrl: './client-order-list.html',
  styleUrl: './client-order-list.scss',
})
/** Orchestre les états de liste et garde la pagination partageable dans l'URL. */
export class ClientOrderListPage implements OnDestroy {
  private readonly api = inject(ClientOrdersApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly session = inject(SessionState);
  private readonly format = inject(FormatService);
  private readonly transloco = inject(TranslocoService);
  private readonly subscription = new Subscription();
  readonly page = signal(1);
  readonly limit = 40;
  readonly result = signal<ClientOrderPage | null>(null);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly canShop = computed(() => this.session.identity()?.role === 'USER');
  readonly isEmployee = computed(() => this.session.identity()?.role === 'EMPLOYEE');
  readonly hasNext = computed(() => {
    const result = this.result();
    // total reste une chaîne exacte ; BigInt évite de borner artificiellement la pagination aux
    // entiers sûrs de JavaScript.
    return result !== null && BigInt(result.page) * BigInt(result.limit) < BigInt(result.total);
  });
  readonly statusLabel = (status: string) => this.transloco.translate(clientOrderStatusKey(status));
  readonly money = (cents: string) => this.format.formatCurrency(cents);
  readonly dateTime = (value: Date) => this.format.formatDateTime(value);
  readonly paymentLabel = (mode: string, status: string, orderStatus: string) => {
    if (orderStatus === 'CANCELLED') return this.transloco.translate('shop.orders.payment.cancelled');
    return this.transloco.translate('shop.orders.payment.combined', {
      mode: this.transloco.translate(clientPaymentModeKey(mode)),
      status: this.transloco.translate(clientPaymentStatusKey(status)),
    });
  };

  constructor() {
    // La query string est la source de la page courante, ce qui conserve navigation navigateur
    // et liens partageables sans état de pagination parallèle.
    this.subscription.add(this.route.queryParamMap.subscribe((params) => {
      this.page.set(parsePage(params.get('page')));
      this.load();
    }));
  }

  ngOnDestroy(): void { this.subscription.unsubscribe(); }
  retry(): void { if (!this.loading()) this.load(); }
  previous(): void { if (!this.loading() && this.page() > 1) this.navigate(this.page() - 1); }
  next(): void { if (!this.loading() && this.hasNext()) this.navigate(this.page() + 1); }

  private navigate(page: number): void {
    void this.router.navigate([], { relativeTo: this.route, queryParams: page === 1 ? {} : { page } });
  }

  private load(): void {
    this.loading.set(true);
    this.error.set(false);
    this.api.listOrders(this.page(), this.limit).subscribe({
      next: (result) => { this.result.set(result); this.loading.set(false); },
      error: (_failure: HttpErrorResponse) => { this.loading.set(false); this.error.set(true); },
    });
  }
}

function parsePage(value: string | null): number {
  if (value === null || !/^[1-9][0-9]*$/.test(value)) return 1;
  let result = 0;
  for (const digit of value) {
    result = result * 10 + digit.charCodeAt(0) - 48;
    if (!Number.isSafeInteger(result)) return 1;
  }
  return result;
}
