import { Component, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { Router, RouterLink } from '@angular/router';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { CartSessionCoordinator } from '../../shell/cart-session-coordinator';
import { ProfileApiService } from '../data-access/profile-api.service';
import { IndividualProfile } from '../models/profile.models';

@Component({
  selector: 'app-profile',
  imports: [MatButtonModule, MatProgressSpinnerModule, RouterLink],
  templateUrl: './profile.html',
  styleUrl: './profile.scss',
})
export class ProfilePage implements OnInit {
  private readonly api = inject(ProfileApiService);
  private readonly auth = inject(AuthSessionCoordinator);
  private readonly cartSession = inject(CartSessionCoordinator);
  private readonly router = inject(Router);

  readonly profile = signal<IndividualProfile | null>(null);
  readonly loading = signal(true);
  readonly error = signal(false);
  readonly logoutPending = signal(false);
  readonly logoutError = signal(false);

  ngOnInit(): void {
    this.load();
  }

  retry(): void {
    if (!this.loading()) this.load();
  }

  display(value: string | null): string {
    return value === null || value.trim() === '' ? 'Non renseigné' : value;
  }

  logout(): void {
    if (this.logoutPending()) return;
    this.logoutPending.set(true);
    this.logoutError.set(false);
    this.auth.logout().subscribe({
      next: () => {
        this.cartSession.detachUser();
        void this.router.navigateByUrl('/login');
      },
      error: () => {
        this.logoutPending.set(false);
        this.logoutError.set(true);
      },
    });
  }

  private load(): void {
    this.loading.set(true);
    this.error.set(false);
    this.api.getProfile().subscribe({
      next: (profile) => {
        this.profile.set(profile);
        this.loading.set(false);
      },
      error: () => {
        this.loading.set(false);
        this.error.set(true);
      },
    });
  }
}
