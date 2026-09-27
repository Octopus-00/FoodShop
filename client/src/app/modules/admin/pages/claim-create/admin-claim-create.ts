import { HttpErrorResponse } from '@angular/common/http';
import { Component, ElementRef, inject, OnInit, signal, ViewChildren } from '@angular/core';
import { AbstractControl, FormControl, FormGroup, ReactiveFormsModule, ValidationErrors, ValidatorFn, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { AdminOrderDetail, AdminOrderItemDto } from '../../data-access/admin-order-detail-api.models';
import { AdminOrdersApiService } from '../../data-access/admin-orders-api.service';
import { AdminClaimsApiService } from '../../data-access/admin-claims-api.service';
import { AdminClaimReason, AdminCreateClaimRequest } from '../../data-access/admin-claims-api.models';
import { adminClaimReasonLabel } from '../../shared/admin-formatters';
const ID=/^[1-9][0-9]*$/;const QUANTITY=/^(?=.*[1-9])(?:0|[1-9][0-9]*)(?:\.[0-9]{1,3})?$/;
@Component({selector:'app-admin-claim-create',imports:[MatButtonModule,ReactiveFormsModule,RouterLink],templateUrl:'./admin-claim-create.html',styleUrl:'./admin-claim-create.scss'})
/** Crée une Claim à partir d'une Order livrée et de l'OrderItem historique désigné dans l'URL. */
export class AdminClaimCreatePage implements OnInit{
  private readonly claims=inject(AdminClaimsApiService);private readonly orders=inject(AdminOrdersApiService);private readonly route=inject(ActivatedRoute);private readonly router=inject(Router);
  @ViewChildren('field')private fields!: {toArray():ElementRef<HTMLElement>[]};
  readonly loading=signal(true);readonly contextError=signal('');readonly saving=signal(false);readonly formError=signal('');readonly quantityError=signal('');readonly reasonError=signal('');readonly descriptionError=signal('');
  readonly order=signal<AdminOrderDetail|null>(null);readonly item=signal<AdminOrderItemDto|null>(null);
  readonly reasons:readonly{value:AdminClaimReason;label:string}[]=['MISSING_PRODUCT','WRONG_PRODUCT','QUALITY_PROBLEM','WEIGHT_PROBLEM','DAMAGED_PRODUCT','OTHER'].map(value=>({value:value as AdminClaimReason,label:adminClaimReasonLabel(value)}));
  readonly form=new FormGroup({claimedQuantity:new FormControl('',{nonNullable:true,validators:[Validators.required,quantityValidator]}),reason:new FormControl<AdminClaimReason|''>('',{nonNullable:true,validators:Validators.required}),description:new FormControl('',{nonNullable:true})});
  private readonly orderId=this.route.snapshot.queryParamMap.get('order_id')??'';private readonly orderItemId=this.route.snapshot.queryParamMap.get('order_item_id')??'';
  constructor(){this.form.controls.description.setValidators(unicodeDescriptionValidator(()=>this.form.controls.reason.value==='OTHER'));this.form.controls.reason.valueChanges.subscribe(()=>this.form.controls.description.updateValueAndValidity())}
  ngOnInit():void{this.loadContext()}
  retry():void{if(!this.loading())this.loadContext()}
  // La quantité et le motif sont validés localement, puis l'API contrôle les invariants métier restants.
  submit():void{
    if(this.saving()||this.loading()||this.contextError()||!this.item())return;
    this.clearServerErrors();if(this.form.invalid){this.form.markAllAsTouched();setTimeout(()=>this.focusFirstInvalid());return}
    const value=this.form.getRawValue();const request:AdminCreateClaimRequest={order_id:this.orderId,order_item_id:this.orderItemId,claimed_quantity:value.claimedQuantity,reason:value.reason as AdminClaimReason,description:value.description.trim()===''?null:value.description};
    this.saving.set(true);this.claims.createClaim(request).subscribe({next:claim=>{void this.router.navigateByUrl(`/admin/claims/${claim.id}`)},error:failure=>{this.saving.set(false);this.classifyError(failure)}})
  }
  // Le contexte chargé confirme que la ligne appartient bien au snapshot de l'Order livrée.
  private loadContext():void{
    this.contextError.set('');this.order.set(null);this.item.set(null);
    if(!ID.test(this.orderId)||!ID.test(this.orderItemId)){this.loading.set(false);this.contextError.set('Le contexte de réclamation est invalide.');return}
    this.loading.set(true);this.orders.getOrder(this.orderId).subscribe({next:order=>{this.loading.set(false);if(order.status!=='DELIVERED'){this.contextError.set('La commande doit être livrée avant de créer une réclamation.');return}const item=order.items.find(candidate=>candidate.id===this.orderItemId);if(!item){this.contextError.set('La ligne de commande est introuvable.');return}this.order.set(order);this.item.set(item)},error:()=>{this.loading.set(false);this.contextError.set('Impossible de charger la ligne de commande.')}})
  }
  private classifyError(failure:unknown):void{
    const code=publicErrorCode(failure);
    if(code==='invalid_quantity')this.quantityError.set('Quantité réclamée invalide.');
    else if(code==='claim_quantity_exceeded')this.quantityError.set('La quantité réclamée dépasse la quantité disponible.');
    else if(code==='invalid_reason')this.reasonError.set('Motif de réclamation invalide.');
    else if(code==='invalid_description')this.descriptionError.set('Description de réclamation invalide.');
    else if(code==='order_not_delivered'){this.contextError.set('La commande doit être livrée avant de créer une réclamation.');}
    else if(code==='not_found')this.contextError.set('La commande ou sa ligne est introuvable.');
    else if(code==='forbidden')this.contextError.set('Vous ne pouvez pas créer cette réclamation.');
    else if(code==='invalid_request')this.formError.set('La demande de réclamation est invalide.');
    else this.formError.set('Impossible de créer la réclamation. Réessayez.');
  }
  private clearServerErrors():void{this.formError.set('');this.quantityError.set('');this.reasonError.set('');this.descriptionError.set('')}
  private focusFirstInvalid():void{this.fields.toArray().map(field=>field.nativeElement).find(field=>field.getAttribute('aria-invalid')==='true')?.focus()}
}
function quantityValidator(control:AbstractControl<string>):ValidationErrors|null{return QUANTITY.test(control.value)?null:{quantity:true}}
function unicodeDescriptionValidator(other:()=>boolean):ValidatorFn{return(control:AbstractControl<string>):ValidationErrors|null=>{const trimmed=control.value.trim();if(other()&&trimmed==='')return{required:true};return Array.from(control.value).length>1000?{maxlength:true}:null}}
function publicErrorCode(value:unknown):string|null{if(!(value instanceof HttpErrorResponse)||typeof value.error!=='object'||value.error===null)return null;const error=(value.error as Record<string,unknown>)['error'];if(typeof error!=='object'||error===null)return null;const code=(error as Record<string,unknown>)['code'];return typeof code==='string'?code:null}
