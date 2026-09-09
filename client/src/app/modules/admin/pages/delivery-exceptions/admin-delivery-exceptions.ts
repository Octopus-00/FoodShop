import { A11yModule } from '@angular/cdk/a11y';
import { Component, ElementRef, HostListener, inject, OnInit, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { AdminDeliveryExceptionsApiService } from '../../data-access/admin-delivery-exceptions-api.service';
import { DeliveryException, deliveryExceptionValidation, normalizedReason } from '../../data-access/admin-delivery-exceptions.models';

type DialogMode='create'|'edit'|'delete'|null;
@Component({selector:'app-admin-delivery-exceptions',imports:[A11yModule,MatButtonModule],templateUrl:'./admin-delivery-exceptions.html',styleUrl:'./admin-delivery-exceptions.scss'})
export class AdminDeliveryExceptionsPage implements OnInit {
  private readonly api=inject(AdminDeliveryExceptionsApiService);
  @ViewChild('dateInput') private dateInput?:ElementRef<HTMLInputElement>;
  private trigger:HTMLElement|null=null;
  readonly loading=signal(true);readonly busy=signal(false);readonly error=signal('');readonly message=signal('');readonly validation=signal('');readonly items=signal<DeliveryException[]>([]);readonly mode=signal<DialogMode>(null);readonly selected=signal<DeliveryException|null>(null);readonly date=signal('');readonly available=signal(false);readonly reason=signal('');
  ngOnInit():void{this.load();}
  load(stale=false):void{this.loading.set(true);this.api.listDeliveryExceptions().subscribe({next:(value)=>{this.items.set(value.items);this.loading.set(false);if(stale)this.error.set("L'exception a été modifiée entre-temps. La liste a été rechargée.");},error:()=>{this.loading.set(false);this.error.set('Impossible de modifier les exceptions de livraison.');}});}
  openCreate(event?:Event):void{this.open('create',null,event);}
  openEdit(item:DeliveryException,event?:Event):void{this.open('edit',item,event);}
  openDelete(item:DeliveryException,event?:Event):void{this.open('delete',item,event);}
  close():void{if(this.busy()||this.mode()===null)return;const trigger=this.trigger;this.mode.set(null);this.selected.set(null);this.validation.set('');if(trigger?.isConnected)queueMicrotask(()=>trigger.focus());this.trigger=null;}
  setDate(event:Event):void{this.date.set((event.target as HTMLInputElement).value);this.validation.set('');}
  setAvailable(event:Event):void{this.available.set((event.target as HTMLInputElement).checked);}
  setReason(event:Event):void{this.reason.set((event.target as HTMLTextAreaElement).value);this.validation.set('');}
  save():void{if(this.busy())return;const problem=deliveryExceptionValidation(this.date(),this.reason());this.validation.set(problem??'');if(problem){this.dateInput?.nativeElement.focus();return;}this.busy.set(true);this.error.set('');const input={exception_date:this.date(),available:this.available(),reason:normalizedReason(this.reason())};const current=this.selected();const request=this.mode()==='edit'&&current?this.api.updateDeliveryException(current.id,{...input,expected_updated_at:current.updatedAt}):this.api.createDeliveryException(input);request.subscribe({next:(value)=>{this.items.update((items)=>this.sorted(this.mode()==='edit'?items.map((item)=>item.id===value.id?value:item):[...items,value]));this.busy.set(false);this.message.set(this.mode()==='edit'?'Exception de livraison enregistrée.':'Exception de livraison ajoutée.');this.finish();},error:(failure:unknown)=>{this.busy.set(false);const code=responseErrorCode(failure);if(code==='delivery_exception_date_exists')this.validation.set('Une exception existe déjà pour cette date.');else if(code==='stale_delivery_exception'){this.finish();this.load(true);}else this.error.set('Impossible de modifier les exceptions de livraison.');}});}
  remove():void{const current=this.selected();if(!current||this.busy())return;this.busy.set(true);this.error.set('');this.api.deleteDeliveryException(current.id,current.updatedAt).subscribe({next:()=>{this.items.update((items)=>items.filter((item)=>item.id!==current.id));this.busy.set(false);this.message.set('Exception de livraison supprimée.');this.finish();},error:(failure:unknown)=>{this.busy.set(false);if(responseErrorCode(failure)==='stale_delivery_exception'){this.finish();this.load(true);}else this.error.set('Impossible de modifier les exceptions de livraison.');}});}
  @HostListener('document:keydown.escape') onEscape():void{this.close();}
  private open(mode:DialogMode,item:DeliveryException|null,event?:Event):void{this.trigger=event?.currentTarget instanceof HTMLElement?event.currentTarget:null;this.selected.set(item);this.date.set(item?.exceptionDate??'');this.available.set(item?.available??false);this.reason.set(item?.reason??'');this.validation.set('');this.error.set('');this.message.set('');this.mode.set(mode);}
  private finish():void{const trigger=this.trigger;this.mode.set(null);this.selected.set(null);this.trigger=null;this.validation.set('');if(trigger?.isConnected)queueMicrotask(()=>trigger.focus());}
  private sorted(items:DeliveryException[]):DeliveryException[]{return [...items].sort((left,right)=>left.exceptionDate.localeCompare(right.exceptionDate)||left.id.length-right.id.length||left.id.localeCompare(right.id));}
}
function responseErrorCode(value:unknown):string|null{if(typeof value!=='object'||value===null)return null;const body=(value as Record<string,unknown>)['error'];if(typeof body!=='object'||body===null)return null;const detail=(body as Record<string,unknown>)['error'];if(typeof detail!=='object'||detail===null)return null;const code=(detail as Record<string,unknown>)['code'];return typeof code==='string'?code:null;}
