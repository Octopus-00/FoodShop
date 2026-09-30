import { AfterViewInit, Component, computed, ElementRef, inject, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';

import { SessionState } from '../../session/session-state';

@Component({
  selector: 'app-not-found',
  imports: [MatButtonModule, RouterLink, TranslocoPipe],
  templateUrl: './not-found.html',
  styleUrl: './not-found.scss',
})
export class NotFoundPage implements AfterViewInit {
  private readonly session = inject(SessionState);
  @ViewChild('heading', { static: true }) private readonly heading!: ElementRef<HTMLHeadingElement>;

  // Le retour dépend de la session afin de rejoindre l'espace cohérent avec le rôle courant.
  readonly homeDestination = computed(() => {
    if (this.session.status() !== 'authenticated') return '/';

    const role = this.session.identity()?.role;
    if (role === 'ADMIN') return '/admin';
    if (role === 'USER' || role === 'EMPLOYEE') return '/shop';
    return '/';
  });

  // Placer le focus sur le titre annonce immédiatement la page d'erreur aux technologies d'assistance.
  ngAfterViewInit(): void {
    this.heading.nativeElement.focus();
  }
}
