import { computed, effect, inject, Injectable, signal } from '@angular/core';

import { SessionState } from '../../../core/session/session-state';
import { EmployeeCompaniesApiService } from '../data-access/employee-companies-api.service';
import { EmployeeCompany } from '../data-access/employee-companies-api.models';
import { isValidCartUserId } from '../data-access/cart-storage';

export type ShopContextStatus = 'idle' | 'loading' | 'ready' | 'error';

@Injectable({ providedIn: 'root' })
/**
 * Maintient le contexte Company actif d'un Employee, distinct de son identité de session.
 * La liste vient du backend ; la sélection locale ne constitue donc jamais une permission.
 */
export class ShopContextService {
  private readonly api = inject(EmployeeCompaniesApiService);
  private readonly session = inject(SessionState);
  private readonly companiesState = signal<readonly EmployeeCompany[]>([]);
  private readonly selectedCompanyIdState = signal<string | null>(null);
  private readonly statusState = signal<ShopContextStatus>('idle');
  private generation = 0;
  private employeeUserId: string | null = null;

  readonly companies = this.companiesState.asReadonly();
  readonly selectedCompanyId = this.selectedCompanyIdState.asReadonly();
  readonly status = this.statusState.asReadonly();
  readonly selectedCompany = computed(
    () =>
      this.companiesState().find(
        (company) => company.companyId === this.selectedCompanyIdState(),
      ) ?? null,
  );

  constructor() {
    effect(() => {
      const identity = this.session.identity();
      if (
        this.employeeUserId !== null &&
        (this.session.status() !== 'authenticated' ||
          identity?.role !== 'EMPLOYEE' ||
          identity.customerType !== 'INDIVIDUAL' ||
          identity.userId !== this.employeeUserId)
      ) {
        this.reset();
      }
    });
  }

  initialize(): void {
    const identity = this.employeeIdentity();
    if (identity === null) {
      this.reset();
      return;
    }
    this.load(identity.userId);
  }

  refresh(): void {
    const identity = this.employeeIdentity();
    if (identity === null) {
      this.reset();
      return;
    }
    this.load(identity.userId);
  }

  selectCompany(companyId: string): boolean {
    const identity = this.employeeIdentity();
    if (
      identity === null ||
      identity.userId !== this.employeeUserId ||
      !isValidCartUserId(companyId) ||
      !this.companiesState().some((company) => company.companyId === companyId)
    ) {
      return false;
    }
    this.employeeUserId = identity.userId;
    this.selectedCompanyIdState.set(companyId);
    return true;
  }

  reset(): void {
    this.generation++;
    this.employeeUserId = null;
    this.companiesState.set([]);
    this.selectedCompanyIdState.set(null);
    this.statusState.set('idle');
  }

  private load(userId: string): void {
    if (this.employeeUserId !== null && this.employeeUserId !== userId) {
      this.selectedCompanyIdState.set(null);
      this.companiesState.set([]);
    }
    // La génération invalide toute réponse partie sous une session ou un refresh antérieur.
    const generation = ++this.generation;
    this.employeeUserId = userId;
    this.statusState.set('loading');
    this.api.listEmployeeCompanies().subscribe({
      next: (companies) => {
        if (!this.isCurrent(generation, userId)) {
          return;
        }
        this.companiesState.set(companies);
        this.statusState.set('ready');
        const selected = this.selectedCompanyIdState();
        if (selected !== null && companies.some((company) => company.companyId === selected)) {
          return;
        }
        // Une Company unique est non ambiguë ; plusieurs exigent un choix explicite.
        const next = companies.length === 1 ? companies[0].companyId : null;
        this.selectedCompanyIdState.set(next);
      },
      error: () => {
        if (!this.isCurrent(generation, userId)) {
          return;
        }
        this.companiesState.set([]);
        this.selectedCompanyIdState.set(null);
        this.statusState.set('error');
      },
    });
  }

  private employeeIdentity(): { readonly userId: string } | null {
    const identity = this.session.identity();
    return this.session.status() === 'authenticated' &&
      identity?.role === 'EMPLOYEE' &&
      identity.customerType === 'INDIVIDUAL' &&
      isValidCartUserId(identity.userId)
      ? identity
      : null;
  }

  private isCurrent(generation: number, userId: string): boolean {
    return generation === this.generation && this.employeeIdentity()?.userId === userId;
  }
}
