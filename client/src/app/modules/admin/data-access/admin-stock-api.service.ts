import { HttpClient,HttpParams } from '@angular/common/http';
import { inject,Injectable } from '@angular/core';
import { map,Observable } from 'rxjs';
import { mapAdminStockAdjustment,mapAdminStockPage } from './admin-stock-api.mapper';
import { AdminStockAdjustment,AdminStockAdjustmentDto,AdminStockAdjustmentType,AdminStockPage,AdminStockPageDto,AdminStockQuery } from './admin-stock-api.models';
// Cette façade transmet la quantité attendue afin que le backend détecte une modification concurrente du stock.
@Injectable({providedIn:'root'})export class AdminStockApiService{private readonly http=inject(HttpClient);list(query:AdminStockQuery):Observable<AdminStockPage>{let params=new HttpParams().set('page',query.page).set('limit',query.limit);if(query.search!=='')params=params.set('q',query.search);if(query.criticalOnly)params=params.set('critical','true');return this.http.get<AdminStockPageDto>('/admin/stock',{params}).pipe(map(mapAdminStockPage));}adjustStock(productId:string,quantity:string,expectedQuantity:string|null,movementType:AdminStockAdjustmentType):Observable<AdminStockAdjustment>{return this.http.post<AdminStockAdjustmentDto>(`/admin/stock/${productId}/adjust`,{quantity,expected_quantity:expectedQuantity,movement_type:movementType}).pipe(map(mapAdminStockAdjustment));}}
