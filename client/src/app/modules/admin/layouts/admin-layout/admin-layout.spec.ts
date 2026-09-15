import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { of, Subject } from 'rxjs';
import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { AdminLayout } from './admin-layout';

describe('AdminLayout', () => {
  let auth: jasmine.SpyObj<AuthSessionCoordinator>;
  beforeEach(async () => {
    auth = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']);
    await TestBed.configureTestingModule({
      imports: [AdminLayout],
      providers: [
        provideRouter([{ path: 'admin/products', component: AdminLayout }]),
        { provide: AuthSessionCoordinator, useValue: auth },
      ],
    }).compileComponents();
  });
  it('shows only real navigation entries', () => {
    const fixture = TestBed.createComponent(AdminLayout);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Tableau de bord');
    expect(fixture.nativeElement.textContent).toContain('Commandes');
    expect(fixture.nativeElement.textContent).toContain('Réclamations');
    expect(fixture.nativeElement.textContent).toContain('Produits');
    expect(fixture.nativeElement.textContent).toContain('Catégories');
    expect(fixture.nativeElement.textContent).toContain('Stock');
    expect(fixture.nativeElement.textContent).toContain('Promotions');
    expect(fixture.nativeElement.textContent).toContain('Utilisateurs');
    expect(fixture.nativeElement.textContent).toContain('Sociétés');
    expect(fixture.nativeElement.textContent).toContain('Horaires du Shop Company');
    expect(fixture.nativeElement.textContent).toContain('Jours de livraison');
    expect(fixture.nativeElement.textContent).toContain('Exceptions de livraison');
    expect(fixture.nativeElement.textContent).toContain("Exceptions d'ouverture");
    expect(fixture.nativeElement.querySelector('a[href="/admin/stock"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/claims"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/products?customer_type=INDIVIDUAL"]')).not.toBeNull();
    expect(
      fixture.nativeElement.querySelector('a[href="/admin/catalog/categories?customer_type=INDIVIDUAL"]'),
    ).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/users"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/companies"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/settings/company-shop-schedule"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/settings/delivery-days"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/settings/delivery-exceptions"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/settings/company-shop-date-exceptions"]')).not.toBeNull();
  });
  it('preserves the Company audience across catalogue navigation links', async () => {
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/admin/products?customer_type=COMPANY');
    const fixture = TestBed.createComponent(AdminLayout);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('a[href="/admin/products?customer_type=COMPANY"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/catalog/categories?customer_type=COMPANY"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/promotions?customer_type=COMPANY"]')).not.toBeNull();
  });
  it('logs out once and navigates after success', async () => {
    auth.logout.and.returnValue(of(undefined));
    const navigate = spyOn(TestBed.inject(Router), 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(AdminLayout);
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('button') as HTMLButtonElement).click();
    await fixture.whenStable();
    expect(auth.logout).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledOnceWith('/login');
  });
  it('blocks repeated logout and reports a public failure', () => {
    const pending = new Subject<void>();
    auth.logout.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminLayout);
    fixture.detectChanges();
    fixture.componentInstance.logout();
    fixture.componentInstance.logout();
    expect(auth.logout).toHaveBeenCalledTimes(1);
    pending.error(new Error('SENSITIVE'));
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Impossible de vous déconnecter. Réessayez.',
    );
    expect(fixture.nativeElement.textContent).not.toContain('SENSITIVE');
  });
});
