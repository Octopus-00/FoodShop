import { computed, Injectable, signal } from '@angular/core';

import { AuthIdentity } from '../auth/auth.models';

export type SessionStatus = 'unknown' | 'authenticated' | 'anonymous';

type SessionSnapshot =
  | { readonly status: 'unknown'; readonly identity: null }
  | { readonly status: 'anonymous'; readonly identity: null }
  | { readonly status: 'authenticated'; readonly identity: AuthIdentity };

const UNKNOWN_SESSION: SessionSnapshot = { status: 'unknown', identity: null };
const ANONYMOUS_SESSION: SessionSnapshot = { status: 'anonymous', identity: null };

@Injectable({ providedIn: 'root' })
export class SessionState {
  private readonly snapshot = signal<SessionSnapshot>(UNKNOWN_SESSION);

  readonly status = computed(() => this.snapshot().status);
  readonly identity = computed(() => this.snapshot().identity);
  readonly isAuthenticated = computed(() => this.snapshot().status === 'authenticated');

  setAuthenticated(identity: AuthIdentity): void {
    const immutableIdentity = Object.freeze({ ...identity });
    this.snapshot.set({ status: 'authenticated', identity: immutableIdentity });
  }

  setAnonymous(): void {
    this.snapshot.set(ANONYMOUS_SESSION);
  }

  // Une vérification terminée sans session donne anonymous ; reset signifie
  // que la présence d'une session devra être déterminée à nouveau.
  reset(): void {
    this.snapshot.set(UNKNOWN_SESSION);
  }
}
