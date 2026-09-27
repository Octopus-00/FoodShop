import { TestBed } from '@angular/core/testing';import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';import { BehaviorSubject, of, Subject, throwError } from 'rxjs';
import { AdminClaimsApiService } from '../../data-access/admin-claims-api.service';import { AdminClaimsPage } from './admin-claims';import { AdminClaimsPage as ClaimsPage } from '../../data-access/admin-claims-api.models';
// Route-backed filters and delayed API responses verify that order-number searches, pagination and stale list results remain synchronized.
describe('AdminClaimsPage',()=>{let api:jasmine.SpyObj<AdminClaimsApiService>;let params:BehaviorSubject<ReturnType<typeof convertToParamMap>>;beforeEach(async()=>{api=jasmine.createSpyObj('AdminClaimsApiService',['list']);params=new BehaviorSubject(convertToParamMap({}));await TestBed.configureTestingModule({imports:[AdminClaimsPage],providers:[provideRouter([]),{provide:AdminClaimsApiService,useValue:api},{provide:ActivatedRoute,useValue:{queryParamMap:params}}]}).compileComponents()});
it('shows loading, list snapshots, large total and detail navigation',()=>{const pending=new Subject<ClaimsPage>();api.list.and.returnValue(pending);const fixture=TestBed.createComponent(AdminClaimsPage);fixture.detectChanges();expect(fixture.nativeElement.textContent).toContain('Chargement');pending.next(page('90071992547409931234'));fixture.detectChanges();const text=fixture.nativeElement.textContent;expect(text).toContain('FS-1');expect(text).toContain('Pommes');expect(text).toContain('1.25 KG');expect(text).toContain('Problème de qualité');expect(fixture.nativeElement.querySelector('a[href="/admin/claims/10"]')).not.toBeNull();expect(fixture.componentInstance.hasNext()).toBeTrue()});
it('shows empty, controlled error and retries',()=>{api.list.and.returnValues(of(page('0',[])),throwError(()=>new Error('SECRET')),of(page()));const fixture=TestBed.createComponent(AdminClaimsPage);fixture.detectChanges();expect(fixture.nativeElement.textContent).toContain('Aucune réclamation');fixture.componentInstance.retry();fixture.detectChanges();expect(fixture.nativeElement.textContent).toContain('Impossible de charger');expect(fixture.nativeElement.textContent).not.toContain('SECRET');fixture.componentInstance.retry();expect(api.list).toHaveBeenCalledTimes(3)});
it('reflects filters/page in URL and resets the page',()=>{api.list.and.returnValue(of(page()));params.next(convertToParamMap({page:'2',status:'OPEN',order_number:'FS-20260911-ZSEIGQ'}));const fixture=TestBed.createComponent(AdminClaimsPage);fixture.detectChanges();expect(api.list).toHaveBeenCalledWith({page:2,limit:40,status:'OPEN',orderNumber:'FS-20260911-ZSEIGQ'});const navigate=spyOn(TestBed.inject(Router),'navigate').and.resolveTo(true);fixture.componentInstance.selectStatus('REFUSED');expect(navigate).toHaveBeenCalledWith([],{relativeTo:jasmine.anything(),queryParams:{page:null,status:'REFUSED',order_number:'FS-20260911-ZSEIGQ'}})});
it('rejects invalid order filter and ignores a stale response',()=>{const first=new Subject<ClaimsPage>(),second=new Subject<ClaimsPage>();api.list.and.returnValues(first,second);const fixture=TestBed.createComponent(AdminClaimsPage);fixture.detectChanges();params.next(convertToParamMap({status:'OPEN'}));second.next(page('1'));first.error(new Error('late'));fixture.detectChanges();expect(fixture.nativeElement.textContent).toContain('Pommes');expect(fixture.nativeElement.textContent).not.toContain('Impossible');fixture.componentInstance.orderNumber.setValue('INVALID');fixture.componentInstance.applyOrderFilter();expect(fixture.componentInstance.orderFilterInvalid()).toBeTrue()});
it('keeps all nine claim fields and distinct order and claim destinations in the responsive row',()=>{api.list.and.returnValue(of(page()));const fixture=TestBed.createComponent(AdminClaimsPage);fixture.detectChanges();const row=fixture.nativeElement.querySelector('tbody tr') as HTMLTableRowElement;expect(row.querySelectorAll('td').length).toBe(9);expect(row.textContent).toContain('Réclamation #10');expect(row.querySelector('.status-open')?.textContent).toContain('Ouverte');expect(row.querySelector('.order-cell a')?.getAttribute('href')).toBe('/admin/orders/20');expect(row.querySelector('.action-cell a')?.getAttribute('href')).toBe('/admin/claims/10')});
it('submits a trimmed business order number with the selected status and resets page 2 to page 1',()=>{
  api.list.and.returnValue(of(page()));
  params.next(convertToParamMap({page:'2',status:'ACCEPTED'}));
  const fixture=TestBed.createComponent(AdminClaimsPage);
  fixture.detectChanges();
  const navigate=spyOn(TestBed.inject(Router),'navigate').and.resolveTo(true);
  const input=fixture.nativeElement.querySelector('#claim-order-number') as HTMLInputElement;
  input.value=' FS-20260911-ZSEIGQ ';
  input.dispatchEvent(new Event('input',{bubbles:true}));
  const submit=new Event('submit',{bubbles:true,cancelable:true});
  fixture.nativeElement.querySelector('form.order-filter').dispatchEvent(submit);
  expect(submit.defaultPrevented).toBeTrue();
  expect(navigate).toHaveBeenCalledWith([],{relativeTo:jasmine.anything(),queryParams:{page:null,status:'ACCEPTED',order_number:'FS-20260911-ZSEIGQ'}});
  params.next(convertToParamMap({status:'ACCEPTED',order_number:'FS-20260911-ZSEIGQ'}));
  expect(api.list).toHaveBeenCalledWith({page:1,limit:40,status:'ACCEPTED',orderNumber:'FS-20260911-ZSEIGQ'});
});
it('submits a cleared order number without the order_number query parameter',()=>{
  api.list.and.returnValue(of(page()));
  params.next(convertToParamMap({status:'OPEN',order_number:'FS-20260911-ZSEIGQ'}));
  const fixture=TestBed.createComponent(AdminClaimsPage);
  fixture.detectChanges();
  const navigate=spyOn(TestBed.inject(Router),'navigate').and.resolveTo(true);
  const input=fixture.nativeElement.querySelector('#claim-order-number') as HTMLInputElement;
  input.value='';
  input.dispatchEvent(new Event('input',{bubbles:true}));
  const submit=new Event('submit',{bubbles:true,cancelable:true});
  fixture.nativeElement.querySelector('form.order-filter').dispatchEvent(submit);
  expect(submit.defaultPrevented).toBeTrue();
  expect(navigate).toHaveBeenCalledWith([],{relativeTo:jasmine.anything(),queryParams:{page:null,status:'OPEN',order_number:null}});
  params.next(convertToParamMap({status:'OPEN'}));
  expect(api.list).toHaveBeenCalledWith({page:1,limit:40,status:'OPEN',orderNumber:null});
});
it('blocks an invalid order number submitted through the form',()=>{
  api.list.and.returnValue(of(page()));
  const fixture=TestBed.createComponent(AdminClaimsPage);
  fixture.detectChanges();
  const navigate=spyOn(TestBed.inject(Router),'navigate').and.resolveTo(true);
  const input=fixture.nativeElement.querySelector('#claim-order-number') as HTMLInputElement;
  input.value='FS-20260911-short';
  input.dispatchEvent(new Event('input',{bubbles:true}));
  const submit=new Event('submit',{bubbles:true,cancelable:true});
  fixture.nativeElement.querySelector('form.order-filter').dispatchEvent(submit);
  fixture.detectChanges();
  expect(submit.defaultPrevented).toBeTrue();
  expect(navigate).not.toHaveBeenCalled();
  expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain('numéro de commande valide');
  expect(api.list).toHaveBeenCalledTimes(1);
});
it('formats claimed quantities from historical OrderItem units',()=>{
  api.list.and.returnValue(of(page('8',[
    entry('1.000','PIECE','1'),entry('5.000','PIECE','2'),
    entry('1.000','BOUTEILLE','3'),entry('2.000','BOUTEILLE','4'),
    entry('1.000','COLIS','5'),entry('5.000','COLIS','6'),
    entry('1.500','KG','7'),entry('0.250','KG','8'),
  ])));
  const fixture=TestBed.createComponent(AdminClaimsPage);fixture.detectChanges();
  const quantities=Array.from(fixture.nativeElement.querySelectorAll('.quantity-cell'),(cell:Element)=>cell.textContent?.trim());
  expect(quantities).toEqual(['1 PIECE','5 PIECES','1 BOUTEILLE','2 BOUTEILLES','1 COLIS','5 COLIS','1.5 KG','0.250 KG']);
});
});
function page(total='1',items:ClaimsPage['items']=[entry()]):ClaimsPage{return{items,page:1,limit:40,total}}
function entry(claimedQuantity='1.250',productUnit='KG',id='10'){return{claim:{id,order_id:'20',order_item_id:'30',reason:'QUALITY_PROBLEM' as const,description:null,status:'OPEN' as const,claimed_quantity:claimedQuantity,created_by_admin_user_id:'9',resolved_by_admin_user_id:null,decision_comment:null,createdAt:new Date('2026-09-15T10:00:00Z'),updatedAt:new Date('2026-09-15T10:00:00Z'),resolvedAt:null},order:{number:'FS-1',customerUserId:'1',companyId:null,createdByUserId:'1',customerNumber:null,customerName:'Client',customerEmail:null,customerPhone:null},item:{productReference:'REF',productName:'Pommes',productUnit,orderedQuantity:'5.000'}}}
