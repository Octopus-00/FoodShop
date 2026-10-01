import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { SupportedLanguage } from '../../../core/i18n/supported-languages';
import { catalogCategoriesFromDto, catalogProductPageFromDto } from './catalog-api.mapper';
import { CatalogCategoriesResponseDto, CatalogProductsResponseDto } from './catalog-api.models';
import {
  CatalogCategory,
  CatalogProductPage,
  CatalogProductQuery,
} from '../models/catalog.models';

/** Transport HTTP du Catalogue ; l'état, les filtres et la concurrence restent dans CatalogState. */
@Injectable({ providedIn: 'root' })
export class CatalogApiService {
  private readonly http = inject(HttpClient);

  getCategories(
    language: SupportedLanguage,
    companyId?: string,
  ): Observable<readonly CatalogCategory[]> {
    let params = new HttpParams().set('lang', language);
    if (companyId !== undefined) {
      params = params.set('company_id', companyId);
    }
    return this.http
      .get<CatalogCategoriesResponseDto>('/catalog/categories', {
        params,
      })
      .pipe(map(catalogCategoriesFromDto));
  }

  getProducts(query: CatalogProductQuery = {}): Observable<CatalogProductPage> {
    return this.http
      .get<CatalogProductsResponseDto>('/catalog/products', {
        params: catalogHttpParams(query),
      })
      .pipe(map(catalogProductPageFromDto));
  }
}

function catalogHttpParams(query: CatalogProductQuery): HttpParams {
  // Seuls les critères réellement présents sont envoyés : absence de filtre et
  // filtre vide conservent ainsi le contrat HTTP du catalogue complet.
  let params = new HttpParams();
  if (query.companyId !== undefined) {
    params = params.set('company_id', query.companyId);
  }
  if (query.categoryId !== undefined) {
    params = params.set('category_id', query.categoryId);
  }
  if (query.subcategoryId !== undefined) {
    params = params.set('subcategory_id', query.subcategoryId);
  }
  if (query.query !== undefined && query.query !== '') {
    params = params.set('q', query.query);
  }
  if (query.page !== undefined) {
    params = params.set('page', finiteInteger(query.page, 'page'));
  }
  if (query.limit !== undefined) {
    params = params.set('limit', finiteInteger(query.limit, 'limit'));
  }
  return params;
}

function finiteInteger(value: number, name: string): string {
  // Rejeter localement une pagination impossible évite d'émettre une requête ambiguë.
  if (!Number.isFinite(value) || !Number.isInteger(value)) {
    throw new TypeError(`${name} must be a finite integer`);
  }
  return String(value);
}
