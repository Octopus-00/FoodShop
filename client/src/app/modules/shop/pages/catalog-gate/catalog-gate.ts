import { Component, computed, effect, inject, OnInit } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { RouterLink } from '@angular/router';

import { SessionState } from '../../../../core/session/session-state';
import { EmployeeCompanyContext } from '../../components/employee-company-context/employee-company-context';
import { CatalogPage } from '../catalog/catalog';
import { CatalogState } from '../../state/catalog-state';
import { ShopContextService } from '../../state/shop-context';
import { ShopStatusService } from '../../state/shop-status';

@Component({
  selector: 'app-catalog-gate',
  imports: [CatalogPage, EmployeeCompanyContext, MatButtonModule, MatProgressSpinnerModule, RouterLink],
  templateUrl: './catalog-gate.html',
  styleUrl: './catalog-gate.scss',
})
export class CatalogGatePage implements OnInit {
  readonly session = inject(SessionState);
  readonly context = inject(ShopContextService);
  readonly shopStatus = inject(ShopStatusService);
  private readonly catalog = inject(CatalogState);
  readonly isIndividual = computed(
    () =>
      this.session.identity()?.role === 'USER' &&
      this.session.identity()?.customerType === 'INDIVIDUAL',
  );
  readonly isEmployeeReady = computed(
    () =>
      this.session.identity()?.role === 'EMPLOYEE' &&
      this.session.identity()?.customerType === 'INDIVIDUAL' &&
      this.context.selectedCompanyId() !== null,
  );

  constructor() {
    effect(() => this.catalog.setCompanyContext(
      this.session.identity()?.role === 'EMPLOYEE' ? this.context.selectedCompanyId() : null,
    ));
  }

  ngOnInit(): void {
    if (this.session.identity()?.role === 'EMPLOYEE') this.context.initialize();
  }

  refresh(): void { this.shopStatus.refresh(); }
}
