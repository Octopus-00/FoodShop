import { Component, computed, effect, inject } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';

import { SessionState } from '../../../../core/session/session-state';
import { EmployeeCompanyContext } from '../../shell/employee-company-context/employee-company-context';
import { CatalogPage } from '../catalog/catalog';
import { CatalogState } from '../../state/catalog-state';
import { ShopContextService } from '../../shell/shop-context';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { ShopStatusService } from '../../shell/shop-status';

/**
 * Porte d'entrée du Catalogue : elle attend le contexte Employee ou l'ouverture
 * Company avant que la page et ses lectures soient rendues dans le template.
 */
@Component({
  selector: 'app-catalog-gate',
  imports: [
    CatalogPage,
    EmployeeCompanyContext,
    MatButtonModule,
    MatProgressSpinnerModule,
    RouterLink,
    ShopHeader,
    TranslocoPipe,
  ],
  templateUrl: './catalog-gate.html',
  styleUrl: './catalog-gate.scss',
})
export class CatalogGatePage {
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
    effect(() => {
      // L'identité et la Company sélectionnée définissent l'audience des lectures.
      // CatalogState invalide lui-même les réponses appartenant à l'ancien contexte.
      const identity = this.session.identity();
      const sessionKey = identity === null
        ? null
        : `${identity.userId}\u0000${identity.role}\u0000${identity.customerType}`;
      this.catalog.setSessionContext(
        sessionKey,
        identity?.role === 'EMPLOYEE' ? this.context.selectedCompanyId() : null,
      );
    });
  }

  refresh(): void {
    this.shopStatus.refresh();
  }
}
