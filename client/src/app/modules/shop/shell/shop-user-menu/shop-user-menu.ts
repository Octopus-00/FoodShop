import { Component, computed, inject, input, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDividerModule } from '@angular/material/divider';
import { MatMenuModule, MatMenuTrigger } from '@angular/material/menu';
import { Router, RouterLink, RouterLinkActive } from '@angular/router';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';

import { LocaleService } from '../../../../core/i18n/locale.service';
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
    TranslocoPipe,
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
  private readonly locale = inject(LocaleService);
  private readonly transloco = inject(TranslocoService);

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
    this.locale.activeLanguage();
    const identity = this.identity();
    if (identity?.role === 'USER' && identity.customerType === 'INDIVIDUAL') {
      return this.transloco.translate('shop.shell.accountMenu.individual');
    }
    if (identity?.role === 'USER' && identity.customerType === 'COMPANY') {
      return this.transloco.translate('shop.shell.accountMenu.company');
    }
    if (identity?.role === 'EMPLOYEE') {
      return this.context.status() === 'ready'
        ? (this.context.selectedCompany()?.name ?? this.transloco.translate('shop.shell.accountMenu.employee'))
        : this.transloco.translate('shop.shell.accountMenu.employee');
    }
    return this.transloco.translate('shop.shell.accountMenu.default');
  });
  readonly contextLabel = computed(() => {
    this.locale.activeLanguage();
    const identity = this.identity();
    if (identity?.role !== 'EMPLOYEE') {
      return null;
    }
    if (identity.customerType !== 'INDIVIDUAL') {
      return this.transloco.translate('shop.shell.accountMenu.employeeRole');
    }
    switch (this.context.status()) {
      case 'loading':
        return this.transloco.translate('shop.shell.accountMenu.companyLoading');
      case 'error':
        return this.transloco.translate('shop.shell.accountMenu.companyUnavailable');
      case 'ready':
        return this.context.selectedCompany() === null
          ? this.transloco.translate('shop.shell.accountMenu.selectCompany')
          : this.transloco.translate('shop.shell.accountMenu.employeeRole');
      case 'idle':
        return this.transloco.translate('shop.shell.accountMenu.selectCompany');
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
              'shop.shell.accountMenu.navigationError',
            );
          }
        });
      },
      error: () => {
        this.logoutPending.set(false);
        this.logoutError.set('shop.shell.accountMenu.logoutError');
      },
    });
  }
}
