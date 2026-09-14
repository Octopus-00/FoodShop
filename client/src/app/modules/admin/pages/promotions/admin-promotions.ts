import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { ActivatedRoute, Router } from '@angular/router';
import { debounceTime, distinctUntilChanged } from 'rxjs';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { A11yModule } from '@angular/cdk/a11y';
import { AdminPromotionsApiService } from '../../data-access/admin-promotions-api.service';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminProductOption } from '../../data-access/admin-products-api.models';
import {
  AdminPromotion,
  AdminPromotionListItem,
  AdminPromotionListStatus,
  AdminPromotionStatus,
  AdminPromotionWrite,
} from '../../data-access/admin-promotions-api.models';
import { CatalogAudience, catalogAudience, catalogAudienceLabel } from '../../shared/catalog-audience';
@Component({
  selector: 'app-admin-promotions',
  imports: [
    A11yModule,
    DatePipe,
    ReactiveFormsModule,
    MatButtonModule,
    MatInputModule,
    MatSelectModule,
  ],
  templateUrl: './admin-promotions.html',
  styleUrl: './admin-promotions.scss',
})
export class AdminPromotionsPage implements OnInit {
  private readonly api = inject(AdminPromotionsApiService);
  private readonly productsApi = inject(AdminProductsApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroy = inject(DestroyRef);
  private focusOrigin: HTMLElement | null = null;
  readonly items = signal<AdminPromotionListItem[]>([]);
  readonly total = signal(0n);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly page = signal(1);
  readonly dialog = signal(false);
  readonly editing = signal<AdminPromotion | null>(null);
  readonly saving = signal(false);
  readonly message = signal('');
  readonly products = signal<AdminProductOption[]>([]);
  readonly audience = signal<CatalogAudience>('INDIVIDUAL');
  readonly audienceLabel = () => catalogAudienceLabel(this.audience());
  private loadGeneration = 0;
  readonly productSearch = new FormControl('', { nonNullable: true });
  readonly search = new FormControl('', { nonNullable: true });
  readonly status = new FormControl<'' | AdminPromotionListStatus>('', { nonNullable: true });
  readonly form = new FormGroup({
    productId: new FormControl('', { nonNullable: true, validators: Validators.required }),
    price: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, Validators.pattern(/^\d+([.,]\d{1,2})?$/)],
    }),
    active: new FormControl(true, { nonNullable: true }),
    startsAt: new FormControl('', { nonNullable: true }),
    endsAt: new FormControl('', { nonNullable: true }),
  });
  ngOnInit() {
    const q = this.route.snapshot.queryParamMap;
    const rawAudience = q.get('customer_type');
    this.audience.set(catalogAudience(rawAudience));
    this.page.set(Number(q.get('page') ?? 1));
    this.search.setValue(q.get('q') ?? '');
    this.status.setValue((q.get('status') ?? '') as '' | AdminPromotionListStatus);
    this.search.valueChanges
      .pipe(debounceTime(250), distinctUntilChanged(), takeUntilDestroyed(this.destroy))
      .subscribe(() => this.apply());
    this.status.valueChanges.pipe(takeUntilDestroyed(this.destroy)).subscribe(() => this.apply());
    this.productSearch.valueChanges
      .pipe(debounceTime(250), distinctUntilChanged(), takeUntilDestroyed(this.destroy))
      .subscribe((v) => this.lookup(v));
    this.route.queryParamMap.pipe(takeUntilDestroyed(this.destroy)).subscribe((params) => {
      const raw = params.get('customer_type');
      const next = catalogAudience(raw);
      if (raw !== null && raw !== next) {
        void this.router.navigate([], { relativeTo: this.route, queryParams: { customer_type: next }, queryParamsHandling: 'merge', replaceUrl: true });
        return;
      }
      if (next !== this.audience()) {
        this.audience.set(next);
        this.closeAndRestoreFocus();
        this.page.set(1);
        this.load();
      }
    });
    this.load();
  }
  selectAudience(audience: CatalogAudience) {
    if (audience !== this.audience()) void this.router.navigate([], { relativeTo: this.route, queryParams: { customer_type: audience, page: null }, queryParamsHandling: 'merge' });
  }
  load() {
    const generation = ++this.loadGeneration;
    this.loading.set(true);
    this.error.set(false);
    this.api
      .list({ page: this.page(), limit: 40, search: this.search.value, status: this.status.value, customerType: this.audience() })
      .subscribe({
        next: (r) => {
          if (generation !== this.loadGeneration) return;
          this.items.set(r.items);
          this.total.set(r.total);
          this.loading.set(false);
        },
        error: () => {
          if (generation !== this.loadGeneration) return;
          this.error.set(true);
          this.loading.set(false);
        },
      });
  }
  apply() {
    this.page.set(1);
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { customer_type: this.audience(), q: this.search.value || null, status: this.status.value || null, page: null },
      queryParamsHandling: 'merge',
    });
    this.load();
  }
  previous() {
    if (this.page() > 1) {
      this.page.update((x) => x - 1);
      this.load();
    }
  }
  next() {
    if (this.hasNext()) {
      this.page.update((x) => x + 1);
      this.load();
    }
  }
  hasNext() {
    return BigInt(this.page() * 40) < this.total();
  }
  openCreate(event?: Event, product?: AdminPromotionListItem) {
    this.rememberFocus(event);
    this.editing.set(null);
    this.form.reset({ productId: product?.productId ?? '', price: '', active: true, startsAt: '', endsAt: '' });
    this.products.set(product ? [{ id: product.productId, reference: product.reference, name: product.productName, priceCents: product.normalPriceCents, active: true }] : []);
    this.dialog.set(true);
  }
  openEdit(x: AdminPromotion, event?: Event) {
    this.rememberFocus(event);
    this.editing.set(x);
    this.form.reset({
      productId: x.productId,
      price: (x.promotionalPriceCents / 100).toFixed(2),
      active: x.active,
      startsAt: localDate(x.startsAt),
      endsAt: localDate(x.endsAt),
    });
    this.dialog.set(true);
  }
  close() {
    if (!this.saving()) this.closeAndRestoreFocus();
  }
  closeOnEscape(event: Event) {
    if (this.saving()) return;
    event.preventDefault();
    event.stopPropagation();
    this.closeAndRestoreFocus();
  }
  lookup(q: string) {
    if (q.trim().length < 2) {
      this.products.set([]);
      return;
    }
    const audience = this.audience();
    this.productsApi
      .search(q, audience)
      .subscribe({ next: (x) => { if (audience === this.audience()) this.products.set(x); }, error: () => { if (audience === this.audience()) this.products.set([]); } });
  }
  save() {
    if (this.saving() || this.form.invalid) return;
    const v = this.form.getRawValue();
    const cents = parseCents(v.price);
    if (cents === null) return;
    const payload: AdminPromotionWrite = {
      productId: v.productId,
      promotionalPriceNetCents: cents,
      active: v.active,
      startsAt: iso(v.startsAt),
      endsAt: iso(v.endsAt),
    };
    this.saving.set(true);
    const current = this.editing();
    (current ? this.api.update(current.id, payload, this.audience()) : this.api.create(payload, this.audience())).subscribe({
      next: () => {
        this.saving.set(false);
        this.closeAndRestoreFocus();
        this.message.set(current ? 'Promotion mise à jour.' : 'Promotion créée.');
        this.load();
      },
      error: (e: HttpErrorResponse) => {
        this.saving.set(false);
        this.message.set(
          e.status === 409
            ? 'Une promotion existe déjà pour ce produit.'
            : e.status === 422
              ? 'Prix ou période de promotion invalide.'
              : "Impossible d'enregistrer la promotion.",
        );
      },
    });
  }
  disable(x: AdminPromotion) {
    if (this.saving() || !confirm('Désactiver cette promotion ?')) return;
    this.saving.set(true);
    this.api.disable(x.id, this.audience()).subscribe({
      next: () => {
        this.saving.set(false);
        this.message.set('Promotion désactivée.');
        this.load();
      },
      error: () => {
        this.saving.set(false);
        this.message.set("Impossible d'enregistrer la promotion.");
      },
    });
  }
  statusLabel(x: AdminPromotionStatus) {
    return {
      EFFECTIVE: 'Effective',
      SCHEDULED: 'Programmée',
      EXPIRED: 'Expirée',
      INACTIVE: 'Inactive',
    }[x];
  }
  chf(c: number) {
    return new Intl.NumberFormat('fr-CH', { style: 'currency', currency: 'CHF' }).format(c / 100);
  }
  private rememberFocus(event?: Event) {
    this.focusOrigin =
      event?.currentTarget instanceof HTMLElement
        ? event.currentTarget
        : document.activeElement instanceof HTMLElement
          ? document.activeElement
          : null;
  }
  private closeAndRestoreFocus() {
    this.dialog.set(false);
    const origin = this.focusOrigin;
    this.focusOrigin = null;
    setTimeout(() => {
      if (origin?.isConnected) origin.focus();
      else document.getElementById('promotions-page-title')?.focus();
    });
  }
}
function parseCents(v: string) {
  const m = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(v);
  if (!m) return null;
  const n = Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
  return Number.isSafeInteger(n) && n > 0 && n <= 2147483647 ? n : null;
}
function iso(v: string) {
  return v ? new Date(v).toISOString() : null;
}
function localDate(v: Date | null) {
  if (!v) return '';
  const d = new Date(v.getTime() - v.getTimezoneOffset() * 60000);
  return d.toISOString().slice(0, 16);
}
