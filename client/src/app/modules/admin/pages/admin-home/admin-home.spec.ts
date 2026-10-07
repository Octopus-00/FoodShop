import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminDashboardApiService } from '../../data-access/admin-dashboard-api.service';
import { AdminDashboard } from '../../data-access/admin-dashboard-api.models';
import { AdminHomePage } from './admin-home';

describe('AdminHomePage', () => {
  let api: jasmine.SpyObj<AdminDashboardApiService>;
  beforeEach(async () => {
    api = jasmine.createSpyObj<AdminDashboardApiService>('AdminDashboardApiService', ['get']);
    await TestBed.configureTestingModule({ imports: [AdminHomePage], providers: [provideRouter([]), { provide: AdminDashboardApiService, useValue: api }] }).compileComponents();
  });
  it('shows loading then every real dashboard block and links', () => {
    const pending = new Subject<AdminDashboard>(); api.get.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminHomePage); fixture.detectChanges(); expect(fixture.nativeElement.textContent).toContain('Chargement');
    pending.next(dashboard()); pending.complete(); fixture.detectChanges(); const text=fixture.nativeElement.textContent;
    for (const value of ['Tableau de bord','Commandes à traiter','2','Produits actifs','10','Stock critique','Promotions actives','Utilisateurs actifs','FS-TEST','Client Test','À traiter','Stock absent']) expect(text).toContain(value);
    expect(text).toContain("Vue d'ensemble de l'activité FoodShop.");
    expect(fixture.nativeElement.querySelectorAll('.metric').length).toBe(5);
    expect(fixture.nativeElement.querySelectorAll('.dashboard-grid > section').length).toBe(3);
    expect(fixture.nativeElement.querySelector('table th[scope="col"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('td[data-label="Client"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('.actions')).toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/orders/42"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/orders?view=pending"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/stock?critical=true"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/users?active=true"]')).not.toBeNull();
  });
  it('renders truthful zero empty states', () => { const value=dashboard();api.get.and.returnValue(of({...value,summary:{pendingOrders:'0',activeProducts:'0',criticalStockProducts:'0',activePromotions:'0',activeUsers:'0'},recentOrders:[],criticalStock:[]}));const fixture=TestBed.createComponent(AdminHomePage);fixture.detectChanges();expect(fixture.nativeElement.textContent).toContain('Aucune commande.');expect(fixture.nativeElement.textContent).toContain('Aucun produit en stock critique.'); });
  it('formats critical stock quantities and unit plurals without changing absent stock', () => {
    const value = dashboard();
    api.get.and.returnValue(of({ ...value, criticalStock: [
      { id:'1',reference:'PIECE',name:'Pièces',unit:'PIECE',quantity:'0.000',minimumStock:'10.000' },
      { id:'2',reference:'BOTTLE',name:'Bouteilles',unit:'BOUTEILLE',quantity:'1.000',minimumStock:'2.000' },
      { id:'3',reference:'BOX',name:'Colis',unit:'COLIS',quantity:'1.000',minimumStock:'5.000' },
      { id:'4',reference:'KG',name:'Poids',unit:'KG',quantity:'0.250',minimumStock:'1.500' },
      { id:'5',reference:'NONE',name:'Absent',unit:'PIECE',quantity:null,minimumStock:'1.000' },
    ] }));
    const fixture = TestBed.createComponent(AdminHomePage); fixture.detectChanges();
    const text = fixture.nativeElement.textContent.replace(/\s+/g, ' ');
    for (const expected of ['0 PIECE / seuil 10 PIECES', '1 BOUTEILLE / seuil 2 BOUTEILLES', '1 COLIS / seuil 5 COLIS', '0.250 KG / seuil 1.5 KG', 'Stock absent / seuil 1 PIECE']) expect(text).toContain(expected);
  });
  it('shows a controlled error and retries', () => { api.get.and.returnValues(throwError(()=>new HttpErrorResponse({status:500})),of(dashboard()));const fixture=TestBed.createComponent(AdminHomePage);fixture.detectChanges();expect(fixture.nativeElement.textContent).toContain('Impossible de charger le tableau de bord.');fixture.componentInstance.retry();fixture.detectChanges();expect(fixture.nativeElement.textContent).toContain('FS-TEST');expect(api.get).toHaveBeenCalledTimes(2); });
});

function dashboard(): AdminDashboard { return { summary:{pendingOrders:'2',activeProducts:'10',criticalStockProducts:'1',activePromotions:'3',activeUsers:'4'},recentOrders:[{id:'42',orderNumber:'FS-TEST',customerDisplayName:'Client Test',customerType:'INDIVIDUAL',totalTtcCents:'8100',status:'PENDING',createdAt:new Date('2026-09-07T12:00:00Z')}],ordersByStatus:[{status:'PENDING',count:'2'},{status:'VALIDATED',count:'1'},{status:'PREPARATION',count:'0'},{status:'DELIVERY',count:'0'},{status:'DELIVERED',count:'0'},{status:'CANCELLED',count:'0'}],criticalStock:[{id:'9',reference:'REF',name:'Produit',unit:'KG',quantity:null,minimumStock:'1.000'}] }; }
