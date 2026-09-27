import { Component, ElementRef, inject, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { CatalogAudience, catalogAudience as parseCatalogAudience } from '../../shared/catalog-audience';

@Component({
  selector: 'app-admin-layout',
  imports: [MatButtonModule, RouterLink, RouterLinkActive, RouterOutlet],
  templateUrl: './admin-layout.html',
  styleUrl: './admin-layout.scss',
})
/** Shell de l'espace Admin : il porte la navigation, l'audience catalogue et la déconnexion de l'identité courante. */
export class AdminLayout {
  @ViewChild('menuButton') private readonly menuButton!: ElementRef<HTMLButtonElement>;
  private readonly authSession = inject(AuthSessionCoordinator);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  readonly logoutPending = signal(false);
  readonly logoutError = signal<string | null>(null);
  readonly catalogAudience = signal<CatalogAudience>('INDIVIDUAL');
  readonly menuOpen = signal(false);

  constructor() {
    this.route.queryParamMap.pipe(takeUntilDestroyed()).subscribe((params) => {
      this.catalogAudience.set(parseCatalogAudience(params.get('customer_type')));
    });
  }

  // Le menu mobile est un état d'interface local ; Escape le referme sans modifier la navigation active.
  toggleMenu(): void {
    this.menuOpen.update((open) => !open);
  }

  closeMenu(): void {
    this.menuOpen.set(false);
  }

  closeMenuOnEscape(event: KeyboardEvent): void {
    if (event.key !== 'Escape' || !this.menuOpen()) return;
    this.closeMenu();
    this.menuButton.nativeElement.focus();
  }

  // La coordination de session centralise la révocation et la redirection après déconnexion.
  logout(): void {
    if (this.logoutPending()) return;
    this.logoutPending.set(true);
    this.logoutError.set(null);
    this.authSession.logout().subscribe({
      next: () =>
        void this.router.navigateByUrl('/login').then((navigated) => {
          if (!navigated)
            this.logoutError.set(
              'Déconnexion effectuée. Impossible d’afficher la page de connexion.',
            );
        }),
      error: () => {
        this.logoutPending.set(false);
        this.logoutError.set('Impossible de vous déconnecter. Réessayez.');
      },
    });
  }
}
