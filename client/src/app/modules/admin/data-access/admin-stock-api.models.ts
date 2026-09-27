// La projection rapproche quantité courante et seuil produit sans confondre catalogue et mouvements historiques.
export interface AdminStockItemDto { readonly product_id:string;readonly reference:string;readonly name:string;readonly unit:string;readonly quantity:string|null;readonly minimum_stock:string;readonly critical:boolean }
export interface AdminStockPageDto { readonly items:readonly AdminStockItemDto[];readonly page:number;readonly limit:number;readonly total:string }
export interface AdminStockItem { readonly productId:string;readonly reference:string;readonly name:string;readonly unit:string;readonly quantity:string|null;readonly minimumStock:string;readonly critical:boolean }
export interface AdminStockPage { readonly items:readonly AdminStockItem[];readonly page:number;readonly limit:number;readonly total:string }
export interface AdminStockQuery { readonly page:number;readonly limit:number;readonly search:string;readonly criticalOnly:boolean }
// Ces motifs décrivent une correction manuelle ; vente et remplacement proviennent d'autres flux.
export type AdminStockAdjustmentType = 'RECEIPT'|'ADJUSTMENT'|'LOSS'|'RETURN';
export interface AdminStockAdjustmentDto { readonly product_id:string;readonly quantity:string;readonly minimum_stock:string;readonly critical:boolean }
export interface AdminStockAdjustment { readonly productId:string;readonly quantity:string;readonly minimumStock:string;readonly critical:boolean }
