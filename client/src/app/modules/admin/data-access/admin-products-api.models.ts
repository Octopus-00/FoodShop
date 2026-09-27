// L'id identifie techniquement le produit ; la référence est son identifiant métier et le nom son libellé.
// Le résumé agrège les données nécessaires à la liste Admin ; il ne remplace pas le détail éditable.
export type AdminProductPromotionStatus='NONE'|'EFFECTIVE'|'SCHEDULED'|'EXPIRED'|'INACTIVE';
export interface AdminProductSummaryDto{id:string;reference:string;name:string;detail:string|null;category_id:string;category_name:string;category_active:boolean;subcategory_id:string;subcategory_name:string;subcategory_active:boolean;price_cents:number;tax_category_id:string;tax_rate:string;unit:string;origin:string|null;stock_quantity:string|null;minimum_stock:string;critical:boolean;active:boolean;image_available:boolean;promotion_exists:boolean;promotion_status:AdminProductPromotionStatus;updated_at:string}
export interface AdminProductSummary{id:string;reference:string;name:string;detail:string|null;categoryId:string;categoryName:string;categoryActive:boolean;subcategoryId:string;subcategoryName:string;subcategoryActive:boolean;priceCents:number;taxCategoryId:string;taxRate:string;unit:string;origin:string|null;stockQuantity:string|null;minimumStock:string;critical:boolean;active:boolean;imageAvailable:boolean;promotionExists:boolean;promotionStatus:AdminProductPromotionStatus;updatedAt:string}
export interface AdminProductPageDto{items:AdminProductSummaryDto[];page:number;limit:number;total:string}
export interface AdminProductPage{items:AdminProductSummary[];page:number;limit:number;total:bigint}
import { CatalogAudience } from '../shared/catalog-audience';
export interface AdminProductQuery{page:number;limit:number;search:string;active:''|'true'|'false';categoryId:string;subcategoryId:string;customerType?:CatalogAudience}
export interface AdminTaxonomyDto{categories:{id:string;name:string;active:boolean}[];subcategories:{id:string;category_id:string;name:string;active:boolean}[]}
export interface AdminTaxonomy{categories:{id:string;name:string;active:boolean}[];subcategories:{id:string;categoryId:string;name:string;active:boolean}[]}
// Option légère consommée par Order Detail ; stockQuantity évite une requête Stock par produit proposé.
export interface AdminProductOption{id:string;reference:string;name:string;priceCents:number;unit?:string;active:boolean;stockQuantity?:string|null}

export interface AdminTaxCategory {
  id: string;
  name: string;
  rate: string;
  active: boolean;
}

// Le contrat d'écriture conserve les champs PACKAGE_V2 tels que le backend les valide et les persiste.
export interface AdminCreateProductRequest {
  name: string;
  detail: string | null;
  category_id: string;
  subcategory_id: string;
  price_cents: number;
  unit: string;
  unit_quantity: string | null;
  unit_content_value: string | null;
  unit_content_unit: string | null;
  weight_kg: string | null;
  origin: string | null;
  tax_category_id: string;
  minimum_stock: string;
  active: boolean;
}

export interface AdminCreatedProduct {
  id: string;
  reference: string;
  name: string;
}

export interface AdminProductDetailDto {
  id: string; reference: string; name: string; detail: string | null;
  category_id: string; category_name: string; subcategory_id: string; subcategory_name: string;
  price_cents: number; unit: string; unit_quantity: string | null;
  unit_content_value: string | null; unit_content_unit: string | null; weight_kg: string | null;
  origin: string | null; tax_category_id: string; tax_category_name: string; tax_rate: string;
  minimum_stock: string; active: boolean; current_stock: string;
  created_at: string; updated_at: string; image_url: string; has_custom_image: boolean;
}
export interface AdminProductDetail {
  id: string; reference: string; name: string; detail: string | null;
  categoryId: string; categoryName: string; subcategoryId: string; subcategoryName: string;
  priceCents: number; unit: string; unitQuantity: string | null;
  unitContentValue: string | null; unitContentUnit: string | null; weightKg: string | null;
  origin: string | null; taxCategoryId: string; taxCategoryName: string; taxRate: string;
  minimumStock: string; active: boolean; currentStock: string;
  createdAt: string; updatedAt: string; imageUrl: string; hasCustomImage: boolean;
}
export interface AdminUpdateProductRequest extends Omit<AdminCreateProductRequest, 'active' | 'reference'> { expected_updated_at: string; }
export interface AdminProductActiveResult { id: string; active: boolean; updated_at: string; }
export interface AdminUnpublishedProduct { id:string;taxCategoryId:string;reference:string;name:string;minimumStock:string;imageAvailable:boolean;stockQuantity:string|null }
export interface AdminPublishProductRequest { category_id:string;subcategory_id:string;price_cents:number;active:boolean }

