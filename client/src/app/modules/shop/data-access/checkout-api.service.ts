import { HttpClient, HttpHeaders } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { map, Observable } from 'rxjs';

import { checkoutResultFromDto } from './checkout-api.mapper';
import { CheckoutRequestDto, CheckoutResult } from './checkout-api.models';

export const CHECKOUT_IDEMPOTENCY_KEY_FACTORY = new InjectionToken<() => string>(
  'CHECKOUT_IDEMPOTENCY_KEY_FACTORY',
  { providedIn: 'root', factory: () => () => crypto.randomUUID() },
);

@Injectable({ providedIn: 'root' })
/** Crée la commande avec la clé qui identifie une tentative logique de Checkout. */
export class CheckoutApiService {
  private readonly http = inject(HttpClient);
  private readonly createKey = inject(CHECKOUT_IDEMPOTENCY_KEY_FACTORY);

  newIdempotencyKey(): string {
    return this.createKey();
  }

  checkout(request: CheckoutRequestDto, idempotencyKey: string): Observable<CheckoutResult> {
    return this.http
      .post<unknown>('/orders/checkout', request, {
        headers: new HttpHeaders({ 'Idempotency-Key': idempotencyKey }),
      })
      .pipe(map(checkoutResultFromDto));
  }
}
