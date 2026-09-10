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

@Injectable({ providedIn: 'root' })
export class AdminTaxonomyApiService {
  private readonly http = inject(HttpClient);

  listCategories(): Observable<AdminCategory[]> {
    return this.http.get<unknown>('/admin/categories').pipe(map(mapAdminCategoriesEnvelope));
  }

  createCategory(input: AdminCategoryInput): Observable<AdminCategory> {
    return this.http
      .post<unknown>('/admin/categories', input)
      .pipe(map(mapAdminCategoryEnvelope));
  }

  updateCategory(id: string, input: AdminCategoryUpdateInput): Observable<AdminCategory> {
    return this.http
      .put<unknown>(`/admin/categories/${id}`, input)
      .pipe(map(mapAdminCategoryEnvelope));
  }

  deleteCategory(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.delete<void>(`/admin/categories/${id}`, {
      body: { expected_updated_at: expectedUpdatedAt },
    });
  }

  listSubcategories(): Observable<AdminSubcategory[]> {
    return this.http
      .get<unknown>('/admin/subcategories')
      .pipe(map(mapAdminSubcategoriesEnvelope));
  }

  createSubcategory(input: AdminSubcategoryInput): Observable<AdminSubcategory> {
    return this.http
      .post<unknown>('/admin/subcategories', input)
      .pipe(map(mapAdminSubcategoryEnvelope));
  }

  updateSubcategory(
    id: string,
    input: AdminSubcategoryUpdateInput,
  ): Observable<AdminSubcategory> {
    return this.http
      .put<unknown>(`/admin/subcategories/${id}`, input)
      .pipe(map(mapAdminSubcategoryEnvelope));
  }

  deleteSubcategory(id: string, expectedUpdatedAt: string): Observable<void> {
    return this.http.delete<void>(`/admin/subcategories/${id}`, {
      body: { expected_updated_at: expectedUpdatedAt },
    });
  }
}
