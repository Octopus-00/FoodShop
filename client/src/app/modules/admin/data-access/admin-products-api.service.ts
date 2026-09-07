import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import {
  AdminCreateProductRequest, AdminCreatedProduct, AdminProductActiveResult, AdminProductDetail, AdminProductDetailDto, AdminProductOption, AdminProductPage,
  AdminProductPageDto, AdminProductQuery, AdminProductSummaryDto, AdminTaxCategory,
  AdminTaxonomy, AdminTaxonomyDto, AdminUpdateProductRequest,
} from './admin-products-api.models';

interface CreatedProductEnvelopeDto { product: AdminCreatedProduct }
interface ProductDetailEnvelopeDto { product: AdminProductDetailDto }

@Injectable({ providedIn: 'root' })
export class AdminProductsApiService {
  private readonly http = inject(HttpClient);
  list(q: AdminProductQuery): Observable<AdminProductPage> {
    let p = new HttpParams().set('page', q.page).set('limit', q.limit);
    if (q.search) p = p.set('q', q.search);
    if (q.active) p = p.set('active', q.active);
    if (q.categoryId) p = p.set('category_id', q.categoryId);
    if (q.subcategoryId) p = p.set('subcategory_id', q.subcategoryId);
    return this.http.get<AdminProductPageDto>('/admin/products', { params: p }).pipe(map((x) => ({ items: x.items.map(mapProduct), page: x.page, limit: x.limit, total: BigInt(x.total) })));
  }
  taxonomy(): Observable<AdminTaxonomy> {
    return this.http.get<AdminTaxonomyDto>('/admin/product-taxonomy').pipe(map((x) => ({ categories: x.categories, subcategories: x.subcategories.map((s) => ({ id: s.id, categoryId: s.category_id, name: s.name, active: s.active })) })));
  }
  taxCategories(): Observable<AdminTaxCategory[]> { return this.http.get<{ items: AdminTaxCategory[] }>('/admin/tax-categories').pipe(map((x) => x.items)); }
  createProduct(body: AdminCreateProductRequest): Observable<AdminCreatedProduct> { return this.http.post<CreatedProductEnvelopeDto>('/admin/products', body).pipe(map((x) => x.product)); }
  getProduct(id: string): Observable<AdminProductDetail> { return this.http.get<ProductDetailEnvelopeDto>(`/admin/products/${id}`).pipe(map((x) => mapProductDetail(x.product))); }
  updateProduct(id: string, body: AdminUpdateProductRequest): Observable<AdminProductDetail> { return this.http.patch<ProductDetailEnvelopeDto>(`/admin/products/${id}`, body).pipe(map((x) => mapProductDetail(x.product))); }
  activateProduct(id: string, expectedUpdatedAt: string): Observable<AdminProductActiveResult> { return this.http.post<AdminProductActiveResult>(`/admin/products/${id}/activate`, { expected_updated_at: expectedUpdatedAt }); }
  deactivateProduct(id: string, expectedUpdatedAt: string): Observable<AdminProductActiveResult> { return this.http.post<AdminProductActiveResult>(`/admin/products/${id}/deactivate`, { expected_updated_at: expectedUpdatedAt }); }
  uploadProductImage(id: string, file: File): Observable<AdminProductDetail> { const body = new FormData(); body.append('file', file); return this.http.put<ProductDetailEnvelopeDto>(`/admin/products/${id}/image`, body).pipe(map((x) => mapProductDetail(x.product))); }
  deleteProductImage(id: string): Observable<void> { return this.http.delete<void>(`/admin/products/${id}/image`); }
  productImageUrl(product: Pick<AdminProductDetail, 'imageUrl' | 'updatedAt'>): string { return `${product.imageUrl}?v=${encodeURIComponent(product.updatedAt)}`; }
  search(q: string): Observable<AdminProductOption[]> { return this.list({ page: 1, limit: 20, search: q, active: 'true', categoryId: '', subcategoryId: '' }).pipe(map((x) => x.items.map((p) => ({ id: p.id, reference: p.reference, name: p.name, priceCents: p.priceCents, active: p.active })))); }
}
function mapProductDetail(x: AdminProductDetailDto): AdminProductDetail { return { id:x.id,reference:x.reference,name:x.name,detail:x.detail,categoryId:x.category_id,categoryName:x.category_name,subcategoryId:x.subcategory_id,subcategoryName:x.subcategory_name,priceCents:x.price_cents,unit:x.unit,unitQuantity:x.unit_quantity,unitContentValue:x.unit_content_value,unitContentUnit:x.unit_content_unit,weightKg:x.weight_kg,origin:x.origin,taxCategoryId:x.tax_category_id,taxCategoryName:x.tax_category_name,taxRate:x.tax_rate,minimumStock:x.minimum_stock,active:x.active,currentStock:x.current_stock,createdAt:x.created_at,updatedAt:x.updated_at,imageUrl:x.image_url,hasCustomImage:x.has_custom_image }; }
function mapProduct(x: AdminProductSummaryDto) { return { id: x.id, reference: x.reference, name: x.name, detail: x.detail, categoryId: x.category_id, categoryName: x.category_name, categoryActive: x.category_active, subcategoryId: x.subcategory_id, subcategoryName: x.subcategory_name, subcategoryActive: x.subcategory_active, priceCents: x.price_cents, taxCategoryId: x.tax_category_id, taxRate: x.tax_rate, unit: x.unit, origin: x.origin, stockQuantity: x.stock_quantity, minimumStock: x.minimum_stock, critical: x.critical, active: x.active, imageAvailable: x.image_available, promotionExists: x.promotion_exists, promotionStatus: x.promotion_status, updatedAt: x.updated_at }; }
