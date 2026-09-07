import {HttpClient,HttpParams} from '@angular/common/http';import{inject,Injectable}from'@angular/core';import{map,Observable}from'rxjs';
import{mapAdminPromotion,mapAdminPromotionPage}from'./admin-promotions-api.mapper';import{AdminPromotion,AdminPromotionDto,AdminPromotionPage,AdminPromotionPageDto,AdminPromotionQuery,AdminPromotionWrite}from'./admin-promotions-api.models';
@Injectable({providedIn:'root'})export class AdminPromotionsApiService{private readonly http=inject(HttpClient);
list(q:AdminPromotionQuery):Observable<AdminPromotionPage>{let p=new HttpParams().set('page',q.page).set('limit',q.limit);if(q.search)p=p.set('q',q.search);if(q.status)p=p.set('status',q.status);return this.http.get<AdminPromotionPageDto>('/admin/promotions',{params:p}).pipe(map(mapAdminPromotionPage))}
create(x:AdminPromotionWrite):Observable<AdminPromotion>{return this.http.post<AdminPromotionDto>('/admin/promotions',body(x)).pipe(map(mapAdminPromotion))}
update(id:string,x:AdminPromotionWrite):Observable<AdminPromotion>{return this.http.patch<AdminPromotionDto>(`/admin/promotions/${id}`,body(x,false)).pipe(map(mapAdminPromotion))}
disable(id:string):Observable<void>{return this.http.post<void>(`/admin/promotions/${id}/disable`,{})}}
function body(x:AdminPromotionWrite,includeProduct=true){return{...(includeProduct?{product_id:x.productId}:{}),promotional_price_net_cents:x.promotionalPriceNetCents,active:x.active,starts_at:x.startsAt,ends_at:x.endsAt}}
