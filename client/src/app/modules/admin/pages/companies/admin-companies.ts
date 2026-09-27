import { DatePipe } from '@angular/common';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Component, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged } from 'rxjs';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCompany } from '../../data-access/admin-companies-api.models';

@Component({ selector: 'app-admin-companies', imports: [DatePipe, ReactiveFormsModule, MatButtonModule, MatInputModule, MatSelectModule, RouterLink], templateUrl: './admin-companies.html', styleUrl: './admin-companies.scss' })
/** Liste les Company clientes avec recherche, statut et pagination délégués à l'API. */
export class AdminCompaniesPage implements OnInit {
  private readonly api = inject(AdminCompaniesApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroy = inject(DestroyRef);
  readonly items = signal<AdminCompany[]>([]);
  readonly total = signal(0n);
  readonly page = signal(1);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly message = signal(createMessage(this.router.getCurrentNavigation()?.extras.state));
  readonly search = new FormControl('', { nonNullable: true });
  readonly active = new FormControl<'' | 'true' | 'false'>('', { nonNullable: true });
  ngOnInit(): void { const q = this.route.snapshot.queryParamMap; this.page.set(Number(q.get('page') ?? 1)); this.search.setValue(q.get('q') ?? ''); this.active.setValue((q.get('active') ?? '') as '' | 'true' | 'false'); this.search.valueChanges.pipe(debounceTime(250), distinctUntilChanged(), takeUntilDestroyed(this.destroy)).subscribe(() => this.apply()); this.active.valueChanges.pipe(takeUntilDestroyed(this.destroy)).subscribe(() => this.apply()); this.load(); }
  // Les filtres sont envoyés au backend : le total et les éléments décrivent donc le même périmètre.
  load(): void { this.loading.set(true); this.error.set(false); this.api.list({ page: this.page(), limit: 40, search: this.search.value, active: this.active.value }).subscribe({ next: (r) => { this.items.set(r.items); this.total.set(r.total); this.loading.set(false); }, error: () => { this.items.set([]); this.error.set(true); this.loading.set(false); } }); }
  apply(): void { this.page.set(1); void this.router.navigate([], { relativeTo: this.route, queryParams: { page: null, q: this.search.value || null, active: this.active.value || null }, queryParamsHandling: 'merge' }); this.load(); }
  previous(): void { if (this.page() > 1) { this.page.update((x) => x - 1); this.load(); } }
  next(): void { if (this.hasNext()) { this.page.update((x) => x + 1); this.load(); } }
  hasNext(): boolean { return BigInt(this.page() * 40) < this.total(); }
  hasFilters(): boolean { return Boolean(this.search.value || this.active.value); }
}

function createMessage(state: Record<string, unknown> | undefined): string {
  if (!state?.['companyCreated']) return '';
  return state['passwordSetupStatus'] === 'DELIVERY_FAILED' ? 'Société créée, invitation non livrée.' : 'Société créée. Invitation envoyée.';
}
