import { Component, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { Router } from '@angular/router';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';

@Component({
  selector: 'app-admin-home',
  imports: [MatButtonModule],
  templateUrl: './admin-home.html',
  styleUrl: './admin-home.scss',
})
export class AdminHomePage {
  private readonly authSession = inject(AuthSessionCoordinator);
  private readonly router = inject(Router);

  readonly logoutPending = signal(false);
  readonly logoutError = signal<string | null>(null);

  logout(): void {
    if (this.logoutPending()) {
      return;
    }

    this.logoutPending.set(true);
    this.logoutError.set(null);

    this.authSession.logout().subscribe({
      next: () => {
        void this.router.navigateByUrl('/login').then((navigated) => {
          if (!navigated) {
            this.logoutError.set('Déconnexion effectuée. Impossible d’afficher la page de connexion.');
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
