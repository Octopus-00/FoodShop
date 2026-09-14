import { DatePipe } from '@angular/common';
import { Component, computed, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { RouterLink } from '@angular/router';

import { adminPaymentLabel, adminStatusLabel, formatAdminCHF } from '../../shared/admin-formatters';
import { AdminOrder, AdminOrderStatusFilter } from '../../data-access/admin-orders-api.models';
import { AdminOrdersApiService } from '../../data-access/admin-orders-api.service';

@Component({
  selector: 'app-admin-orders',
  imports: [DatePipe, MatButtonModule, RouterLink],
  templateUrl: './admin-orders.html',
  styleUrl: './admin-orders.scss',
})
export class AdminOrdersPage implements OnInit {
  private readonly api = inject(AdminOrdersApiService);
  readonly items = signal<readonly AdminOrder[]>([]);
  readonly page = signal(1);
  readonly limit = 40;
  readonly total = signal('0');
  readonly status = signal<AdminOrderStatusFilter>(null);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly hasNext = computed(
    () => BigInt(this.page()) * BigInt(this.limit) < BigInt(this.total()),
  );

  ngOnInit(): void {
    this.load();
  }

  selectStatus(status: AdminOrderStatusFilter): void {
    if (this.status() === status) return;
    this.status.set(status);
    this.page.set(1);
    this.load();
  }

  previous(): void {
    if (!this.loading() && this.page() > 1) {
      this.page.update((value) => value - 1);
      this.load();
    }
  }
  next(): void {
    if (!this.loading() && this.hasNext()) {
      this.page.update((value) => value + 1);
      this.load();
    }
  }
  retry(): void {
    if (!this.loading()) this.load();
  }

  readonly formatCHF = formatAdminCHF;

  statusLabel(status: string): string {
    return adminStatusLabel(status);
  }

  paymentLabel(order: AdminOrder): string {
    return adminPaymentLabel(order.paymentMode, order.paymentStatus, order.status);
  }

  private load(): void {
    this.loading.set(true);
    this.error.set(false);
    this.api.list(this.page(), this.limit, this.status()).subscribe({
      next: (result) => {
        this.items.set(result.items);
        this.total.set(result.total);
        this.loading.set(false);
      },
      error: () => {
        this.items.set([]);
        this.error.set(true);
        this.loading.set(false);
      },
    });
  }
}
