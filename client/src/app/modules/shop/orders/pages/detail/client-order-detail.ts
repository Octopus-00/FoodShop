import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { ActivatedRoute, RouterLink } from '@angular/router';

import { SessionState } from '../../../../../core/session/session-state';
import { ShopHeader } from '../../../shell/shop-header/shop-header';
import { ClientOrdersApiService } from '../../data-access/client-orders-api.service';
import { clientCashRounding, clientLinePrice, clientLineQuantity, clientMoney, clientOrderStatusLabel, clientPackageWeight, clientPaymentLabel, clientQuantity, clientTotalWeight, publicOrderEventLabel } from '../../models/client-order-formatters';
import { ClientOrderDetail } from '../../models/client-orders.models';

@Component({selector:'app-client-order-detail',imports:[DatePipe,MatButtonModule,MatProgressSpinnerModule,RouterLink,ShopHeader],templateUrl:'./client-order-detail.html',styleUrl:'./client-order-detail.scss'})
/** Présente l'Order historique identifiée par l'ID technique de la route. */
export class ClientOrderDetailPage {
  private readonly api=inject(ClientOrdersApiService);
  private readonly session=inject(SessionState);
  private readonly id=inject(ActivatedRoute).snapshot.paramMap.get('id') ?? '';
  private requestVersion=0;
  readonly order=signal<ClientOrderDetail|null>(null);
  readonly loading=signal(true);
  readonly notFound=signal(false);
  readonly error=signal(false);
  readonly statusLabel=clientOrderStatusLabel;
  readonly paymentLabel=clientPaymentLabel;
  readonly money=clientMoney;
  readonly cashRounding=clientCashRounding;
  readonly quantity=clientQuantity;
  readonly lineQuantity=clientLineQuantity;
  readonly linePrice=clientLinePrice;
  readonly packageWeight=clientPackageWeight;
  readonly totalWeight=clientTotalWeight;
  readonly eventLabel=publicOrderEventLabel;
  readonly title=computed(()=>this.order()?.orderNumber ?? 'Commande');
  readonly canViewInvoice=computed(()=>{
    // Le lien adapte la navigation au profil ; le guard et surtout l'API restent autoritaires.
    const identity=this.session.identity();
    return identity?.role==='USER'&&(identity.customerType==='INDIVIDUAL'||identity.customerType==='COMPANY');
  });

  constructor(){this.load();}
  refresh():void{if(!this.loading())this.load();}
  private load():void{
    // Version et userId empêchent une réponse tardive d'une ancienne session d'alimenter le
    // détail visible après un changement d'utilisateur.
    const requestVersion=++this.requestVersion;
    const userId=this.session.identity()?.userId ?? null;
    this.order.set(null);this.loading.set(true);this.notFound.set(false);this.error.set(false);
    this.api.getOrder(this.id).subscribe({next:order=>{if(!this.isCurrent(requestVersion,userId))return;this.order.set(order);this.loading.set(false);},error:(failure:HttpErrorResponse)=>{if(!this.isCurrent(requestVersion,userId))return;this.loading.set(false);if(failure.status===404)this.notFound.set(true);else this.error.set(true);}});
  }
  private isCurrent(requestVersion:number,userId:string|null):boolean{return requestVersion===this.requestVersion&&this.session.identity()?.userId===userId;}
}
