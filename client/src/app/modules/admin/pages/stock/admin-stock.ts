import { HttpErrorResponse } from '@angular/common/http';
import { A11yModule } from '@angular/cdk/a11y';
import { Component, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged } from 'rxjs';
import { AdminStockApiService } from '../../data-access/admin-stock-api.service';
import {
  AdminStockAdjustmentType,
  AdminStockItem,
  AdminStockPage,
} from '../../data-access/admin-stock-api.models';
import { compactProductQuantity } from '../../shared/product-quantity-display';

// Cette page compare stock courant et seuil, puis délègue toute écriture atomique à l'API Stock.
@Component({
  selector: 'app-admin-stock',
  imports: [A11yModule, ReactiveFormsModule, MatButtonModule, RouterLink],
  templateUrl: './admin-stock.html',
  styleUrl: './admin-stock.scss',
})
export class AdminStockPageComponent implements OnInit {
  private readonly api = inject(AdminStockApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly limit = 40;
  readonly result = signal<AdminStockPage | null>(null);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly criticalOnly = signal(false);
  readonly page = signal(1);
  readonly search = new FormControl('', { nonNullable: true });
  readonly selected = signal<AdminStockItem | null>(null);
  readonly adjustment = new FormControl('', { nonNullable: true });
  readonly movementType = new FormControl<AdminStockAdjustmentType | ''>('', {
    nonNullable: true,
  });
  readonly adjustmentAttempted = signal(false);
  readonly movementTypes: readonly { value: AdminStockAdjustmentType; label: string }[] = [
    { value: 'RECEIPT', label: 'Réception' },
    { value: 'ADJUSTMENT', label: 'Ajustement' },
    { value: 'LOSS', label: 'Perte' },
    { value: 'RETURN', label: 'Retour' },
  ];
  readonly saving = signal(false);
  readonly adjustmentError = signal('');
  readonly success = signal('');
  readonly displayQuantity = compactProductQuantity;
  private focusOrigin: HTMLElement | null = null;
  ngOnInit(): void {
    this.route.queryParamMap.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
      const page = Number(params.get('page') ?? '1');
      this.page.set(Number.isSafeInteger(page) && page > 0 ? page : 1);
      this.criticalOnly.set(params.get('critical') === 'true');
      this.search.setValue(params.get('q') ?? '', { emitEvent: false });
      this.load();
    });
    this.search.valueChanges
      .pipe(debounceTime(250), distinctUntilChanged(), takeUntilDestroyed(this.destroyRef))
      .subscribe((value) => this.navigate(1, this.criticalOnly(), value));
  }
  selectCritical(value: boolean): void {
    if (value !== this.criticalOnly()) this.navigate(1, value, this.search.value);
  }
  previous(): void {
    if (!this.loading() && this.page() > 1)
      this.navigate(this.page() - 1, this.criticalOnly(), this.search.value);
  }
  next(): void {
    if (!this.loading() && this.hasNext())
      this.navigate(this.page() + 1, this.criticalOnly(), this.search.value);
  }
  retry(): void {
    if (!this.loading()) this.load();
  }
  openAdjustment(item: AdminStockItem, event?: Event): void {
    this.focusOrigin =
      event?.currentTarget instanceof HTMLElement
        ? event.currentTarget
        : document.activeElement instanceof HTMLElement
          ? document.activeElement
          : null;
    this.selected.set(item);
    this.adjustment.setValue(item.quantity === null ? '' : compactProductQuantity(item.quantity));
    this.movementType.setValue('');
    this.adjustmentAttempted.set(false);
    this.adjustmentError.set('');
    this.success.set('');
  }
  closeAdjustment(): void {
    if (!this.saving()) this.closeAdjustmentAndRestoreFocus();
  }
  focusAdjustmentAfterBackdropClick(event: MouseEvent): void {
    if (event.target === event.currentTarget) document.getElementById('adjust-quantity')?.focus();
  }
  closeAdjustmentOnEscape(event: Event): void {
    if (this.saving()) return;
    event.preventDefault();
    event.stopPropagation();
    this.closeAdjustmentAndRestoreFocus();
  }
  // Ces contrôles donnent un retour immédiat ; le backend revalide direction, précision et concurrence.
  validAdjustment(): boolean {
    const canonical = canonicalQuantity(this.adjustment.value);
    const current = canonicalQuantity(this.selected()?.quantity ?? '0');
    if (canonical === null || current === null || this.movementType.value === '') return false;
    const nextValue = quantityMilli(canonical);
    const currentValue = quantityMilli(current);
    switch (this.movementType.value) {
      case 'RECEIPT':
      case 'RETURN':
        return nextValue > currentValue;
      case 'LOSS':
        return nextValue < currentValue;
      case 'ADJUSTMENT':
        return nextValue !== currentValue;
    }
  }
  validationMessage(): string {
    const canonical = canonicalQuantity(this.adjustment.value);
    if (canonical === null) return 'Saisissez une quantité valide avec au maximum trois décimales.';
    if (this.movementType.value === '') return 'Sélectionnez un motif.';
    const current = canonicalQuantity(this.selected()?.quantity ?? '0');
    if (current === null) return 'Impossible de comparer la quantité au stock actuel.';
    const nextValue = quantityMilli(canonical);
    const currentValue = quantityMilli(current);
    if (nextValue === currentValue) return 'La nouvelle quantité doit être différente du stock actuel.';
    if (this.movementType.value === 'RECEIPT' && nextValue < currentValue)
      return 'Une réception doit augmenter le stock.';
    if (this.movementType.value === 'RETURN' && nextValue < currentValue)
      return 'Un retour doit augmenter le stock.';
    if (this.movementType.value === 'LOSS' && nextValue > currentValue)
      return 'Une perte doit diminuer le stock.';
    return '';
  }
  // La quantité observée est envoyée avec la nouvelle valeur pour détecter un stock devenu obsolète.
  submitAdjustment(): void {
    const item = this.selected();
    if (item === null || this.saving()) return;
    this.adjustmentAttempted.set(true);
    const movementType = this.movementType.value;
    if (!this.validAdjustment() || movementType === '') {
      const target = this.movementType.value === '' ? 'adjust-movement-type' : 'adjust-quantity';
      document.getElementById(target)?.focus();
      return;
    }
    this.saving.set(true);
    this.adjustmentError.set('');
    this.api
      .adjustStock(item.productId, this.adjustment.value, item.quantity, movementType)
      .subscribe({
        next: () => {
          this.saving.set(false);
          this.closeAdjustmentAndRestoreFocus();
          this.success.set('Stock mis à jour.');
          this.load();
        },
        error: (error: unknown) => {
          this.saving.set(false);
          if (error instanceof HttpErrorResponse && error.status === 409) {
            this.success.set('');
            this.adjustmentError.set(
              'Le stock a été modifié entre-temps. Les données ont été actualisées.',
            );
            this.load();
          } else this.adjustmentError.set('Impossible de mettre à jour le stock. Réessayez.');
        },
      });
  }
  hasNext(): boolean {
    const result = this.result();
    return result !== null && BigInt(result.page) * BigInt(result.limit) < BigInt(result.total);
  }
  unitLabel(unit: string): string {
    switch (unit) {
      case 'KG':
        return 'kg';
      case 'G':
        return 'g';
      case 'L':
        return 'l';
      case 'ML':
        return 'ml';
      case 'PIECE':
        return 'pièce';
      case 'BOUTEILLE':
        return 'bouteille';
      case 'COLIS':
        return 'colis';
      default:
        return unit.toLowerCase();
    }
  }
  private navigate(page: number, criticalOnly: boolean, search: string): void {
    const queryParams: Record<string, string | number | null> = {
      page: page === 1 ? null : page,
      critical: criticalOnly ? 'true' : null,
      q: search === '' ? null : search,
    };
    void this.router.navigate([], { relativeTo: this.route, queryParams });
  }
  private closeAdjustmentAndRestoreFocus(): void {
    this.selected.set(null);
    const origin = this.focusOrigin;
    this.focusOrigin = null;
    setTimeout(() => {
      if (origin?.isConnected) origin.focus();
      else document.getElementById('stock-page-title')?.focus();
    });
  }
  private load(): void {
    this.loading.set(true);
    this.error.set(false);
    this.api
      .list({
        page: this.page(),
        limit: this.limit,
        search: this.search.value,
        criticalOnly: this.criticalOnly(),
      })
      .subscribe({
        next: (result) => {
          this.result.set(result);
          const selected = this.selected();
          if (selected !== null) {
            const refreshed = result.items.find((item) => item.productId === selected.productId);
            if (refreshed !== undefined) {
              this.selected.set(refreshed);
              this.adjustment.setValue(
                refreshed.quantity === null ? '' : compactProductQuantity(refreshed.quantity),
              );
            }
          }
          this.loading.set(false);
        },
        error: () => {
          this.result.set(null);
          this.error.set(true);
          this.loading.set(false);
        },
      });
  }
}

function canonicalQuantity(value: string): string | null {
  if (!/^[0-9]+(\.[0-9]{1,3})?$/.test(value)) return null;
  const [whole, fraction = ''] = value.split('.');
  const normalizedWhole = whole.replace(/^0+(?=[0-9])/, '');
  if (normalizedWhole.length > 9 || BigInt(normalizedWhole) > 999999999n) return null;
  return `${normalizedWhole}.${fraction.padEnd(3, '0')}`;
}

function quantityMilli(value: string): bigint {
  const [whole, fraction = ''] = value.split('.');
  return BigInt(whole) * 1000n + BigInt(fraction.padEnd(3, '0'));
}
