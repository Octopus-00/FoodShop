import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { AdminSellerSettingsApiService } from '../../data-access/admin-seller-settings-api.service';
import { SellerSettings } from '../../data-access/admin-seller-settings-api.models';
import { AdminSellerSettingsPage } from './admin-seller-settings';

describe('AdminSellerSettingsPage', () => {
  let fixture: ComponentFixture<AdminSellerSettingsPage>;
  let api: jasmine.SpyObj<AdminSellerSettingsApiService>;

  beforeEach(() => {
    api = jasmine.createSpyObj('AdminSellerSettingsApiService', ['get', 'update', 'uploadLogo', 'deleteLogo', 'logoURL']);
    api.get.and.returnValue(of(settings()));
    api.logoURL.and.callFake((value) => value.logoUrl);
    TestBed.configureTestingModule({ imports: [AdminSellerSettingsPage], providers: [{ provide: AdminSellerSettingsApiService, useValue: api }] });
    fixture = TestBed.createComponent(AdminSellerSettingsPage);
    fixture.detectChanges();
  });

  it('loads exact initial values including nullable identifiers and fallback', () => {
    expect(fixture.componentInstance.form.getRawValue()).toEqual({ legalName: 'FOODSHOP SARL', address: 'Place de l’ancien-port 4', postalCode: '1800', locality: 'Vevey', country: 'Suisse', uid: '', vatNumber: '', email: 'info@foodshop.ch', phone: '021 345 67 89' });
    expect(fixture.nativeElement.textContent).toContain('Aucun logo personnalisé');
    expect(fixture.nativeElement.querySelector('h1').textContent).toBe('Identité du vendeur');
  });

  it('saves once and maps empty optional values to null', () => {
    const pending = new Subject<SellerSettings>();
    api.update.and.returnValue(pending);
    fixture.componentInstance.submit();
    fixture.componentInstance.submit();
    expect(api.update).toHaveBeenCalledOnceWith(jasmine.objectContaining({ uid: null, vat_number: null, expected_updated_at: '2026-09-07T10:00:00Z' }));
    pending.next(settings()); pending.complete(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Paramètres enregistrés.');
  });

  it('reports stale, reloads the server version and preserves the unsaved draft without resubmitting', () => {
    typeText('#seller-legal-name', 'Ma saisie locale');
    api.get.and.returnValue(of({ ...settings(), legalName: 'Valeur serveur', updatedAt: '2026-09-08T11:00:00Z' }));
    api.update.and.returnValue(throwError(() => ({ error: { error: { code: 'stale_seller_settings' } } })));
    fixture.componentInstance.submit(); fixture.detectChanges();
    expect(api.get).toHaveBeenCalledTimes(2);
    expect(api.update).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.form.controls.legalName.value).toBe('Ma saisie locale');
    expect(fixture.componentInstance.settings()?.updatedAt).toBe('2026-09-08T11:00:00Z');
    expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).toContain('Vérifiez vos saisies');
  });

  it('shows an initial GET error and retries without a phantom form', () => {
    fixture.destroy();
    api.get.and.returnValue(throwError(() => new Error('offline')));
    fixture = TestBed.createComponent(AdminSellerSettingsPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('form')).toBeNull();
    expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).toContain('Impossible de charger');
    api.get.and.returnValue(of(settings()));
    (fixture.nativeElement.querySelector('.error-state button') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(api.get).toHaveBeenCalledTimes(3);
    expect(fixture.nativeElement.querySelector('form')).not.toBeNull();
  });

  it('ignores an obsolete GET and preserves an edit made while a current GET was pending', () => {
    const obsolete = new Subject<SellerSettings>();
    const current = new Subject<SellerSettings>();
    api.get.and.returnValues(obsolete, current);
    fixture.componentInstance.load();
    fixture.componentInstance.load();
    typeText('#seller-legal-name', 'Saisie pendant le chargement');
    obsolete.next({ ...settings(), legalName: 'Ancienne réponse' });
    expect(fixture.componentInstance.settings()?.legalName).toBe('FOODSHOP SARL');
    current.next({ ...settings(), legalName: 'Réponse courante', updatedAt: '2026-09-08T11:00:00Z' });
    fixture.detectChanges();
    expect(fixture.componentInstance.form.controls.legalName.value).toBe('Saisie pendant le chargement');
    expect(fixture.componentInstance.settings()?.updatedAt).toBe('2026-09-08T11:00:00Z');
  });

  it('rejects a client-side unsupported logo', () => {
    const input = fixture.nativeElement.querySelector('#seller-logo') as HTMLInputElement;
    Object.defineProperty(input, 'files', { value: { item: () => new File(['x'], 'x.svg', { type: 'image/svg+xml' }) } });
    input.dispatchEvent(new Event('change')); fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).toContain('Format d’image non pris en charge.');
    expect(api.uploadLogo).not.toHaveBeenCalled();
  });

  it('uploads or replaces a logo once and reports success', () => {
    const pending = new Subject<SellerSettings>();
    api.uploadLogo.and.returnValue(pending);
    const file = new File(['png'], 'logo.png', { type: 'image/png' });
    fixture.componentInstance.selectedLogo.set(file);
    fixture.componentInstance.uploadLogo(); fixture.componentInstance.uploadLogo();
    expect(api.uploadLogo).toHaveBeenCalledOnceWith(file);
    pending.next({ ...settings(), hasLogo: true, logoUrl: '/admin/settings/seller/logo' }); pending.complete(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Logo mis à jour.');
    expect(fixture.componentInstance.selectedLogo()).toBeNull();
  });

  it('keeps dirty text and the new version after a logo upload', () => {
    typeText('#seller-legal-name', 'Ma saisie locale');
    api.uploadLogo.and.returnValue(of({ ...settings(), legalName: 'Valeur serveur', hasLogo: true, logoUrl: '/admin/settings/seller/logo', updatedAt: '2026-09-08T11:00:00Z' }));
    fixture.componentInstance.selectedLogo.set(new File(['png'], 'logo.png', { type: 'image/png' }));
    fixture.componentInstance.uploadLogo(); fixture.detectChanges();
    expect(fixture.componentInstance.form.controls.legalName.value).toBe('Ma saisie locale');
    expect(fixture.componentInstance.settings()?.updatedAt).toBe('2026-09-08T11:00:00Z');
    expect(fixture.componentInstance.settings()?.hasLogo).toBeTrue();
  });

  it('deletes a logo once, reloads settings and reports success', () => {
    fixture.componentInstance.settings.set({ ...settings(), hasLogo: true, logoUrl: '/admin/settings/seller/logo' });
    const pending = new Subject<void>(); api.deleteLogo.and.returnValue(pending);
    fixture.componentInstance.deleteLogo(); fixture.componentInstance.deleteLogo();
    expect(api.deleteLogo).toHaveBeenCalledTimes(1);
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(api.get).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Logo supprimé.');
  });

  it('keeps dirty text and the new version after a logo deletion', () => {
    fixture.componentInstance.settings.set({ ...settings(), hasLogo: true, logoUrl: '/admin/settings/seller/logo' });
    typeText('#seller-legal-name', 'Ma saisie locale');
    api.deleteLogo.and.returnValue(of(void 0));
    api.get.and.returnValue(of({ ...settings(), legalName: 'Valeur serveur', updatedAt: '2026-09-08T11:00:00Z' }));
    fixture.componentInstance.deleteLogo(); fixture.detectChanges();
    expect(fixture.componentInstance.form.controls.legalName.value).toBe('Ma saisie locale');
    expect(fixture.componentInstance.settings()?.updatedAt).toBe('2026-09-08T11:00:00Z');
    expect(fixture.componentInstance.settings()?.hasLogo).toBeFalse();
  });

  it('reports an oversized server upload and rejects invalid settings', () => {
    api.uploadLogo.and.returnValue(throwError(() => ({ status: 413 })));
    fixture.componentInstance.selectedLogo.set(new File(['png'], 'logo.png', { type: 'image/png' }));
    fixture.componentInstance.uploadLogo();
    fixture.componentInstance.form.controls.email.setValue('bad');
    fixture.componentInstance.submit(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Image trop volumineuse.');
    expect(api.update).not.toHaveBeenCalled();
  });

  it('shows associated required and email errors and focuses the first invalid field', async () => {
    typeText('#seller-legal-name', '');
    typeText('#seller-email', 'invalid');
    fixture.componentInstance.submit(); fixture.detectChanges();
    await Promise.resolve();
    const name = fixture.nativeElement.querySelector('#seller-legal-name') as HTMLInputElement;
    const email = fixture.nativeElement.querySelector('#seller-email') as HTMLInputElement;
    expect(name.getAttribute('aria-describedby')).toBe('seller-legal-name-error');
    expect(email.getAttribute('aria-describedby')).toBe('seller-email-error');
    expect(fixture.nativeElement.querySelector('#seller-legal-name-error').textContent).toContain('Indiquez');
    expect(fixture.nativeElement.querySelector('#seller-email-error').textContent).toContain('adresse email valide');
    expect(document.activeElement).toBe(name);
    expect(api.update).not.toHaveBeenCalled();
  });

  it('keeps the logo file input inside a dedicated responsive section', () => {
    const logo = fixture.nativeElement.querySelector('.logo-content') as HTMLElement;
    expect(logo.querySelector('#seller-logo')).not.toBeNull();
    expect(logo.querySelector('label[for="seller-logo"]')).not.toBeNull();
  });

  function typeText(selector: string, value: string): void {
    const input = fixture.nativeElement.querySelector(selector) as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
  }
});

function settings(): SellerSettings {
  return { legalName: 'FOODSHOP SARL', address: 'Place de l’ancien-port 4', postalCode: '1800', locality: 'Vevey', country: 'Suisse', uid: null, vatNumber: null, email: 'info@foodshop.ch', phone: '021 345 67 89', hasLogo: false, logoUrl: null, updatedAt: '2026-09-07T10:00:00Z' };
}
