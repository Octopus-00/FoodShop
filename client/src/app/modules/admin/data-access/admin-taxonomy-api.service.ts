import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import {
  mapAdminCategoriesEnvelope,
  mapAdminCategoryEnvelope,
  mapAdminSubcategoriesEnvelope,
  mapAdminSubcategoryEnvelope,
} from './admin-taxonomy-api.mapper';
import {
  AdminCategory,
  AdminCategoryInput,
  AdminCategoryUpdateInput,
  AdminSubcategory,
  AdminSubcategoryInput,
  AdminSubcategoryUpdateInput,
} from './admin-taxonomy-api.models';
import { CatalogAudience } from '../shared/catalog-audience';

// Tous les appels sont qualifiés par audience ; l'API reste l'autorité sur l'ordre et les conflits de version.
@Injectable({ providedIn: 'root' })
export class AdminTaxonomyApiService {
  private readonly http = inject(HttpClient);

  listCategories(audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminCategory[]> {
    return this.http.get<unknown>('/admin/categories', { params: { customer_type: audience } }).pipe(map(mapAdminCategoriesEnvelope));
  }

  createCategory(input: AdminCategoryInput, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminCategory> {
    return this.http
      .post<unknown>('/admin/categories', input, { params: { customer_type: audience } })
      .pipe(map(mapAdminCategoryEnvelope));
  }

  updateCategory(id: string, input: AdminCategoryUpdateInput, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminCategory> {
    return this.http
      .put<unknown>(`/admin/categories/${id}`, input, { params: { customer_type: audience } })
      .pipe(map(mapAdminCategoryEnvelope));
  }

  deleteCategory(id: string, expectedUpdatedAt: string, audience: CatalogAudience = 'INDIVIDUAL'): Observable<void> {
    return this.http.delete<void>(`/admin/categories/${id}`, {
      body: { expected_updated_at: expectedUpdatedAt },
      params: { customer_type: audience },
    });
  }

  reorderCategories(ids: string[], audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminCategory[]> {
    return this.http
      .put<unknown>('/admin/categories/order', { ids }, { params: { customer_type: audience } })
      .pipe(map(mapAdminCategoriesEnvelope));
  }

  listSubcategories(audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminSubcategory[]> {
    return this.http
      .get<unknown>('/admin/subcategories', { params: { customer_type: audience } })
      .pipe(map(mapAdminSubcategoriesEnvelope));
  }

  createSubcategory(input: AdminSubcategoryInput, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminSubcategory> {
    return this.http
      .post<unknown>('/admin/subcategories', input, { params: { customer_type: audience } })
      .pipe(map(mapAdminSubcategoryEnvelope));
  }

  updateSubcategory(
    id: string,
    input: AdminSubcategoryUpdateInput,
    audience: CatalogAudience = 'INDIVIDUAL',
  ): Observable<AdminSubcategory> {
    return this.http
      .put<unknown>(`/admin/subcategories/${id}`, input, { params: { customer_type: audience } })
      .pipe(map(mapAdminSubcategoryEnvelope));
  }

  deleteSubcategory(id: string, expectedUpdatedAt: string, audience: CatalogAudience = 'INDIVIDUAL'): Observable<void> {
    return this.http.delete<void>(`/admin/subcategories/${id}`, {
      body: { expected_updated_at: expectedUpdatedAt },
      params: { customer_type: audience },
    });
  }

  reorderSubcategories(
    categoryID: string,
    ids: string[],
    audience: CatalogAudience = 'INDIVIDUAL',
  ): Observable<AdminSubcategory[]> {
    return this.http
      .put<unknown>(
        '/admin/subcategories/order',
        { category_id: categoryID, ids },
        { params: { customer_type: audience } },
      )
      .pipe(map(mapAdminSubcategoriesEnvelope));
  }
}
