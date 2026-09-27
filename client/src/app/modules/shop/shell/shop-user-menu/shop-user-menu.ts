import { Component, computed, inject, input, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDividerModule } from '@angular/material/divider';
import { MatMenuModule, MatMenuTrigger } from '@angular/material/menu';
import { Router, RouterLink, RouterLinkActive } from '@angular/router';

import { SessionState } from '../../../../core/session/session-state';
import { ShopContextService } from '../shop-context';
import { ShopSessionCoordinator } from '../shop-session-coordinator';

@Component({
  selector: 'app-shop-user-menu',
  imports: [
    MatButtonModule,
    MatDividerModule,
    MatMenuModule,
    RouterLink,
    RouterLinkActive,
  ],
  templateUrl: './shop-user-menu.html',
  styleUrl: './shop-user-menu.scss',
})
/** Présente les actions permises par l'identité et coordonne le logout du shell Shop. */
export class ShopUserMenu {
  private readonly session = inject(SessionState);
  private readonly context = inject(ShopContextService);
  private readonly shopSession = inject(ShopSessionCoordinator);
  private readonly router = inject(Router);

  @ViewChild(MatMenuTrigger) private menuTrigger?: MatMenuTrigger;

  readonly logoutDisabled = input(false);
  readonly logoutPending = signal(false);
  readonly logoutError = signal<string | null>(null);

  readonly identity = this.session.identity;
  readonly isIndividual = computed(
    () =>
      this.identity()?.role === 'USER' && this.identity()?.customerType === 'INDIVIDUAL',
  );
  readonly canViewOrders = computed(() => {
    // La visibilité guide l'UX ; guards et API appliquent encore les autorisations effectives.
    const identity = this.identity();
    return (
      identity?.role === 'EMPLOYEE' ||
      (identity?.role === 'USER' &&
        (identity.customerType === 'INDIVIDUAL' || identity.customerType === 'COMPANY'))
    );
  });
  readonly triggerLabel = computed(() => {
    const identity = this.identity();
    if (identity?.role === 'USER' && identity.customerType === 'INDIVIDUAL') {
      return 'Mon compte';
    }
    if (identity?.role === 'USER' && identity.customerType === 'COMPANY') {
      return 'Compte société';
    }
    if (identity?.role === 'EMPLOYEE') {
      return this.context.status() === 'ready'
        ? (this.context.selectedCompany()?.name ?? 'Compte employé')
        : 'Compte employé';
    }
    return 'Compte';
  });
  readonly contextLabel = computed(() => {
    const identity = this.identity();
    if (identity?.role !== 'EMPLOYEE') {
      return null;
    }
    if (identity.customerType !== 'INDIVIDUAL') {
      return 'Employé';
    }
    switch (this.context.status()) {
      case 'loading':
        return 'Chargement de l’entreprise…';
      case 'error':
        return 'Entreprise indisponible';
      case 'ready':
        return this.context.selectedCompany() === null
          ? 'Sélectionnez une entreprise'
          : 'Employé';
      case 'idle':
        return 'Sélectionnez une entreprise';
    }
  });

  logout(event: MouseEvent): void {
    event.stopPropagation();
    if (this.logoutPending() || this.logoutDisabled()) {
      return;
    }
    this.logoutPending.set(true);
    this.logoutError.set(null);
    // Le coordinateur nettoie aussi le contexte Company et détache le panier en mémoire ; le
    // menu ne doit donc pas appeler directement l'API Auth.
    this.shopSession.logout().subscribe({
      next: () => {
        void this.router.navigateByUrl('/login').then((navigated) => {
          if (navigated) {
            this.menuTrigger?.closeMenu();
          } else {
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
