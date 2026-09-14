import { DOCUMENT } from '@angular/common';
import { inject, Injectable } from '@angular/core';

export interface PasswordFragmentWindow {
  readonly location: { readonly hash: string; readonly pathname: string; readonly search: string };
  readonly history: {
    readonly state: unknown;
    replaceState(state: unknown, title: string, url?: string | URL | null): void;
  };
}

export function consumePasswordTokenFragment(window: PasswordFragmentWindow): string | null {
  const fragment = window.location.hash.startsWith('#') ? window.location.hash.slice(1) : '';
  const parameters = new URLSearchParams(fragment);
  const tokens = parameters.getAll('token');
  window.history.replaceState(window.history.state, '', `${window.location.pathname}${window.location.search}`);
  return parameters.size === 1 && tokens.length === 1 && tokens[0] !== '' ? tokens[0] : null;
}

@Injectable({ providedIn: 'root' })
export class PasswordTokenFragmentService {
  private readonly document = inject(DOCUMENT);

  consume(): string | null {
    const window = this.document.defaultView;
    return window === null ? null : consumePasswordTokenFragment(window);
  }
}
