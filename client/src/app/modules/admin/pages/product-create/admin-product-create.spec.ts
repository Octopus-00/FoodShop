import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminCreatedProduct } from '../../data-access/admin-products-api.models';
import { AdminProductCreatePage, parseExactCHFCents } from './admin-product-create';

describe('AdminProductCreatePage', () => {
  let api: jasmine.SpyObj<AdminProductsApiService>;
  beforeEach(async () => {
    api = jasmine.createSpyObj('AdminProductsApiService', ['taxonomy', 'taxCategories', 'createProduct']);
    api.taxonomy.and.returnValue(of({ categories: [{ id: '9007199254740993', name: 'Active', active: true }, { id: '8', name: 'Inactive', active: false }], subcategories: [{ id: '2', categoryId: '9007199254740993', name: 'Sub', active: true }] }));
    api.taxCategories.and.returnValue(of([{ id: '9223372036854775807', name: 'TVA', rate: '8.10', active: true }]));
    await TestBed.configureTestingModule({ imports: [AdminProductCreatePage], providers: [provideRouter([]), { provide: AdminProductsApiService, useValue: api }] }).compileComponents();
  });
  it('parses CHF exactly without floating point syntax', () => {
    expect(parseExactCHFCents('4')).toBe(400); expect(parseExactCHFCents('4.5')).toBe(450); expect(parseExactCHFCents('4.50')).toBe(450);
    for (const invalid of ['4.5.0', '4,50', '1e2', '-1', '4.500', '0']) expect(parseExactCHFCents(invalid)).toBeNull();
  });
  it('shows only active lookups and submits exact strings once', () => {
    const pending = new Subject<AdminCreatedProduct>(); api.createProduct.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminProductCreatePage); fixture.detectChanges();
    fixture.componentInstance.form.patchValue({ reference: 'REF', name: 'Nom', categoryId: '9007199254740993', subcategoryId: '2', price: '4.50', taxCategoryId: '9223372036854775807', unit: 'PIECE' });
    fixture.componentInstance.submit(); fixture.componentInstance.submit();
    expect(api.createProduct).toHaveBeenCalledTimes(1);
    const body = api.createProduct.calls.mostRecent().args[0];
    expect(body.price_cents).toBe(450); expect(body.category_id).toBe('9007199254740993'); expect(body.tax_category_id).toBe('9223372036854775807'); expect(body.minimum_stock).toBe('0.000'); expect(Object.keys(body)).not.toContain('initial_stock');
    expect(fixture.componentInstance.activeCategories().length).toBe(1);
  });
  it('reports duplicate and generic failures without raw details', () => {
    const fixture = TestBed.createComponent(AdminProductCreatePage); fixture.detectChanges();
    fixture.componentInstance.form.patchValue({ reference: 'REF', name: 'Nom', categoryId: '9007199254740993', subcategoryId: '2', price: '4.50', taxCategoryId: '9223372036854775807', unit: 'PIECE' });
    api.createProduct.and.returnValue(throwError(() => ({ status: 409, message: 'SECRET' })));
    fixture.componentInstance.submit(); fixture.detectChanges(); expect(fixture.nativeElement.textContent).toContain('Cette référence produit existe déjà.'); expect(fixture.nativeElement.textContent).not.toContain('SECRET');
  });
});