// Ces unions discriminées reflètent les deux versions du protocole d'import renvoyées par le serveur.
export interface AdminProductImportV1Summary {
  total: number;
  updated: number;
  unchanged: number;
}

export interface AdminProductImportV2Summary extends AdminProductImportV1Summary {
  created: number;
}

export interface AdminProductImportChange {
  id: string;
  reference: string;
  fields: string[];
}

export interface AdminProductImportError {
  path: string;
  code: string;
  message: string;
}

interface AdminProductImportPlanBaseDto {
  valid: boolean;
  errors: AdminProductImportError[];
  errors_truncated: boolean;
}

export interface AdminProductImportV1PlanDto extends AdminProductImportPlanBaseDto {
  summary: AdminProductImportV1Summary;
  changes: AdminProductImportChange[];
}

export interface AdminProductImportV2CreateOperationDto {
  operation: 'create';
  import_id: string;
  name: string;
  customer_types: CatalogAudience[];
}

export interface AdminProductImportV2CreatedOperationDto extends AdminProductImportV2CreateOperationDto {
  id: string;
  reference: string;
}

export interface AdminProductImportV2UpdateOperationDto {
  operation: 'update';
  id: string;
  reference: string;
  fields: string[];
}

export interface AdminProductImportV2ValidationPlanDto extends AdminProductImportPlanBaseDto {
  summary: AdminProductImportV2Summary;
  operations: (AdminProductImportV2CreateOperationDto | AdminProductImportV2UpdateOperationDto)[];
}

export interface AdminProductImportV2ResultDto extends AdminProductImportPlanBaseDto {
  summary: AdminProductImportV2Summary;
  operations: (AdminProductImportV2CreatedOperationDto | AdminProductImportV2UpdateOperationDto)[];
}

export type AdminProductImportPlanDto = AdminProductImportV1PlanDto | AdminProductImportV2ValidationPlanDto;
export type AdminProductImportResultDto = AdminProductImportV1PlanDto | AdminProductImportV2ResultDto;

interface AdminProductImportPlanBase {
  valid: boolean;
  errors: AdminProductImportError[];
  errorsTruncated: boolean;
}

export interface AdminProductImportV1Plan extends AdminProductImportPlanBase {
  schemaVersion: 1;
  summary: AdminProductImportV1Summary;
  changes: AdminProductImportChange[];
}

export interface AdminProductImportV2CreateOperation {
  operation: 'create';
  importId: string;
  name: string;
  customerTypes: CatalogAudience[];
}

export interface AdminProductImportV2CreatedOperation extends AdminProductImportV2CreateOperation {
  id: string;
  reference: string;
}

export interface AdminProductImportV2UpdateOperation {
  operation: 'update';
  id: string;
  reference: string;
  fields: string[];
}

export interface AdminProductImportV2ValidationPlan extends AdminProductImportPlanBase {
  schemaVersion: 2;
  summary: AdminProductImportV2Summary;
  operations: (AdminProductImportV2CreateOperation | AdminProductImportV2UpdateOperation)[];
}

export interface AdminProductImportV2Result extends AdminProductImportPlanBase {
  schemaVersion: 2;
  summary: AdminProductImportV2Summary;
  operations: (AdminProductImportV2CreatedOperation | AdminProductImportV2UpdateOperation)[];
}

export type AdminProductImportPlan = AdminProductImportV1Plan | AdminProductImportV2ValidationPlan;
export type AdminProductImportResult = AdminProductImportV1Plan | AdminProductImportV2Result;
