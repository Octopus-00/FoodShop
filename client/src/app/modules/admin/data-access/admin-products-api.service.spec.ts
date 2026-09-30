import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { AdminProductsApiService } from './admin-products-api.service';

// Captured HTTP requests cover projections, images and import/export while preserving exact raw bodies, identifiers and idempotency headers.
describe('AdminProductsApiService', () => {
  let api: AdminProductsApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    api = TestBed.inject(AdminProductsApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('maps exact bigint strings, nullable stock and all filters', () => {
    api.list({ page: 2, limit: 40, search: 'été', active: 'false', categoryId: '7', subcategoryId: '8' }).subscribe((page) => {
      expect(page.total).toBe(9007199254740993n);
      expect(page.items[0].id).toBe('9223372036854775807');
      expect(page.items[0].stockQuantity).toBeNull();
      expect(page.items[0].promotionStatus).toBe('SCHEDULED');
    });
    const request = http.expectOne((candidate) => candidate.url === '/admin/products');
    expect(request.request.params.get('q')).toBe('été');
    expect(request.request.params.get('active')).toBe('false');
    expect(request.request.params.get('category_id')).toBe('7');
    expect(request.request.params.get('subcategory_id')).toBe('8');
    request.flush({
      items: [{ id: '9223372036854775807', reference: 'REF', name: 'Été', detail: null, category_id: '7', category_name: 'Cat', category_active: false, subcategory_id: '8', subcategory_name: 'Sub', subcategory_active: false, price_cents: 1200, tax_category_id: '9', tax_rate: '8.10', unit: 'PIECE', origin: null, stock_quantity: null, minimum_stock: '0.000', critical: false, active: false, image_available: false, promotion_exists: true, promotion_status: 'SCHEDULED' }],
      page: 2,
      limit: 40,
      total: '9007199254740993',
    });
  });

  it('maps the complete active and inactive taxonomy', () => {
    api.taxonomy().subscribe((result) => {
      expect(result.categories[0].active).toBeFalse();
      expect(result.subcategories[0].categoryId).toBe('1');
    });
    http.expectOne('/admin/product-taxonomy?customer_type=INDIVIDUAL').flush({
      categories: [{ id: '1', name: 'Inactive', active: false }],
      subcategories: [{ id: '2', category_id: '1', name: 'Sub', active: true }],
    });
  });

  it('keeps the product unit and exact stock in search options', () => {
    api.search('ail', 'COMPANY').subscribe((items) => {
      expect(items[0].unit).toBe('KG');
      expect(items[0].stockQuantity).toBe('10.000');
    });
    const request = http.expectOne((candidate) => candidate.url === '/admin/products');
    expect(request.request.params.get('customer_type')).toBe('COMPANY');
    request.flush({
      items: [{ id: '7', reference: 'AIL', name: 'Ail', detail: null, category_id: '1', category_name: 'Légumes', category_active: true, subcategory_id: '2', subcategory_name: 'Ail', subcategory_active: true, price_cents: 3500, tax_category_id: '3', tax_rate: '2.60', unit: 'KG', origin: null, stock_quantity: '10.000', minimum_stock: '0.000', critical: false, active: true, image_available: true, promotion_exists: false, promotion_status: 'NONE' }],
      page: 1, limit: 20, total: '1',
    });
  });

  it('posts the exact create body and preserves bigint ids', () => {
    const body = { name: 'Nom', detail: null, category_id: '9007199254740993', subcategory_id: '2', price_cents: 450, unit: 'PIECE', unit_quantity: null, unit_content_value: null, unit_content_unit: null, weight_kg: null, origin: null, tax_category_id: '3', minimum_stock: '0.000', active: true };
    api.createProduct(body).subscribe((product) => expect(product.id).toBe('9223372036854775807'));
    const request = http.expectOne('/admin/products?customer_type=INDIVIDUAL');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual(body);
    request.flush({ product: { id: '9223372036854775807', reference: 'REF', name: 'Nom' } });
  });

  it('loads tax categories without hardcoded rates', () => {
    api.taxCategories().subscribe((items) => expect(items[0].rate).toBe('8.10'));
    http.expectOne('/admin/tax-categories').flush({ items: [{ id: '9', name: 'Standard', rate: '8.10', active: true }] });
  });

  it('loads detail and puts the exact optimistic update body', () => {
    const body = { name:'Nom',detail:null,category_id:'9007199254740993',subcategory_id:'2',price_cents:450,unit:'PIECE',unit_quantity:null,unit_content_value:null,unit_content_unit:null,weight_kg:null,origin:null,tax_category_id:'3',minimum_stock:'0.000',expected_updated_at:'2026-01-01T00:00:00Z' };
    api.updateProduct('9223372036854775807', body).subscribe((product) => {
      expect(product.categoryId).toBe('9007199254740993');
      expect(product.updatedAt).toBe('2026-01-02T00:00:00Z');
    });
    const request = http.expectOne('/admin/products/9223372036854775807?customer_type=INDIVIDUAL');
    expect(request.request.method).toBe('PATCH');
    expect(request.request.body).toEqual(body);
    request.flush({product:detailDto('2026-01-02T00:00:00Z')});
  });

  it('posts explicit activate and deactivate actions with the version only', () => {
    api.deactivateProduct('7','2026-01-01T00:00:00Z').subscribe();
    let request=http.expectOne('/admin/products/7/deactivate?customer_type=INDIVIDUAL');
    expect(request.request.method).toBe('POST'); expect(request.request.body).toEqual({expected_updated_at:'2026-01-01T00:00:00Z'}); request.flush({id:'7',active:false,updated_at:'2026-01-02T00:00:00Z'});
    api.activateProduct('7','2026-01-02T00:00:00Z').subscribe();
    request=http.expectOne('/admin/products/7/activate?customer_type=INDIVIDUAL');
    expect(request.request.method).toBe('POST'); expect(request.request.body).toEqual({expected_updated_at:'2026-01-02T00:00:00Z'}); request.flush({id:'7',active:true,updated_at:'2026-01-03T00:00:00Z'});
  });

  it('searches and publishes an existing physical product in the selected audience', () => {
    api.unpublished('lait', 'COMPANY').subscribe((items) => {
      expect(items[0].id).toBe('9007199254740993');
      expect(items[0].stockQuantity).toBe('12.000');
    });
    let request = http.expectOne((candidate) => candidate.url === '/admin/products/unpublished');
    expect(request.request.params.get('q')).toBe('lait');
    expect(request.request.params.get('customer_type')).toBe('COMPANY');
    request.flush({ items: [{ id: '9007199254740993', tax_category_id: '3', reference: 'LAIT', name: 'Lait', minimum_stock: '2.000', image_available: true, stock_quantity: '12.000' }] });

    const body = { category_id: '10', subcategory_id: '11', price_cents: 6551, active: true };
    api.publishExisting('9007199254740993', body, 'COMPANY').subscribe((product) => {
      expect(product.id).toBe('9223372036854775807');
      expect(product.priceCents).toBe(450);
    });
    request = http.expectOne('/admin/products/9007199254740993/publications?customer_type=COMPANY');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual(body);
    request.flush({ product: detailDto('2026-01-02T00:00:00Z') });
  });

  it('uploads multipart, deletes separately and creates a deterministic image URL', () => {
    const file = new File(['png'], '../../unsafe.png', { type: 'image/png' });
    api.uploadProductImage('9223372036854775807', file).subscribe((product) => {
      expect(product.hasCustomImage).toBeTrue();
      expect(product.imageUrl).toBe('/api/admin/products/1/image');
    });
    let request = http.expectOne('/admin/products/9223372036854775807/image');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body instanceof FormData).toBeTrue();
    expect((request.request.body as FormData).get('file')).toBe(file);
    expect(request.request.headers.has('Content-Type')).toBeFalse();
    request.flush({ product: detailDto('2026-01-03T00:00:00Z', true) });

    api.deleteProductImage('9223372036854775807').subscribe();
    request = http.expectOne('/admin/products/9223372036854775807/image');
    expect(request.request.method).toBe('DELETE');
    expect(request.request.body).toBeNull();
    request.flush(null);

    expect(api.productImageUrl({ imageUrl: '/admin/products/7/image', updatedAt: '2026-01-03T00:00:00+02:00' })).toBe('/api/admin/products/7/image?v=2026-01-03T00%3A00%3A00%2B02%3A00');
  });

  it('downloads the Products export as an observed Blob response', () => {
    api.exportProducts().subscribe((response) => {
      expect(response.body?.type).toBe('application/json');
      expect(response.headers.get('Content-Disposition')).toContain('foodshop-products-2026-09-21.json');
    });
    const request = http.expectOne('/admin/products/export');
    expect(request.request.method).toBe('GET');
    expect(request.request.responseType).toBe('blob');
    request.flush(new Blob(['{}'], { type: 'application/json' }), {
      headers: { 'Content-Disposition': 'attachment; filename="foodshop-products-2026-09-21.json"' },
    });
  });

  it('sends the exact same JSON string to Validate and Import and maps the plan', () => {
    const content = '{"schema_version":1,"products":[]}';
    const response = {
      valid: true,
      summary: { total: 0, updated: 0, unchanged: 0 },
      changes: [],
      errors: [],
      errors_truncated: false,
    };
    api.validateProductsImport(content).subscribe((plan) => expect(plan.errorsTruncated).toBeFalse());
    let request = http.expectOne('/admin/products/import/validate');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toBe(content);
    expect(request.request.headers.get('Content-Type')).toBe('application/json');
    expect(request.request.headers.has('Idempotency-Key')).toBeFalse();
    expect(request.request.headers.has('X-CSRF-Token')).toBeFalse();
    request.flush(response);

    api.importProducts(content).subscribe((plan) => expect(plan.summary.total).toBe(0));
    request = http.expectOne('/admin/products/import');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toBe(content);
    expect(request.request.headers.get('Content-Type')).toBe('application/json');
    expect(request.request.headers.has('Idempotency-Key')).toBeFalse();
    expect(request.request.headers.has('X-CSRF-Token')).toBeFalse();
    request.flush(response);
  });

  it('maps V2 validation and sends its deterministic key only on Import', () => {
    const content = '{"schema_version":2,"products":[]}';
    const validation = {
      valid: true,
      summary: { total: 2, created: 1, updated: 1, unchanged: 0 },
      operations: [
        { operation: 'create' as const, import_id: 'new-1', name: 'Nouveau', customer_types: ['INDIVIDUAL' as const, 'COMPANY' as const] },
        { operation: 'update' as const, id: '7', reference: 'REF-7', fields: ['name'] },
      ],
      errors: [], errors_truncated: false,
    };
    api.validateProductsImport(content).subscribe((plan) => {
      expect(plan.schemaVersion).toBe(2);
      if (plan.schemaVersion === 2) expect(plan.operations[0]).toEqual({ operation: 'create', importId: 'new-1', name: 'Nouveau', customerTypes: ['INDIVIDUAL', 'COMPANY'] });
    });
    let request = http.expectOne('/admin/products/import/validate');
    expect(request.request.headers.has('Idempotency-Key')).toBeFalse();
    request.flush(validation);

    api.importProducts(content, 'product-import-v2-abc').subscribe((plan) => {
      expect(plan.schemaVersion).toBe(2);
      if (plan.schemaVersion === 2 && plan.operations[0].operation === 'create') {
        expect(plan.operations[0].id).toBe('9007199254740993');
        expect(plan.operations[0].reference).toBe('NEW-001');
      }
    });
    request = http.expectOne('/admin/products/import');
    expect(request.request.body).toBe(content);
    expect(request.request.headers.get('Idempotency-Key')).toBe('product-import-v2-abc');
    request.flush({ ...validation, operations: [{ ...validation.operations[0], id: '9007199254740993', reference: 'NEW-001' }, validation.operations[1]] });
  });
});

function detailDto(updated_at:string, has_custom_image=false) { return {id:'9223372036854775807',reference:'REF',name:'Nom',detail:null,category_id:'9007199254740993',category_name:'Cat',subcategory_id:'2',subcategory_name:'Sub',price_cents:450,unit:'PIECE',unit_quantity:null,unit_content_value:null,unit_content_unit:null,weight_kg:null,origin:null,tax_category_id:'3',tax_category_name:'TVA',tax_rate:'8.10',minimum_stock:'0.000',active:true,current_stock:'7.000',created_at:'2026-01-01T00:00:00Z',updated_at,image_url:'/admin/products/1/image',has_custom_image}; }
