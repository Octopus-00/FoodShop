import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { catchError, combineLatest, debounce, EMPTY, of, startWith, Subject, switchMap, timer } from 'rxjs';

import { adminPaymentLabel, adminStatusLabel, formatAdminCHF } from '../../shared/admin-formatters';
import { AdminOrdersCursorPage, AdminOrdersCursorRequest } from '../../data-access/admin-orders-api.models';
import { AdminOrdersApiService } from '../../data-access/admin-orders-api.service';
import { AdminOrdersPeriod, formatZurichTimestamp, periodRange, zurichToday } from './admin-orders-date';
import {
  adminOrdersQueryParams, AdminOrdersCustomerType, AdminOrdersState, AdminOrdersView,
  customPeriodError, DEFAULT_ADMIN_ORDERS_STATE, effectiveAdminOrdersDates,
  isCanonicalAdminOrdersUrl, readAdminOrdersState,
} from './admin-orders-state';

@Component({
  selector: 'app-admin-orders',
  imports: [MatButtonModule, MatFormFieldModule, MatInputModule, MatSelectModule, ReactiveFormsModule, RouterLink],
  templateUrl: './admin-orders.html',
  styleUrl: './admin-orders.scss',
})
/** Liste les commandes Admin en conservant filtres et curseur dans l'URL partageable. */
export class AdminOrdersPage implements OnInit {
  private readonly api = inject(AdminOrdersApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly retryRequests = new Subject<void>();

  readonly state = signal<AdminOrdersState>(DEFAULT_ADMIN_ORDERS_STATE);
  readonly result = signal<AdminOrdersCursorPage | null>(null);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly search = new FormControl('', { nonNullable: true });
  readonly searchLength = signal(0);
  readonly searchIncomplete = computed(() => this.searchLength() === 1);
  readonly searchTooLong = computed(() => this.searchLength() > 100);
  readonly customError = computed(() => customPeriodError(this.state()));
  readonly queryParams = computed(() => adminOrdersQueryParams(this.state()));
  readonly items = computed(() => this.result()?.items ?? []);
  readonly isFiltered = computed(() => {
    const state = this.state();
    return state.q !== '' || state.customerType !== null || state.period !== 'all';
  });

  readonly formatCHF = formatAdminCHF;
  readonly formatCreatedAt = formatZurichTimestamp;

  ngOnInit(): void {
    this.search.valueChanges.pipe(
      takeUntilDestroyed(this.destroyRef),
    ).subscribe((value) => this.searchLength.set(Array.from(value.trim()).length));

    this.search.valueChanges.pipe(
      debounce((value) => value.trim() === '' ? of(0) : timer(300)),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe((value) => {
      const q = value.trim();
      const length = Array.from(q).length;
      if ((length !== 0 && (length < 2 || length > 100)) || q === this.state().q) return;
      this.navigate({ ...this.state(), q, cursor: null }, true);
    });

    // L'URL est la source de vérité : chaque filtre normalisé déclenche une seule requête cohérente.
    combineLatest([this.route.queryParamMap, this.retryRequests.pipe(startWith(undefined))]).pipe(
      switchMap(([params]) => {
        const state = readAdminOrdersState(params);
        if (!isCanonicalAdminOrdersUrl(params, state)) {
          this.navigate(state, true);
          return EMPTY;
        }
        this.state.set(state);
        if (this.search.value !== state.q) this.search.setValue(state.q, { emitEvent: false });
        this.searchLength.set(Array.from(state.q).length);
        if (customPeriodError(state) !== null) {
          this.loading.set(false);
          this.error.set(false);
          return EMPTY;
        }
        this.loading.set(true);
        this.error.set(false);
        const dates = effectiveAdminOrdersDates(state, zurichToday());
        const request: AdminOrdersCursorRequest = {
          limit: 40,
          ...(state.cursor !== null ? { cursor: state.cursor } : {}),
          ...(state.view === 'pending' ? { status: 'PENDING' as const } : {}),
          ...(state.q !== '' ? { q: state.q } : {}),
          ...(state.customerType !== null ? { customerType: state.customerType } : {}),
          ...dates,
        };
        return this.api.listCursor(request).pipe(
          catchError((error: unknown) => {
            if (error instanceof HttpErrorResponse && error.status === 400 && state.cursor !== null) {
              this.navigate({ ...state, cursor: null }, true);
            } else {
              this.error.set(true);
              this.loading.set(false);
            }
            return EMPTY;
          }),
        );
      }),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe((result) => {
      this.result.set(result);
      this.loading.set(false);
    });
  }

  selectView(view: AdminOrdersView): void {
    if (this.state().view !== view) this.navigate({ ...this.state(), view, cursor: null });
  }

  selectCustomerType(selection: AdminOrdersCustomerType | ''): void {
    const customerType = selection === '' ? null : selection;
    if (this.state().customerType !== customerType) {
      this.navigate({ ...this.state(), customerType, cursor: null });
    }
  }

  selectPeriod(period: AdminOrdersPeriod): void {
    if (this.state().period === period) return;
    const range = period === 'custom'
      ? periodRange(this.state().period, zurichToday()) ?? { from: zurichToday(), to: zurichToday() }
      : null;
    this.navigate({
      ...this.state(), period, cursor: null,
      createdFrom: range?.from ?? '', createdTo: range?.to ?? '',
    });
  }

  setCustomDate(field: 'createdFrom' | 'createdTo', value: string): void {
    this.navigate({ ...this.state(), [field]: value, cursor: null });
  }

  // Les curseurs opaques restent stables quand la liste grandit, contrairement à un déplacement par offset.
  previous(): void {
    const result = this.result();
    if (!this.loading() && result?.hasPrevious && result.previousCursor !== null) {
      this.navigate({ ...this.state(), cursor: result.previousCursor });
    }
  }

  next(): void {
    const result = this.result();
    if (!this.loading() && result?.hasNext && result.nextCursor !== null) {
      this.navigate({ ...this.state(), cursor: result.nextCursor });
    }
  }

  retry(): void {
    if (!this.loading()) this.retryRequests.next();
  }

  reset(): void {
    this.navigate(DEFAULT_ADMIN_ORDERS_STATE);
  }

  statusLabel(status: string): string {
    return adminStatusLabel(status);
  }

  paymentLabel(order: AdminOrdersCursorPage['items'][number]): string {
    return adminPaymentLabel(order.paymentMode, order.paymentStatus, order.status);
  }

  private navigate(state: AdminOrdersState, replaceUrl = false): void {
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: adminOrdersQueryParams(state),
      replaceUrl,
    });
  }
}
