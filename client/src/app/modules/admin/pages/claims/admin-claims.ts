import { DatePipe } from '@angular/common';
import { Component, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { AdminClaimsApiService } from '../../data-access/admin-claims-api.service';
import { AdminClaimStatus, AdminClaimSummary } from '../../data-access/admin-claims-api.models';
import { adminClaimReasonLabel, adminClaimStatusLabel } from '../../shared/admin-formatters';
import { formatProductQuantity } from '../../shared/product-quantity-display';

const ORDER_NUMBER = /^FS-[0-9]{8}-[A-Z0-9]{6}$/;

@Component({
  selector: 'app-admin-claims',
  imports: [DatePipe, MatButtonModule, ReactiveFormsModule, RouterLink],
  templateUrl: './admin-claims.html',
  styleUrl: './admin-claims.scss',
})
/** Liste les Claims avec pagination, statut et numéro métier de commande conservés dans l'URL. */
export class AdminClaimsPage implements OnInit {
  private readonly api = inject(AdminClaimsApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private loadGeneration = 0;

  readonly items = signal<readonly AdminClaimSummary[]>([]);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly page = signal(1);
  readonly total = signal('0');
  readonly status = signal<AdminClaimStatus | null>(null);
  readonly orderNumber = new FormControl('', { nonNullable: true });
  readonly orderFilterInvalid = signal(false);
  readonly reasonLabel = adminClaimReasonLabel;
  readonly statusLabel = adminClaimStatusLabel;
  readonly formatQuantity = formatProductQuantity;

  ngOnInit(): void {
    this.route.queryParamMap.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
      const page = Number(params.get('page') ?? '1');
      const status = params.get('status');
      // order_number correspond à la référence FS-… visible et communiquée, pas à l'identifiant DB de l'Order.
      const orderNumber = params.get('order_number') ?? '';
      this.page.set(Number.isSafeInteger(page) && page > 0 ? page : 1);
      this.status.set(isStatus(status) ? status : null);
      this.orderNumber.setValue(ORDER_NUMBER.test(orderNumber) ? orderNumber : '', { emitEvent: false });
      this.orderFilterInvalid.set(orderNumber !== '' && !ORDER_NUMBER.test(orderNumber));
      this.load();
    });
  }
  selectStatus(status: AdminClaimStatus | null): void {
    if (status !== this.status()) this.navigate(1, status, this.orderNumber.value);
  }
  // Une forme invalide bloque la recherche ; une forme valide sans correspondance produit simplement une liste vide.
  applyOrderFilter(): void {
    const value = this.orderNumber.value.trim();
    this.orderFilterInvalid.set(value !== '' && !ORDER_NUMBER.test(value));
    if (!this.orderFilterInvalid()) this.navigate(1, this.status(), value);
  }
  previous(): void { if (!this.loading() && this.page() > 1) this.navigate(this.page() - 1, this.status(), this.orderNumber.value); }
  next(): void { if (!this.loading() && this.hasNext()) this.navigate(this.page() + 1, this.status(), this.orderNumber.value); }
  hasNext(): boolean { return BigInt(this.page()) * 40n < BigInt(this.total()); }
  retry(): void { if (!this.loading()) this.load(); }
  customer(item: AdminClaimSummary): string {
    return item.order.customerName ?? item.order.customerNumber ?? item.order.customerEmail ?? `Client ${item.order.customerUserId}`;
  }
  private navigate(page: number, status: AdminClaimStatus | null, orderNumber: string): void {
    void this.router.navigate([], { relativeTo: this.route, queryParams: {
      page: page === 1 ? null : page, status, order_number: orderNumber === '' ? null : orderNumber,
    } });
  }
  // La génération empêche une réponse plus ancienne de remplacer les résultats du filtre courant.
  private load(): void {
    const generation = ++this.loadGeneration;
    this.loading.set(true); this.error.set(false);
    this.api.list({ page: this.page(), limit: 40, status: this.status(), orderNumber: this.orderNumber.value || null }).subscribe({
      next: (result) => { if (generation !== this.loadGeneration) return; this.items.set(result.items); this.total.set(result.total); this.loading.set(false); },
      error: () => { if (generation !== this.loadGeneration) return; this.items.set([]); this.total.set('0'); this.loading.set(false); this.error.set(true); },
    });
  }
}
function isStatus(value: string | null): value is AdminClaimStatus { return value === 'OPEN' || value === 'ACCEPTED' || value === 'REFUSED'; }
