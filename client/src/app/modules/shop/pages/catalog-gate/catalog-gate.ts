import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, effect, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { Router, RouterLink } from '@angular/router';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { SessionState } from '../../../../core/session/session-state';
import { EmployeeCompanyContext } from '../../components/employee-company-context/employee-company-context';
import { CatalogPage } from '../catalog/catalog';
import { CartSessionCoordinator } from '../../state/cart-session-coordinator';
import { CatalogState } from '../../state/catalog-state';
import { ShopContextService } from '../../shell/shop-context';
import { ShopStatusService } from '../../shell/shop-status';

@Component({
  selector: 'app-catalog-gate',
  imports: [
    NgTemplateOutlet,
    CatalogPage,
    EmployeeCompanyContext,
    MatButtonModule,
    MatProgressSpinnerModule,
    RouterLink,
  ],
  templateUrl: './catalog-gate.html',
  styleUrl: './catalog-gate.scss',
})
export class CatalogGatePage implements OnInit {
  readonly session = inject(SessionState);
  readonly context = inject(ShopContextService);
  readonly shopStatus = inject(ShopStatusService);
  private readonly authSession = inject(AuthSessionCoordinator);
  private readonly cartSession = inject(CartSessionCoordinator);
  private readonly catalog = inject(CatalogState);
  private readonly router = inject(Router);
  readonly logoutPending = signal(false);
  readonly logoutError = signal<string | null>(null);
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

  ngOnInit(): void {
    if (this.session.identity()?.role === 'EMPLOYEE') this.context.initialize();
  }

  refresh(): void { this.shopStatus.refresh(); }

  logout(): void {
    if (this.logoutPending()) {
      return;
    }
    this.logoutPending.set(true);
    this.logoutError.set(null);
    this.authSession.logout().subscribe({
      next: () => {
        this.cartSession.detachUser();
        void this.router.navigateByUrl('/login').then((navigated) => {
          if (!navigated) {
            this.logoutError.set(
              'Déconnexion effectuée. Impossible d’afficher la page de connexion.',
            );
          }
        });
      },
      error: () => {
        this.logoutPending.set(false);
        this.logoutError.set('Impossible de vous déconnecter. Réessayez.');
      },
    });
  }
}
