import { A11yModule } from '@angular/cdk/a11y';
import { Component, ElementRef, HostListener, inject, OnInit, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { AdminCompanyShopScheduleApiService } from '../../data-access/admin-company-shop-schedule-api.service';
import { CompanyShopSchedule, scheduleValidationError, ShopScheduleDay } from '../../data-access/admin-company-shop-schedule.models';

const dayNames = ['Lundi','Mardi','Mercredi','Jeudi','Vendredi','Samedi','Dimanche'];

@Component({ selector: 'app-admin-company-shop-schedule', imports: [A11yModule, MatButtonModule], templateUrl: './admin-company-shop-schedule.html', styleUrl: './admin-company-shop-schedule.scss' })
export class AdminCompanyShopSchedulePage implements OnInit {
  private readonly api = inject(AdminCompanyShopScheduleApiService);
  @ViewChild('saveButton') private saveButton?: ElementRef<HTMLButtonElement>;
  private dialogTrigger: HTMLElement | null = null;
  readonly loading=signal(true); readonly saving=signal(false); readonly dirty=signal(false); readonly error=signal(''); readonly message=signal(''); readonly validation=signal(''); readonly confirmClosed=signal(false); readonly schedule=signal<CompanyShopSchedule|null>(null); readonly days=signal<ShopScheduleDay[]>([]);
  readonly dayNames=dayNames;
  ngOnInit(): void { this.load(); }
  load(stale=false): void { this.loading.set(true); this.api.getCompanyShopSchedule().subscribe({next:(value)=>{this.apply(value);this.loading.set(false);if(stale)this.error.set('Les horaires ont été modifiés entre-temps. Les données ont été rechargées.');},error:()=>{this.loading.set(false);this.error.set('Impossible de charger les horaires.');}}); }
  addRange(dayIndex:number):void { this.change((days)=>days[dayIndex].ranges.push({start:'08:00',end:'12:00'})); }
  removeRange(dayIndex:number,rangeIndex:number):void { this.change((days)=>days[dayIndex].ranges.splice(rangeIndex,1)); }
  setStart(dayIndex:number,rangeIndex:number,event:Event):void { const value=(event.target as HTMLInputElement).value; this.change((days)=>days[dayIndex].ranges[rangeIndex].start=value); }
  setEnd(dayIndex:number,rangeIndex:number,event:Event):void { const value=(event.target as HTMLInputElement).value; this.change((days)=>days[dayIndex].ranges[rangeIndex].end=value); }
  setMidnight(dayIndex:number,rangeIndex:number):void { this.change((days)=>days[dayIndex].ranges[rangeIndex].end='24:00'); }
  submit(event?:Event):void { if(this.saving()||!this.schedule())return; const problem=scheduleValidationError(this.days());this.validation.set(problem??'');if(problem)return;if(this.days().every((day)=>day.ranges.length===0)){this.dialogTrigger=event?.currentTarget instanceof HTMLElement?event.currentTarget:this.saveButton?.nativeElement??null;this.confirmClosed.set(true);return;}this.save(); }
  confirmClosedWeek():void { this.confirmClosed.set(false);this.save(); }
  closeDialog():void { if(!this.confirmClosed())return;const trigger=this.dialogTrigger;this.confirmClosed.set(false);if(trigger?.isConnected)trigger.focus();this.dialogTrigger=null; }
  @HostListener('document:keydown.escape') onEscape():void { this.closeDialog(); }
  private save():void { const current=this.schedule();if(!current||this.saving())return;this.saving.set(true);this.error.set('');this.message.set('');this.api.updateCompanyShopSchedule({expected_version:current.version,days:this.days().map((day)=>({day_of_week:day.dayOfWeek,ranges:day.ranges.map((range)=>({...range}))}))}).subscribe({next:(value)=>{this.apply(value);this.saving.set(false);this.message.set('Horaires enregistrés.');},error:(failure)=>{this.saving.set(false);if(failure.error?.error?.code==='stale_shop_schedule')this.load(true);else this.error.set("Impossible d'enregistrer les horaires.");}}); }
  private change(update:(days:ShopScheduleDay[])=>void):void { const days=this.days().map((day)=>({dayOfWeek:day.dayOfWeek,ranges:day.ranges.map((range)=>({...range}))}));update(days);this.days.set(days);this.dirty.set(true);this.message.set('');this.validation.set(scheduleValidationError(days)??''); }
  private apply(value:CompanyShopSchedule):void { this.schedule.set(value);this.days.set(value.days.map((day)=>({dayOfWeek:day.dayOfWeek,ranges:day.ranges.map((range)=>({...range}))})));this.dirty.set(false);this.validation.set('');this.error.set(''); }
}
