import { computed, Injectable, signal } from '@angular/core';

import { AuthIdentity } from '../auth/auth.models';

export type SessionStatus = 'unknown' | 'authenticated' | 'anonymous';

// Un snapshot unique maintient ensemble le statut et l'identité. Un simple booléen
// ne distinguerait pas une absence de session confirmée d'une restauration en cours.
type SessionSnapshot =
  | { readonly status: 'unknown'; readonly identity: null }
  | { readonly status: 'anonymous'; readonly identity: null }
  | { readonly status: 'authenticated'; readonly identity: AuthIdentity };

const UNKNOWN_SESSION: SessionSnapshot = { status: 'unknown', identity: null };
const ANONYMOUS_SESSION: SessionSnapshot = { status: 'anonymous', identity: null };

/** Autorité réactive du frontend sur l'état courant de la session. */
@Injectable({ providedIn: 'root' })
export class SessionState {
  // Seul ce service peut faire évoluer le snapshot ; les consommateurs reçoivent
  // des valeurs calculées en lecture seule et observent ainsi des transitions cohérentes.
  private readonly snapshot = signal<SessionSnapshot>(UNKNOWN_SESSION);

  readonly status = computed(() => this.snapshot().status);
  readonly identity = computed(() => this.snapshot().identity);
  readonly isAuthenticated = computed(() => this.snapshot().status === 'authenticated');

  setAuthenticated(identity: AuthIdentity): void {
    // La copie figée empêche un appelant de modifier ensuite l'identité partagée.
    const immutableIdentity = Object.freeze({ ...identity });
    this.snapshot.set({ status: 'authenticated', identity: immutableIdentity });
  }

  setAnonymous(): void {
    // `anonymous` est une conclusion : le serveur a confirmé l'absence de session.
    this.snapshot.set(ANONYMOUS_SESSION);
  }

  // Une vérification terminée sans session donne anonymous ; reset signifie
  // que la présence d'une session devra être déterminée à nouveau.
  reset(): void {
    this.snapshot.set(UNKNOWN_SESSION);
  }
}
