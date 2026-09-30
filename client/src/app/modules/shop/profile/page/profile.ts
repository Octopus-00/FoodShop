import { Component, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';

import { LocaleService } from '../../../../core/i18n/locale.service';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { ProfileApiService } from '../data-access/profile-api.service';
import { IndividualProfile } from '../models/profile.models';

@Component({
  selector: 'app-profile',
  imports: [MatButtonModule, MatProgressSpinnerModule, ShopHeader, TranslocoPipe],
  templateUrl: './profile.html',
  styleUrl: './profile.scss',
})
/** Orchestre la lecture seule du profil Individual et ses états de chargement. */
export class ProfilePage implements OnInit {
  private readonly api = inject(ProfileApiService);
  private readonly locale = inject(LocaleService);
  private readonly transloco = inject(TranslocoService);

  readonly profile = signal<IndividualProfile | null>(null);
  readonly loading = signal(true);
  readonly error = signal(false);

  ngOnInit(): void {
    this.load();
  }

  retry(): void {
    if (!this.loading()) this.load();
  }

  display(value: string | null): string {
    // Le libellé signale une donnée manquante sans altérer le modèle reçu de l'API.
    if (value !== null && value.trim() !== '') return value;
    this.locale.activeLanguage();
    return this.transloco.translate('shop.profile.notProvided');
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
