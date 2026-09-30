import { HttpClient, HttpHeaders, HttpParams, HttpResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import {
  AdminCreateProductRequest, AdminCreatedProduct, AdminProductActiveResult, AdminProductDetail, AdminProductDetailDto, AdminProductOption, AdminProductPage,
  AdminProductPageDto, AdminProductQuery, AdminProductSummaryDto, AdminTaxCategory,
  AdminTaxonomy, AdminTaxonomyDto, AdminUpdateProductRequest, AdminUnpublishedProduct, AdminPublishProductRequest,
  AdminProductImportPlan, AdminProductImportPlanDto, AdminProductImportResult, AdminProductImportResultDto,
} from './admin-products-api.models';
import { CatalogAudience } from '../shared/catalog-audience';
import { apiUrl } from '../../../core/http/api-url';

interface CreatedProductEnvelopeDto { product: AdminCreatedProduct }
interface ProductDetailEnvelopeDto { product: AdminProductDetailDto }

// Cette façade centralise le transport HTTP Products et adapte les DTO sans porter les règles métier serveur.
@Injectable({ providedIn: 'root' })
export class AdminProductsApiService {
  private readonly http = inject(HttpClient);
  list(q: AdminProductQuery): Observable<AdminProductPage> {
    let p = new HttpParams().set('page', q.page).set('limit', q.limit);
    p = p.set('customer_type', q.customerType ?? 'INDIVIDUAL');
    if (q.search) p = p.set('q', q.search);
    if (q.active) p = p.set('active', q.active);
    if (q.categoryId) p = p.set('category_id', q.categoryId);
    if (q.subcategoryId) p = p.set('subcategory_id', q.subcategoryId);
    return this.http.get<AdminProductPageDto>('/admin/products', { params: p }).pipe(map((x) => ({ items: x.items.map(mapProduct), page: x.page, limit: x.limit, total: BigInt(x.total) })));
  }
  taxonomy(audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminTaxonomy> {
    return this.http.get<AdminTaxonomyDto>('/admin/product-taxonomy', { params: { customer_type: audience } }).pipe(map((x) => ({ categories: x.categories, subcategories: x.subcategories.map((s) => ({ id: s.id, categoryId: s.category_id, name: s.name, active: s.active })) })));
  }
  taxCategories(): Observable<AdminTaxCategory[]> { return this.http.get<{ items: AdminTaxCategory[] }>('/admin/tax-categories').pipe(map((x) => x.items)); }
  createProduct(body: AdminCreateProductRequest, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminCreatedProduct> { return this.http.post<CreatedProductEnvelopeDto>('/admin/products', body, { params: { customer_type: audience } }).pipe(map((x) => x.product)); }
  getProduct(id: string, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminProductDetail> { return this.http.get<ProductDetailEnvelopeDto>(`/admin/products/${id}`, { params: { customer_type: audience } }).pipe(map((x) => mapProductDetail(x.product))); }
  updateProduct(id: string, body: AdminUpdateProductRequest, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminProductDetail> { return this.http.patch<ProductDetailEnvelopeDto>(`/admin/products/${id}`, body, { params: { customer_type: audience } }).pipe(map((x) => mapProductDetail(x.product))); }
  activateProduct(id: string, expectedUpdatedAt: string, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminProductActiveResult> { return this.http.post<AdminProductActiveResult>(`/admin/products/${id}/activate`, { expected_updated_at: expectedUpdatedAt }, { params: { customer_type: audience } }); }
  deactivateProduct(id: string, expectedUpdatedAt: string, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminProductActiveResult> { return this.http.post<AdminProductActiveResult>(`/admin/products/${id}/deactivate`, { expected_updated_at: expectedUpdatedAt }, { params: { customer_type: audience } }); }
  uploadProductImage(id: string, file: File): Observable<AdminProductDetail> { const body = new FormData(); body.append('file', file); return this.http.put<ProductDetailEnvelopeDto>(`/admin/products/${id}/image`, body).pipe(map((x) => mapProductDetail(x.product))); }
  deleteProductImage(id: string): Observable<void> { return this.http.delete<void>(`/admin/products/${id}/image`); }
  productImageUrl(product: Pick<AdminProductDetail, 'imageUrl' | 'updatedAt'>): string { return `${apiUrl(product.imageUrl)}?v=${encodeURIComponent(product.updatedAt)}`; }
  // Order Detail réutilise la liste projetée, y compris son stock, pour construire ses options sans N+1 HTTP.
  search(q: string, audience: CatalogAudience = 'INDIVIDUAL'): Observable<AdminProductOption[]> { return this.list({ page: 1, limit: 20, search: q, active: 'true', categoryId: '', subcategoryId: '', customerType: audience }).pipe(map((x) => x.items.map((p) => ({ id: p.id, reference: p.reference, name: p.name, priceCents: p.priceCents, unit: p.unit, active: p.active, stockQuantity: p.stockQuantity })))); }
  unpublished(q:string,audience:CatalogAudience):Observable<AdminUnpublishedProduct[]>{return this.http.get<{items:{id:string;tax_category_id:string;reference:string;name:string;minimum_stock:string;image_available:boolean;stock_quantity:string|null}[]}>('/admin/products/unpublished',{params:{q,customer_type:audience}}).pipe(map(x=>x.items.map(item=>({id:item.id,taxCategoryId:item.tax_category_id,reference:item.reference,name:item.name,minimumStock:item.minimum_stock,imageAvailable:item.image_available,stockQuantity:item.stock_quantity}))))}
  publishExisting(id:string,body:AdminPublishProductRequest,audience:CatalogAudience):Observable<AdminProductDetail>{return this.http.post<ProductDetailEnvelopeDto>(`/admin/products/${id}/publications`,body,{params:{customer_type:audience}}).pipe(map(x=>mapProductDetail(x.product)))}
  // L'export reste un Blob afin de préserver exactement le document produit par l'API.
  exportProducts(): Observable<HttpResponse<Blob>> { return this.http.get('/admin/products/export', { observe: 'response', responseType: 'blob' }); }
  // Le JSON brut est transmis au serveur : Angular ne le parse pas et ne duplique pas son schéma de validation.
  validateProductsImport(content: string): Observable<AdminProductImportPlan> { return this.http.post<AdminProductImportPlanDto>('/admin/products/import/validate', content, { headers: jsonHeaders }).pipe(map(mapProductImportPlan)); }
  importProducts(content: string, idempotencyKey?: string): Observable<AdminProductImportResult> {
    const headers = idempotencyKey === undefined ? jsonHeaders : jsonHeaders.set('Idempotency-Key', idempotencyKey);
    return this.http.put<AdminProductImportResultDto>('/admin/products/import', content, { headers }).pipe(map(mapProductImportResult));
  }
}
const jsonHeaders = new HttpHeaders({ 'Content-Type': 'application/json' });
// Ces mappers adaptent le résultat serveur V1/V2 ; ils ne lisent jamais le fichier JSON source.
export function mapProductImportPlan(x: AdminProductImportPlanDto): AdminProductImportPlan {
  if ('operations' in x) {
    return { schemaVersion:2,valid:x.valid,summary:x.summary,operations:x.operations.map((operation) => operation.operation === 'create'
      ? { operation:'create',importId:operation.import_id,name:operation.name,customerTypes:operation.customer_types }
      : { operation:'update',id:operation.id,reference:operation.reference,fields:operation.fields }),errors:x.errors,errorsTruncated:x.errors_truncated };
  }
  return { schemaVersion:1,valid:x.valid,summary:x.summary,changes:x.changes,errors:x.errors,errorsTruncated:x.errors_truncated };
}
export function mapProductImportResult(x: AdminProductImportResultDto): AdminProductImportResult {
  if ('operations' in x) {
    return { schemaVersion:2,valid:x.valid,summary:x.summary,operations:x.operations.map((operation) => operation.operation === 'create'
      ? { operation:'create',importId:operation.import_id,id:operation.id,reference:operation.reference,name:operation.name,customerTypes:operation.customer_types }
      : { operation:'update',id:operation.id,reference:operation.reference,fields:operation.fields }),errors:x.errors,errorsTruncated:x.errors_truncated };
  }
  return { schemaVersion:1,valid:x.valid,summary:x.summary,changes:x.changes,errors:x.errors,errorsTruncated:x.errors_truncated };
}
// Les mappers Product traduisent les conventions HTTP vers le modèle Admin sans recalcul métier.
function mapProductDetail(x: AdminProductDetailDto): AdminProductDetail { return { id:x.id,reference:x.reference,name:x.name,detail:x.detail,categoryId:x.category_id,categoryName:x.category_name,subcategoryId:x.subcategory_id,subcategoryName:x.subcategory_name,priceCents:x.price_cents,unit:x.unit,unitQuantity:x.unit_quantity,unitContentValue:x.unit_content_value,unitContentUnit:x.unit_content_unit,weightKg:x.weight_kg,origin:x.origin,taxCategoryId:x.tax_category_id,taxCategoryName:x.tax_category_name,taxRate:x.tax_rate,minimumStock:x.minimum_stock,active:x.active,currentStock:x.current_stock,createdAt:x.created_at,updatedAt:x.updated_at,imageUrl:apiUrl(x.image_url),hasCustomImage:x.has_custom_image }; }
function mapProduct(x: AdminProductSummaryDto) { return { id: x.id, reference: x.reference, name: x.name, detail: x.detail, categoryId: x.category_id, categoryName: x.category_name, categoryActive: x.category_active, subcategoryId: x.subcategory_id, subcategoryName: x.subcategory_name, subcategoryActive: x.subcategory_active, priceCents: x.price_cents, taxCategoryId: x.tax_category_id, taxRate: x.tax_rate, unit: x.unit, origin: x.origin, stockQuantity: x.stock_quantity, minimumStock: x.minimum_stock, critical: x.critical, active: x.active, imageAvailable: x.image_available, promotionExists: x.promotion_exists, promotionStatus: x.promotion_status, updatedAt: x.updated_at }; }
