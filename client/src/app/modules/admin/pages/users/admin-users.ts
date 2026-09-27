import { DatePipe } from '@angular/common';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Component, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged } from 'rxjs';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminCustomerType, AdminUser, AdminUserRole } from '../../data-access/admin-users-api.models';

@Component({
  selector: 'app-admin-users',
  imports: [DatePipe, ReactiveFormsModule, MatButtonModule, MatInputModule, MatSelectModule, RouterLink],
  templateUrl: './admin-users.html',
  styleUrl: './admin-users.scss',
})
/** Liste les comptes administrables ; ils sont distincts de l'Identity de l'Admin actuellement connecté. */
export class AdminUsersPage implements OnInit {
  private readonly api = inject(AdminUsersApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroy = inject(DestroyRef);
  readonly items = signal<AdminUser[]>([]);
  readonly total = signal(0n);
  readonly page = signal(1);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly message = signal(createMessage(this.router.getCurrentNavigation()?.extras.state));
  readonly search = new FormControl('', { nonNullable: true });
  readonly role = new FormControl<'' | AdminUserRole>('', { nonNullable: true });
  readonly customerType = new FormControl<'' | AdminCustomerType>('', { nonNullable: true });
  readonly active = new FormControl<'' | 'true' | 'false'>('', { nonNullable: true });

  ngOnInit(): void {
    const query = this.route.snapshot.queryParamMap;
    this.page.set(Number(query.get('page') ?? 1));
    this.search.setValue(query.get('q') ?? '');
    this.role.setValue((query.get('role') ?? '') as '' | AdminUserRole);
    this.customerType.setValue((query.get('customer_type') ?? '') as '' | AdminCustomerType);
    this.active.setValue((query.get('active') ?? '') as '' | 'true' | 'false');
    this.search.valueChanges.pipe(debounceTime(250), distinctUntilChanged(), takeUntilDestroyed(this.destroy)).subscribe(() => this.apply());
    this.role.valueChanges.pipe(takeUntilDestroyed(this.destroy)).subscribe(() => this.apply());
    this.customerType.valueChanges.pipe(takeUntilDestroyed(this.destroy)).subscribe(() => this.apply());
    this.active.valueChanges.pipe(takeUntilDestroyed(this.destroy)).subscribe(() => this.apply());
    this.load();
  }

  // La page, la recherche et les filtres deviennent des paramètres API afin que pagination et total restent autoritaires.
  load(): void {
    this.loading.set(true);
    this.error.set(false);
    this.api.list({ page: this.page(), limit: 40, search: this.search.value, role: this.role.value, customerType: this.customerType.value, active: this.active.value }).subscribe({
      next: (result) => { this.items.set(result.items); this.total.set(result.total); this.loading.set(false); },
      error: () => { this.items.set([]); this.error.set(true); this.loading.set(false); },
    });
  }

  apply(): void {
    this.page.set(1);
    void this.router.navigate([], { relativeTo: this.route, queryParams: { page: null, q: this.search.value || null, role: this.role.value || null, customer_type: this.customerType.value || null, active: this.active.value || null }, queryParamsHandling: 'merge' });
    this.load();
  }
  previous(): void { if (this.page() > 1) { this.page.update((page) => page - 1); this.load(); } }
  next(): void { if (this.hasNext()) { this.page.update((page) => page + 1); this.load(); } }
  hasNext(): boolean { return BigInt(this.page() * 40) < this.total(); }
  roleLabel(role: AdminUserRole): string { return { ADMIN: 'Admin', USER: 'Client', EMPLOYEE: 'Employé' }[role]; }
  typeLabel(type: AdminCustomerType): string { return { INDIVIDUAL: 'Particulier', COMPANY: 'Entreprise' }[type]; }
  hasFilters(): boolean { return Boolean(this.search.value || this.role.value || this.customerType.value || this.active.value); }
}

function createMessage(state: Record<string, unknown> | undefined): string {
  if (!state?.['userCreated']) return '';
  return state['passwordSetupStatus'] === 'DELIVERY_FAILED'
    ? 'Compte créé, invitation non livrée.'
    : 'Utilisateur créé. Invitation envoyée.';
}
