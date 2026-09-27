import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { CreateDeliveryExceptionRequest, DeliveryException, DeliveryExceptionList, mapDeliveryException, mapDeliveryExceptionList, UpdateDeliveryExceptionRequest } from './admin-delivery-exceptions.models';

@Injectable({providedIn:'root'})
/** Expose le CRUD des dérogations datées à la configuration de livraison régulière. */
export class AdminDeliveryExceptionsApiService {
  private readonly http=inject(HttpClient);
  listDeliveryExceptions():Observable<DeliveryExceptionList>{return this.http.get<unknown>('/admin/settings/delivery-exceptions').pipe(map(mapDeliveryExceptionList));}
  createDeliveryException(input:CreateDeliveryExceptionRequest):Observable<DeliveryException>{return this.http.post<unknown>('/admin/settings/delivery-exceptions',input).pipe(map(mapDeliveryException));}
  updateDeliveryException(id:string,input:UpdateDeliveryExceptionRequest):Observable<DeliveryException>{return this.http.put<unknown>(`/admin/settings/delivery-exceptions/${id}`,input).pipe(map(mapDeliveryException));}
  deleteDeliveryException(id:string,expectedUpdatedAt:string):Observable<void>{return this.http.delete<void>(`/admin/settings/delivery-exceptions/${id}`,{body:{expected_updated_at:expectedUpdatedAt}});}
}
