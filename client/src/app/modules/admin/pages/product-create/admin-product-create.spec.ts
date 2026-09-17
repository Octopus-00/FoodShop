import { fakeAsync, TestBed, tick } from '@angular/core/testing';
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
    fixture.componentInstance.form.patchValue({ name: 'Nom', categoryId: '9007199254740993', subcategoryId: '2', price: '4.50', taxCategoryId: '9223372036854775807', unit: 'PIECE' });
    fixture.componentInstance.submit(); fixture.componentInstance.submit();
    expect(api.createProduct).toHaveBeenCalledTimes(1);
    const body = api.createProduct.calls.mostRecent().args[0];
    expect(body.price_cents).toBe(450); expect(body.category_id).toBe('9007199254740993'); expect(body.tax_category_id).toBe('9223372036854775807'); expect(body.minimum_stock).toBe('0'); expect(Object.keys(body)).not.toContain('initial_stock');
    expect(Object.keys(body)).not.toContain('reference');
    expect(fixture.componentInstance.activeCategories().length).toBe(1);
  });
  it('shows a compact zero initially and submits quantity strings without precision loss', () => {
    const fixture = TestBed.createComponent(AdminProductCreatePage); fixture.detectChanges();
    expect(fixture.componentInstance.form.controls.minimumStock.value).toBe('0');
    expect((fixture.nativeElement.querySelector('#minimum') as HTMLInputElement).value).toBe('0');
    api.createProduct.and.returnValue(new Subject<AdminCreatedProduct>());
    fixture.componentInstance.form.patchValue({ name: 'Nom', categoryId: '9007199254740993', subcategoryId: '2', price: '4.50', taxCategoryId: '9223372036854775807', unit: 'KG', unitQuantity: '2.500', unitContentValue: '2.050', unitContentUnit: 'KG', weightKg: '2.125', minimumStock: '0.125' });
    fixture.componentInstance.submit();
    const body = api.createProduct.calls.mostRecent().args[0];
    expect(body.unit_quantity).toBe('2.500');
    expect(body.unit_content_value).toBe('2.050');
    expect(body.weight_kg).toBe('2.125');
    expect(body.minimum_stock).toBe('0.125');
  });
  it('offers only PACKAGE_V2 sellable units while retaining descriptive content units', () => {
    const fixture = TestBed.createComponent(AdminProductCreatePage); fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;
    const unitOptions = Array.from(element.querySelectorAll<HTMLOptionElement>('#unit option')).map((option) => option.value);
    const contentOptions = Array.from(element.querySelectorAll<HTMLOptionElement>('#contentUnit option')).map((option) => option.value);
    expect(unitOptions).toEqual(['', 'PIECE', 'COLIS', 'BOUTEILLE', 'KG']);
    expect(contentOptions).toEqual(['', 'PIECE', 'COLIS', 'BOUTEILLE', 'KG', 'G', 'L', 'ML']);
  });
  it('requires a package weight only for KG and updates the price label without clearing it', () => {
    const fixture = TestBed.createComponent(AdminProductCreatePage); fixture.detectChanges();
    const component = fixture.componentInstance;
    component.form.controls.unit.setValue('PIECE'); fixture.detectChanges();
    expect(component.form.controls.weightKg.valid).toBeTrue();
    expect(fixture.nativeElement.querySelector('label[for="price"]').textContent).toContain('par pièce');

    component.form.controls.unit.setValue('KG'); fixture.detectChanges();
    expect(component.form.controls.weightKg.hasError('required')).toBeTrue();
    const weight = fixture.nativeElement.querySelector('#weight') as HTMLInputElement;
    expect(weight.required).toBeTrue();
    expect(weight.getAttribute('aria-describedby')).toBe('weight-help weight-error');
    expect(fixture.nativeElement.textContent).toContain('Prix HT par kg');
    expect(fixture.nativeElement.textContent).toContain('Utilisé pour calculer le prix des produits vendus au kg.');

    component.form.controls.weightKg.setValue('1.5');
    expect(component.form.controls.weightKg.valid).toBeTrue();
    component.form.controls.unit.setValue('COLIS'); fixture.detectChanges();
    expect(component.form.controls.weightKg.value).toBe('1.5');
    expect(component.form.controls.weightKg.valid).toBeTrue();
    expect(weight.required).toBeFalse();
    expect(fixture.nativeElement.querySelector('label[for="price"]').textContent).toContain('par colis');
  });
  it('keeps validation actionable and explains every invalid field without an HTTP call', fakeAsync(() => {
    const fixture = TestBed.createComponent(AdminProductCreatePage); fixture.detectChanges();
    fixture.componentInstance.form.patchValue({ detail: 'x'.repeat(256), origin: 'x'.repeat(101), unitQuantity: '0', unitContentValue: '0', weightKg: '-1', minimumStock: '-1' });
    const button = fixture.nativeElement.querySelector('button[type="submit"]') as HTMLButtonElement;
    expect(button.disabled).toBeFalse();
    fixture.componentInstance.submit(); fixture.detectChanges(); tick(); fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const message of ['Le nom est obligatoire.', 'Le détail ne peut pas dépasser 255 caractères.', 'L’origine ne peut pas dépasser 100 caractères.', 'Sélectionnez une catégorie.', 'Sélectionnez une sous-catégorie.', 'Le prix HT est obligatoire.', 'Sélectionnez une catégorie de TVA.', 'Sélectionnez une unité.', 'Saisissez une quantité positive', 'Saisissez un contenu positif', 'Le contenu et son unité doivent être renseignés ensemble.', 'Saisissez un poids positif', 'Saisissez un seuil positif ou nul']) expect(text).toContain(message);
    expect(api.createProduct).not.toHaveBeenCalled();
    expect((document.activeElement as HTMLElement).id).toBe('name');
    expect(fixture.nativeElement.querySelector('#reference').value).toBe('Générée automatiquement');

    api.createProduct.and.returnValue(new Subject<AdminCreatedProduct>());
    fixture.componentInstance.form.patchValue({ name: 'Nom', detail: '', origin: '', categoryId: '9007199254740993', subcategoryId: '2', price: '4.50', taxCategoryId: '9223372036854775807', unit: 'PIECE', unitQuantity: '', unitContentValue: '', unitContentUnit: '', weightKg: '', minimumStock: '0' });
    fixture.componentInstance.submit();
    expect(api.createProduct).toHaveBeenCalledTimes(1);
  }));
  it('reports generic failures without raw details', () => {
    const fixture = TestBed.createComponent(AdminProductCreatePage); fixture.detectChanges();
    fixture.componentInstance.form.patchValue({ name: 'Nom', categoryId: '9007199254740993', subcategoryId: '2', price: '4.50', taxCategoryId: '9223372036854775807', unit: 'PIECE' });
    api.createProduct.and.returnValue(throwError(() => ({ status: 409, message: 'SECRET' })));
    fixture.componentInstance.submit(); fixture.detectChanges(); expect(fixture.nativeElement.textContent).toContain('Impossible de créer le produit. Réessayez.'); expect(fixture.nativeElement.textContent).not.toContain('SECRET');
  });
});
