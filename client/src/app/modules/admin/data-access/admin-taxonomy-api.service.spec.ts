import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { AdminTaxonomyApiService } from './admin-taxonomy-api.service';

// Captured requests exercise Category and Subcategory CRUD, complete reordering and optimistic timestamps; flush() provides authoritative DTOs without network traffic.
describe('AdminTaxonomyApiService', () => {
  let api: AdminTaxonomyApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    api = TestBed.inject(AdminTaxonomyApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('strictly maps categories and preserves bigint IDs and opaque timestamps', () => {
    api.listCategories().subscribe((items) => {
      expect(items).toEqual([
        {
          id: '9007199254740993',
          name: 'Fruits',
          active: true,
          createdAt: 'opaque-created',
          updatedAt: 'opaque-updated',
        },
      ]);
    });
    http.expectOne('/admin/categories?customer_type=INDIVIDUAL').flush({
      categories: [categoryDto('9007199254740993')],
    });
  });

  it('strictly maps subcategories and preserves both IDs', () => {
    api.listSubcategories().subscribe((items) => {
      expect(items[0].id).toBe('9223372036854775807');
      expect(items[0].categoryId).toBe('9007199254740993');
      expect(items[0].updatedAt).toBe('opaque-updated');
    });
    http.expectOne('/admin/subcategories?customer_type=INDIVIDUAL').flush({
      subcategories: [subcategoryDto('9223372036854775807', '9007199254740993')],
    });
  });

  it('uses the Category create, update and delete contracts exactly', () => {
    api.createCategory({ name: 'Fruits', active: true }).subscribe();
    const create = http.expectOne('/admin/categories?customer_type=INDIVIDUAL');
    expect(create.request.method).toBe('POST');
    expect(create.request.body).toEqual({ name: 'Fruits', active: true });
    create.flush({ category: categoryDto('9007199254740993') });

    api.updateCategory('9007199254740993', {
      name: 'Fruits frais',
      active: false,
      expected_updated_at: 'opaque-updated',
    }).subscribe();
    const update = http.expectOne('/admin/categories/9007199254740993?customer_type=INDIVIDUAL');
    expect(update.request.method).toBe('PUT');
    expect(update.request.body.expected_updated_at).toBe('opaque-updated');
    update.flush({ category: categoryDto('9007199254740993') });

    api.deleteCategory('9007199254740993', 'opaque-updated').subscribe();
    const remove = http.expectOne('/admin/categories/9007199254740993?customer_type=INDIVIDUAL');
    expect(remove.request.method).toBe('DELETE');
    expect(remove.request.body).toEqual({ expected_updated_at: 'opaque-updated' });
    remove.flush(null);
  });

  it('uses the Subcategory create, update and delete contracts exactly', () => {
    const id = '9223372036854775807';
    const categoryID = '9007199254740993';
    api.createSubcategory({ category_id: categoryID, name: 'Agrumes', active: true }).subscribe();
    const create = http.expectOne('/admin/subcategories?customer_type=INDIVIDUAL');
    expect(create.request.method).toBe('POST');
    expect(create.request.body.category_id).toBe(categoryID);
    create.flush({ subcategory: subcategoryDto(id, categoryID) });

    api.updateSubcategory(id, {
      category_id: categoryID,
      name: 'Agrumes frais',
      active: false,
      expected_updated_at: 'opaque-updated',
    }).subscribe();
    const update = http.expectOne(`/admin/subcategories/${id}?customer_type=INDIVIDUAL`);
    expect(update.request.method).toBe('PUT');
    expect(update.request.body.expected_updated_at).toBe('opaque-updated');
    update.flush({ subcategory: subcategoryDto(id, categoryID) });

    api.deleteSubcategory(id, 'opaque-updated').subscribe();
    const remove = http.expectOne(`/admin/subcategories/${id}?customer_type=INDIVIDUAL`);
    expect(remove.request.method).toBe('DELETE');
    expect(remove.request.body).toEqual({ expected_updated_at: 'opaque-updated' });
    remove.flush(null);
  });

  it('sends complete Category order and maps the authoritative response', () => {
    const proposed = ['30', '10', '20'];
    let received: string[] = [];
    api.reorderCategories(proposed, 'COMPANY').subscribe((items) => {
      received = items.map((item) => item.id);
    });
    const request = http.expectOne('/admin/categories/order?customer_type=COMPANY');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual({ ids: proposed });
    request.flush({ categories: [categoryDto('10'), categoryDto('30'), categoryDto('20')] });
    expect(received).toEqual(['10', '30', '20']);
  });

  it('sends complete Subcategory order for one parent and maps the authoritative response', () => {
    const proposed = ['103', '101', '102'];
    let received: string[] = [];
    api.reorderSubcategories('10', proposed, 'INDIVIDUAL').subscribe((items) => {
      received = items.map((item) => item.id);
    });
    const request = http.expectOne('/admin/subcategories/order?customer_type=INDIVIDUAL');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual({ category_id: '10', ids: proposed });
    request.flush({
      subcategories: [
        subcategoryDto('101', '10'),
        subcategoryDto('103', '10'),
        subcategoryDto('102', '10'),
      ],
    });
    expect(received).toEqual(['101', '103', '102']);
  });

  it('rejects unexpected keys, invalid types and noncanonical IDs', () => {
    const errors: unknown[] = [];
    api.listCategories().subscribe({ error: (failure) => errors.push(failure) });
    http.expectOne('/admin/categories?customer_type=INDIVIDUAL').flush({
      categories: [{ ...categoryDto('01'), extra: true }],
    });
    api.listSubcategories().subscribe({ error: (failure) => errors.push(failure) });
    http.expectOne('/admin/subcategories?customer_type=INDIVIDUAL').flush({
      subcategories: [{ ...subcategoryDto('2', '1'), active: 'true' }],
    });
    expect(errors.length).toBe(2);
  });

  it('passes public business errors through for the page to classify', () => {
    let status = 0;
    api.createCategory({ name: 'Fruits', active: true }).subscribe({
      error: (failure: HttpErrorResponse) => (status = failure.status),
    });
    http.expectOne('/admin/categories?customer_type=INDIVIDUAL').flush(
      { error: { code: 'category_name_exists', message: 'Conflit.' } },
      { status: 409, statusText: 'Conflict' },
    );
    expect(status).toBe(409);
  });
});

function categoryDto(id: string) {
  return {
    id,
    name: 'Fruits',
    active: true,
    created_at: 'opaque-created',
    updated_at: 'opaque-updated',
  };
}

function subcategoryDto(id: string, categoryID: string) {
  return {
    id,
    category_id: categoryID,
    name: 'Agrumes',
    active: true,
    created_at: 'opaque-created',
    updated_at: 'opaque-updated',
  };
}
