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
    expect(fixture.nativeElement.querySelectorAll('#admin-navigation nav a').length).toBe(14);
    expect([...fixture.nativeElement.querySelectorAll('.group-label')].map((label: Element) => label.textContent))
      .toEqual(['Principal', 'Catalogue', 'Clients', 'Paramètres']);
  });
  it('opens and closes the mobile navigation with an accessible control', () => {
    const fixture = TestBed.createComponent(AdminLayout);
    fixture.detectChanges();
    const button = fixture.nativeElement.querySelector('.menu-toggle') as HTMLButtonElement;
    const panel = fixture.nativeElement.querySelector('#admin-navigation') as HTMLElement;
    button.style.display = 'block';

    expect(button.getAttribute('aria-controls')).toBe('admin-navigation');
    expect(button.getAttribute('aria-expanded')).toBe('false');
    button.click();
    fixture.detectChanges();
    expect(button.getAttribute('aria-expanded')).toBe('true');
    expect(panel.classList.contains('is-open')).toBeTrue();

    panel.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect(panel.classList.contains('is-open')).toBeFalse();
    expect(document.activeElement).toBe(button);
  });
  it('marks the active route and closes the mobile navigation when following a link', async () => {
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/admin/products?customer_type=INDIVIDUAL');
    const fixture = TestBed.createComponent(AdminLayout);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const products = fixture.nativeElement.querySelector('a[href="/admin/products?customer_type=INDIVIDUAL"]') as HTMLAnchorElement;
    expect(products.getAttribute('aria-current')).toBe('page');
    fixture.componentInstance.menuOpen.set(true);
    products.click();
    fixture.detectChanges();
    expect(fixture.componentInstance.menuOpen()).toBeFalse();
    expect(router.url).toContain('/admin/products');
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
    (fixture.nativeElement.querySelector('.sidebar-footer button') as HTMLButtonElement).click();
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
