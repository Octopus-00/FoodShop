import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { AdminDeliveryExceptionsApiService } from '../../data-access/admin-delivery-exceptions-api.service';
import { DeliveryException } from '../../data-access/admin-delivery-exceptions.models';
import { AdminDeliveryExceptionsPage } from './admin-delivery-exceptions';

// Controlled mutation Subjects expose pending guards, focus restoration and expected-timestamp conflicts deterministically.
describe('AdminDeliveryExceptionsPage', () => {
  let api: jasmine.SpyObj<AdminDeliveryExceptionsApiService>;

  beforeEach(() => {
    api = jasmine.createSpyObj('AdminDeliveryExceptionsApiService', [
      'listDeliveryExceptions', 'createDeliveryException', 'updateDeliveryException', 'deleteDeliveryException',
    ]);
    api.listDeliveryExceptions.and.returnValue(of({ items: [] }));
    TestBed.configureTestingModule({
      imports: [AdminDeliveryExceptionsPage],
      providers: [{ provide: AdminDeliveryExceptionsApiService, useValue: api }],
    });
  });

  it('loads the real empty state and explains the Company weekly fallback', () => {
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    expect(api.listDeliveryExceptions).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelector('h1')?.textContent).toBe('Exceptions de livraison Entreprises');
    expect(fixture.nativeElement.textContent).toContain('Aucune exception de livraison configurée.');
    expect(fixture.nativeElement.textContent).toContain('semaine type');
    expect(fixture.nativeElement.querySelector('a[href="/admin/settings/delivery-days"]')).not.toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain("n'affectent pas encore Checkout");
  });

  it('distinguishes available, unavailable, past dates and long reasons in cards', () => {
    const longReason = 'Motif '.repeat(70);
    api.listDeliveryExceptions.and.returnValue(of({ items: [
      { ...item(false), exceptionDate: '2020-01-02', reason: longReason },
      { ...item(true), id: '9007199254740994', exceptionDate: '2026-12-23', reason: null },
    ] }));
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('article').length).toBe(2);
    expect(fixture.nativeElement.querySelector('table')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Livraison exceptionnellement indisponible');
    expect(fixture.nativeElement.textContent).toContain('Livraison exceptionnellement disponible');
    expect(fixture.nativeElement.textContent).toContain(longReason);
    expect(fixture.nativeElement.querySelectorAll('article button').length).toBe(4);
  });

  it('creates once with the unchanged payload and restores trigger focus', async () => {
    const pending = new Subject<DeliveryException>();
    api.createDeliveryException.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('header button') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.date.set('2026-12-22');
    fixture.componentInstance.reason.set('  motif  ');
    fixture.componentInstance.save();
    fixture.componentInstance.save();
    expect(api.createDeliveryException).toHaveBeenCalledOnceWith({
      exception_date: '2026-12-22', available: false, reason: 'motif',
    });
    pending.next(item(false));
    pending.complete();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Exception de livraison ajoutée.');
    expect(document.activeElement).toBe(trigger);
  });

  it('updates once with the opaque version', () => {
    const pending = new Subject<DeliveryException>();
    api.updateDeliveryException.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    fixture.componentInstance.openEdit(item(false));
    fixture.componentInstance.available.set(true);
    fixture.componentInstance.save();
    fixture.componentInstance.save();
    expect(api.updateDeliveryException).toHaveBeenCalledOnceWith('9007199254740993', jasmine.objectContaining({
      expected_updated_at: 'opaque-version', available: true,
    }));
    pending.next({ ...item(false), available: true, updatedAt: 'next-opaque' });
    pending.complete();
  });

  it('deletes once with the version, reports success and moves focus to the create action', async () => {
    const pending = new Subject<void>();
    api.deleteDeliveryException.and.returnValue(pending);
    api.listDeliveryExceptions.and.returnValue(of({ items: [item(false)] }));
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    expect((fixture.componentInstance as any).createButton?.nativeElement).toBe(fixture.nativeElement.querySelector('header button'));
    (fixture.nativeElement.querySelector('article .actions button:last-child') as HTMLButtonElement).click();
    fixture.detectChanges();
    fixture.componentInstance.remove();
    fixture.componentInstance.remove();
    expect(api.deleteDeliveryException).toHaveBeenCalledOnceWith('9007199254740993', 'opaque-version');
    pending.next();
    pending.complete();
    fixture.detectChanges();
    await fixture.whenStable();
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(fixture.nativeElement.textContent).toContain('Exception de livraison supprimée.');
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('header button'));
  });

  it('shows the duplicate-date error without a second request', () => {
    api.createDeliveryException.and.returnValue(throwError(() => ({
      error: { error: { code: 'delivery_exception_date_exists' } },
    })));
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    fixture.componentInstance.openCreate();
    fixture.componentInstance.date.set('2026-12-22');
    fixture.componentInstance.save();
    expect(fixture.componentInstance.validation()).toContain('existe déjà');
    expect(api.createDeliveryException).toHaveBeenCalledTimes(1);
  });

  it('refreshes an edited version after 409 while preserving the draft without replay', () => {
    const latest = { ...item(false), updatedAt: 'next-version', reason: 'Autre Admin' };
    const refreshed = new Subject<{ items: DeliveryException[] }>();
    api.listDeliveryExceptions.and.returnValues(of({ items: [item(false)] }), refreshed);
    api.updateDeliveryException.and.returnValue(throwError(() => ({
      error: { error: { code: 'stale_delivery_exception' } },
    })));
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    fixture.componentInstance.openEdit(item(false));
    fixture.componentInstance.date.set('2026-12-24');
    fixture.componentInstance.available.set(true);
    fixture.componentInstance.reason.set('Mon brouillon');
    fixture.componentInstance.save();
    expect(api.updateDeliveryException).toHaveBeenCalledTimes(1);
    refreshed.next({ items: [latest] });
    refreshed.complete();
    fixture.detectChanges();
    expect(fixture.componentInstance.mode()).toBe('edit');
    expect(fixture.componentInstance.selected()?.updatedAt).toBe('next-version');
    expect(fixture.componentInstance.date()).toBe('2026-12-24');
    expect(fixture.componentInstance.available()).toBeTrue();
    expect(fixture.componentInstance.reason()).toBe('Mon brouillon');
    expect(fixture.nativeElement.textContent).toContain('Votre saisie est conservée');
    expect(api.updateDeliveryException).toHaveBeenCalledTimes(1);
  });

  it('keeps delete stale handling without replay', () => {
    api.deleteDeliveryException.and.returnValue(throwError(() => ({
      error: { error: { code: 'stale_delivery_exception' } },
    })));
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    fixture.componentInstance.openDelete(item(false));
    fixture.componentInstance.remove();
    expect(api.listDeliveryExceptions).toHaveBeenCalledTimes(2);
    expect(api.deleteDeliveryException).toHaveBeenCalledTimes(1);
  });

  it('keeps input after technical failure and validates Unicode reason length', () => {
    api.createDeliveryException.and.returnValue(throwError(() => new Error('PRIVATE')));
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    fixture.componentInstance.openCreate();
    fixture.componentInstance.date.set('2026-12-22');
    fixture.componentInstance.reason.set('é'.repeat(501));
    fixture.componentInstance.save();
    expect(api.createDeliveryException).not.toHaveBeenCalled();
    fixture.componentInstance.reason.set('saisie');
    fixture.componentInstance.save();
    fixture.detectChanges();
    expect(fixture.componentInstance.reason()).toBe('saisie');
    expect(fixture.componentInstance.mode()).toBe('create');
    expect(fixture.nativeElement.querySelector('[role="dialog"]')?.textContent).not.toContain('PRIVATE');
  });

  it('shows initial GET failure and retry without calling the empty list an absence of data', () => {
    api.listDeliveryExceptions.and.returnValues(
      throwError(() => new Error('PRIVATE')), of({ items: [] }),
    );
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger');
    expect(fixture.nativeElement.textContent).not.toContain('Aucune exception de livraison configurée');
    fixture.nativeElement.querySelector('.empty button').click();
    fixture.detectChanges();
    expect(api.listDeliveryExceptions).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Aucune exception de livraison configurée');
  });

  it('ignores an older GET response after a newer load or a successful mutation', () => {
    const older = new Subject<{ items: DeliveryException[] }>();
    api.listDeliveryExceptions.and.returnValues(older, of({ items: [item(false)] }));
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    fixture.componentInstance.load();
    older.next({ items: [] });
    older.complete();
    expect(fixture.componentInstance.items().length).toBe(1);
  });

  it('provides dialog descriptions, initial date focus, Escape and focus restoration', async () => {
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('header button') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(dialog.getAttribute('aria-describedby')).toBe('form-description');
    expect(document.activeElement).toBe(dialog.querySelector('input[type="date"]'));
    expect(dialog.querySelector('textarea[maxlength]')).toBeNull();
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('initially focuses safe cancel in the deletion dialog and restores the trigger', async () => {
    api.listDeliveryExceptions.and.returnValue(of({ items: [item(false)] }));
    const fixture = TestBed.createComponent(AdminDeliveryExceptionsPage);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('article .actions button:last-child') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog.getAttribute('aria-describedby')).toBe('delete-description');
    expect(document.activeElement).toBe(dialog.querySelector('button'));
    (dialog.querySelector('button') as HTMLButtonElement).click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(document.activeElement).toBe(trigger);
    expect(api.deleteDeliveryException).not.toHaveBeenCalled();
  });
});

function item(available: boolean): DeliveryException {
  return {
    id: '9007199254740993', exceptionDate: '2026-12-22', available, reason: null,
    createdAt: '2026-09-09T10:00:00Z', updatedAt: 'opaque-version',
  };
}
