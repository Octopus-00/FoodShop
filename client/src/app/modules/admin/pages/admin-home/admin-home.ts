import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { RouterLink } from '@angular/router';
import { adminStatusLabel, formatAdminCHF } from '../../shared/admin-formatters';
import { AdminDashboardApiService } from '../../data-access/admin-dashboard-api.service';
import { AdminDashboard } from '../../data-access/admin-dashboard-api.models';
import { formatProductQuantity } from '../../shared/product-quantity-display';

@Component({
  selector: 'app-admin-home',
  imports: [DatePipe, MatButtonModule, RouterLink],
  templateUrl: './admin-home.html',
  styleUrl: './admin-home.scss',
})
/** Présente la synthèse calculée par l'API (métriques et stock critique) et les accès aux domaines Admin. */
export class AdminHomePage implements OnInit {
  private readonly api = inject(AdminDashboardApiService);
  readonly dashboard = signal<AdminDashboard | null>(null);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly formatCHF = formatAdminCHF;
  // Le formatter partagé adapte uniquement l'affichage à l'unité ; la quantité API reste inchangée.
  readonly formatQuantity = formatProductQuantity;
  readonly statusLabel = adminStatusLabel;
  ngOnInit(): void { this.load(); }
  retry(): void { if (!this.loading()) this.load(); }
  private load(): void {
    this.loading.set(true); this.error.set(false);
    this.api.get().subscribe({
      next: (value) => { this.dashboard.set(value); this.loading.set(false); },
      error: (_failure: HttpErrorResponse) => { this.dashboard.set(null); this.error.set(true); this.loading.set(false); },
    });
  }
}
