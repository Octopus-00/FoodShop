import { effect, inject, Injectable, signal } from '@angular/core';

import { SessionState } from '../../../core/session/session-state';
import { ShopStatusApiService } from '../data-access/shop-status-api.service';
import { ShopContextService } from './shop-context';

export type ShopStatusState = 'idle' | 'loading' | 'open' | 'closed' | 'error' | 'context-required';

@Injectable({ providedIn: 'root' })
/** Expose l'état d'accès au Shop correspondant à la session et au contexte courants. */
export class ShopStatusService {
  private readonly api = inject(ShopStatusApiService);
  private readonly session = inject(SessionState);
  private readonly context = inject(ShopContextService);
  private readonly stateValue = signal<ShopStatusState>('idle');
  private readonly timezoneValue = signal<string | null>(null);
  private generation = 0;

  readonly state = this.stateValue.asReadonly();
  readonly timezone = this.timezoneValue.asReadonly();

  constructor() {
    effect(() => {
      const identity = this.session.identity();
      const sessionStatus = this.session.status();
      const companyId = this.context.selectedCompanyId();
      if (sessionStatus !== 'authenticated' || identity === null) {
        this.clear();
      } else if (identity.role === 'USER' && identity.customerType === 'INDIVIDUAL') {
        this.generation++;
        this.stateValue.set('open');
        this.timezoneValue.set(null);
      } else if (identity.role === 'USER' && identity.customerType === 'COMPANY') {
        this.load(undefined);
      } else if (identity.role === 'EMPLOYEE' && identity.customerType === 'INDIVIDUAL') {
        if (companyId === null) {
          this.generation++;
          this.stateValue.set('context-required');
          this.timezoneValue.set(null);
        } else {
          this.generation++;
          this.stateValue.set('open');
          this.timezoneValue.set(null);
        }
      } else {
        this.clear();
      }
    });
  }

  refresh(): void {
    const identity = this.session.identity();
    if (identity?.role === 'USER' && identity.customerType === 'COMPANY') {
      this.load(undefined);
    }
  }

  markClosed(): void {
    // Une réponse métier company_shop_closed plus récente invalide l'état d'ouverture
    // précédemment chargé ; seul le profil Company principal utilise cette horloge serveur.
    const identity = this.session.identity();
    if (
      identity?.role === 'USER' && identity.customerType === 'COMPANY'
    ) {
      this.generation++;
      this.stateValue.set('closed');
    }
  }

  private load(companyId: string | undefined): void {
    // La génération empêche un refresh ou un changement de session d'accepter une réponse tardive.
    const generation = ++this.generation;
    this.stateValue.set('loading');
    this.timezoneValue.set(null);
    this.api.getStatus(companyId).subscribe({
      next: (status) => {
        if (generation !== this.generation) return;
        this.timezoneValue.set(status.timezone);
        this.stateValue.set(status.open ? 'open' : 'closed');
      },
      error: () => {
        if (generation !== this.generation) return;
        this.stateValue.set('error');
      },
    });
  }

  private clear(): void {
    this.generation++;
    this.stateValue.set('idle');
    this.timezoneValue.set(null);
  }
}
