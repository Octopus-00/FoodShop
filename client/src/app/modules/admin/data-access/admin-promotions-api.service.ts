import {HttpClient,HttpParams} from '@angular/common/http';import{inject,Injectable}from'@angular/core';import{map,Observable}from'rxjs';
import{mapAdminPromotion,mapAdminPromotionPage}from'./admin-promotions-api.mapper';import{AdminPromotion,AdminPromotionDto,AdminPromotionPage,AdminPromotionPageDto,AdminPromotionQuery,AdminPromotionWrite}from'./admin-promotions-api.models';
import{CatalogAudience}from'../shared/catalog-audience';
// Cette façade expose le cycle de vie des promotions ; désactiver conserve leur historique.
@Injectable({providedIn:'root'})export class AdminPromotionsApiService{private readonly http=inject(HttpClient);
list(q:AdminPromotionQuery):Observable<AdminPromotionPage>{let p=new HttpParams().set('page',q.page).set('limit',q.limit).set('customer_type',q.customerType??'INDIVIDUAL');if(q.search)p=p.set('q',q.search);if(q.status)p=p.set('status',q.status);return this.http.get<AdminPromotionPageDto>('/admin/promotions',{params:p}).pipe(map(mapAdminPromotionPage))}
create(x:AdminPromotionWrite,audience:CatalogAudience='INDIVIDUAL'):Observable<AdminPromotion>{return this.http.post<AdminPromotionDto>('/admin/promotions',body(x),{params:{customer_type:audience}}).pipe(map(mapAdminPromotion))}
update(id:string,x:AdminPromotionWrite,audience:CatalogAudience='INDIVIDUAL'):Observable<AdminPromotion>{return this.http.patch<AdminPromotionDto>(`/admin/promotions/${id}`,body(x,false),{params:{customer_type:audience}}).pipe(map(mapAdminPromotion))}
disable(id:string,audience:CatalogAudience='INDIVIDUAL'):Observable<void>{return this.http.post<void>(`/admin/promotions/${id}/disable`,{},{params:{customer_type:audience}})}}
function body(x:AdminPromotionWrite,includeProduct=true){return{...(includeProduct?{product_id:x.productId}:{}),promotional_price_net_cents:x.promotionalPriceNetCents,minimum_quantity:x.minimumQuantity,active:x.active,starts_at:x.startsAt,ends_at:x.endsAt}}
