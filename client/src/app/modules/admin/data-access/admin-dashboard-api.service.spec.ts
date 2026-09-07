import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminDashboardApiService } from './admin-dashboard-api.service';
import { AdminDashboard } from './admin-dashboard-api.models';

describe('AdminDashboardApiService', () => {
  let service: AdminDashboardApiService; let http: HttpTestingController;
  beforeEach(() => { TestBed.configureTestingModule({ providers:[provideHttpClient(),provideHttpClientTesting()] }); service=TestBed.inject(AdminDashboardApiService);http=TestBed.inject(HttpTestingController); });
  afterEach(() => http.verify());
  it('uses the exact relative GET and preserves BIGINT strings', () => { let result: AdminDashboard | undefined;service.get().subscribe((value)=>result=value);const request=http.expectOne('/admin/dashboard');expect(request.request.method).toBe('GET');request.flush(dto());expect(result!.summary.pendingOrders).toBe('9007199254740993');expect(result!.recentOrders[0].id).toBe('9223372036854775807'); });
  it('rejects malformed counts', () => { let failure:unknown;service.get().subscribe({error:(error:unknown)=>failure=error});const value=dto();http.expectOne('/admin/dashboard').flush({...value,summary:{...value.summary,pending_orders:'01'}});expect(failure).toBeInstanceOf(Error); });
});

function dto(){return {summary:{pending_orders:'9007199254740993',active_products:'2',critical_stock_products:'1',active_promotions:'0',active_users:'3'},recent_orders:[{id:'9223372036854775807',order_number:'FS-20260907-ABC123',customer_display_name:'Client',customer_type:'INDIVIDUAL' as const,total_ttc_cents:'8100',status:'PENDING' as const,created_at:'2026-09-07T12:00:00Z'}],orders_by_status:[{status:'PENDING' as const,count:'1'},{status:'VALIDATED' as const,count:'0'},{status:'PREPARATION' as const,count:'0'},{status:'DELIVERY' as const,count:'0'},{status:'DELIVERED' as const,count:'0'},{status:'CANCELLED' as const,count:'0'}],critical_stock:[{id:'9',reference:'REF',name:'Produit',unit:'KG',quantity:null,minimum_stock:'1.000'}]};}
