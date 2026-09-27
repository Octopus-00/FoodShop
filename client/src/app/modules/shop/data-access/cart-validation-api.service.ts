import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { CartLine } from '../models/cart.models';
import {
  cartValidationRequestFromLines,
  cartValidationResultFromDto,
  CartValidationResult,
} from './cart-validation-api.mapper';

@Injectable({ providedIn: 'root' })
/** Revalide un panier et son contexte Company sans créer de commande. */
export class CartValidationApiService {
  private readonly http = inject(HttpClient);

  validate(
    lines: readonly CartLine[],
    companyId: string | null,
  ): Observable<CartValidationResult> {
    const params = companyId === null ? undefined : new HttpParams().set('company_id', companyId);
    return this.http
      .post<unknown>('/catalog/cart/validate', cartValidationRequestFromLines(lines), { params })
      .pipe(map(cartValidationResultFromDto));
  }
}
