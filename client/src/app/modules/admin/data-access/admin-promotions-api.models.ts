export type AdminPromotionStatus = 'EFFECTIVE'|'SCHEDULED'|'EXPIRED'|'INACTIVE';
export interface AdminPromotionDto { promotion_id:string;product_id:string;reference:string;product_name:string;normal_price_net_cents:number;promotional_price_net_cents:number;active:boolean;starts_at:string|null;ends_at:string|null;status:AdminPromotionStatus;effective:boolean;created_at:string;updated_at:string; }
export interface AdminPromotion { id:string;productId:string;reference:string;productName:string;normalPriceCents:number;promotionalPriceCents:number;active:boolean;startsAt:Date|null;endsAt:Date|null;status:AdminPromotionStatus;effective:boolean;createdAt:Date;updatedAt:Date; }
export interface AdminPromotionPageDto {items:AdminPromotionDto[];page:number;limit:number;total:string}
export interface AdminPromotionPage {items:AdminPromotion[];page:number;limit:number;total:bigint}
export interface AdminPromotionQuery {page:number;limit:number;search:string;status:''|AdminPromotionStatus;customerType?:CatalogAudience}
export interface AdminPromotionWrite {productId?:string;promotionalPriceNetCents:number;active:boolean;startsAt:string|null;endsAt:string|null}
export interface AdminProductOption {id:string;reference:string;name:string;priceCents:number;active:boolean}
import { CatalogAudience } from '../catalog-audience';
