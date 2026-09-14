import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, OnDestroy, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';

import { AuthSessionCoordinator } from '../../../../../core/auth/auth-session-coordinator';
import { SessionState } from '../../../../../core/session/session-state';
import { EmployeeCompanyContext } from '../../../components/employee-company-context/employee-company-context';
import { ShopContextService } from '../../../shell/shop-context';
import { ClientOrdersApiService } from '../../data-access/client-orders-api.service';
import { clientMoney, clientOrderStatusLabel, clientPaymentLabel } from '../../models/client-order-formatters';
import { ClientOrderPage } from '../../models/client-orders.models';

@Component({
  selector: 'app-client-order-list',
  imports: [DatePipe, EmployeeCompanyContext, MatButtonModule, MatProgressSpinnerModule, RouterLink],
  templateUrl: './client-order-list.html',
  styleUrl: './client-order-list.scss',
})
export class ClientOrderListPage implements OnDestroy {
  private readonly api = inject(ClientOrdersApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly auth = inject(AuthSessionCoordinator);
  private readonly session = inject(SessionState);
  private readonly shopContext = inject(ShopContextService);
  private readonly subscription = new Subscription();
  readonly page = signal(1);
  readonly limit = 40;
  readonly result = signal<ClientOrderPage | null>(null);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly logoutPending = signal(false);
  readonly logoutError = signal(false);
  readonly canShop = computed(() => this.session.identity()?.role === 'USER');
  readonly isEmployee = computed(() => this.session.identity()?.role === 'EMPLOYEE');
  readonly canViewProfile = computed(
    () =>
      this.session.identity()?.role === 'USER' &&
      this.session.identity()?.customerType === 'INDIVIDUAL',
  );
  readonly hasNext = computed(() => {
    const result = this.result();
    return result !== null && BigInt(result.page) * BigInt(result.limit) < BigInt(result.total);
  });
  readonly statusLabel = clientOrderStatusLabel;
  readonly money = clientMoney;
  readonly paymentLabel = clientPaymentLabel;

  constructor() {
    this.subscription.add(this.route.queryParamMap.subscribe((params) => {
      this.page.set(parsePage(params.get('page')));
      this.load();
    }));
  }

  ngOnDestroy(): void { this.subscription.unsubscribe(); }
  retry(): void { if (!this.loading()) this.load(); }
  previous(): void { if (!this.loading() && this.page() > 1) this.navigate(this.page() - 1); }
  next(): void { if (!this.loading() && this.hasNext()) this.navigate(this.page() + 1); }

  logout(): void {
    if (this.logoutPending()) return;
    this.logoutPending.set(true);
    this.logoutError.set(false);
    this.auth.logout().subscribe({
      next: () => {
        this.shopContext.reset();
        void this.router.navigateByUrl('/login');
      },
      error: () => { this.logoutPending.set(false); this.logoutError.set(true); },
    });
  }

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
