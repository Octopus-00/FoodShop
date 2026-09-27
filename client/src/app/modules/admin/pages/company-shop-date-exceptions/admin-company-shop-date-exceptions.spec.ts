import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { AdminCompanyShopDateExceptionsApiService } from '../../data-access/admin-company-shop-date-exceptions-api.service';
import { CompanyShopDateException } from '../../data-access/admin-company-shop-date-exceptions.models';
import { AdminCompanyShopDateExceptionsPage } from './admin-company-shop-date-exceptions';

// Controlled CRUD Subjects keep dialogs pending and expose optimistic-version handling without real timing or network traffic.
describe('AdminCompanyShopDateExceptionsPage', () => {
  let fixture: ComponentFixture<AdminCompanyShopDateExceptionsPage>;
  let api: jasmine.SpyObj<AdminCompanyShopDateExceptionsApiService>;

  beforeEach(() => {
    api = jasmine.createSpyObj('AdminCompanyShopDateExceptionsApiService', [
      'listCompanyShopDateExceptions', 'createCompanyShopDateException',
      'updateCompanyShopDateException', 'deleteCompanyShopDateException',
    ]);
    api.listCompanyShopDateExceptions.and.returnValue(of({ items: [] }));
    TestBed.configureTestingModule({
      imports: [AdminCompanyShopDateExceptionsPage],
      providers: [{ provide: AdminCompanyShopDateExceptionsApiService, useValue: api }],
    });
    fixture = TestBed.createComponent(AdminCompanyShopDateExceptionsPage);
    fixture.detectChanges();
  });

  it('loads the real empty state with the weekly Shop fallback and correct Checkout scope', () => {
    expect(api.listCompanyShopDateExceptions).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelector('h1')?.textContent).toBe("Exceptions d'accès au Shop Entreprises");
    expect(fixture.nativeElement.textContent).toContain("Les horaires hebdomadaires du Shop Entreprises s'appliquent normalement");
    expect(fixture.nativeElement.textContent).toContain("nouveau Checkout");
    expect(fixture.nativeElement.textContent).toContain('Employees autorisés ne sont pas soumis');
    expect(fixture.nativeElement.querySelector('a[href="/admin/settings/company-shop-schedule"]')).not.toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain("n'affecte pas encore Checkout");
  });

  it('displays closed, single-range, multiple-range, past and long-reason fixtures', () => {
    const longReason = 'Motif '.repeat(70);
    api.listCompanyShopDateExceptions.and.returnValue(of({ items: [
      { ...item(), id: '1', exceptionDate: '2020-01-01', ranges: [], reason: longReason },
      { ...item(), id: '2', exceptionDate: '2026-12-24' },
      { ...item(), id: '3', exceptionDate: '2026-12-25', ranges: [{ start: '08:00', end: '11:00' }, { start: '13:00', end: '17:00' }] },
    ] }));
    fixture.componentInstance.load();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('article').length).toBe(3);
    expect(fixture.nativeElement.querySelector('table')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Fermé toute la journée');
    expect(fixture.nativeElement.textContent).toContain('Ouvert exceptionnellement');
    expect(fixture.nativeElement.textContent).toContain('08:00–11:00');
    expect(fixture.nativeElement.textContent).toContain('13:00–17:00');
    expect(fixture.nativeElement.textContent).toContain(longReason);
    expect(fixture.nativeElement.querySelectorAll('article button').length).toBe(6);
  });

  it('creates a closed day once with an empty ranges array and restores focus', async () => {
    const pending = new Subject<CompanyShopDateException>();
    api.createCompanyShopDateException.and.returnValue(pending);
    const trigger = fixture.nativeElement.querySelector('header button') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.date.set('2026-12-25');
    fixture.componentInstance.save();
    fixture.componentInstance.save();
    expect(api.createCompanyShopDateException).toHaveBeenCalledOnceWith({
      exception_date: '2026-12-25', reason: null, ranges: [],
    });
    pending.next({ ...item(), exceptionDate: '2026-12-25', ranges: [] });
    pending.complete();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain("Exception d'accès ajoutée.");
    expect(document.activeElement).toBe(trigger);
  });

  it('edits with the authoritative version and sorted ranges', () => {
    api.listCompanyShopDateExceptions.and.returnValue(of({ items: [item()] }));
    fixture.componentInstance.load();
    fixture.componentInstance.openEdit(item());
    fixture.componentInstance.ranges.set([{ start: '18:30', end: '24:00' }, { start: '08:00', end: '11:30' }]);
    api.updateCompanyShopDateException.and.returnValue(of({
      ...item(), ranges: [{ start: '08:00', end: '11:30' }, { start: '18:30', end: '24:00' }],
    }));
    fixture.componentInstance.save();
    const input = api.updateCompanyShopDateException.calls.mostRecent().args[1];
    expect(input.expected_updated_at).toBe(item().updatedAt);
    expect(input.ranges[0].start).toBe('08:00');
  });

  it('keeps the local edit draft after 409, updates the server version and does not replay PUT', () => {
    const refreshed = new Subject<{ items: CompanyShopDateException[] }>();
    const latest = { ...item(), updatedAt: '2026-09-10T08:01:00Z', reason: 'Autre Admin' };
    api.listCompanyShopDateExceptions.and.returnValue(refreshed);
    api.updateCompanyShopDateException.and.returnValue(throwError(() => ({
      error: { error: { code: 'stale_company_shop_exception' } },
    })));
    fixture.componentInstance.openEdit(item());
    fixture.componentInstance.date.set('2026-12-26');
    fixture.componentInstance.reason.set('Mon brouillon');
    fixture.componentInstance.ranges.set([{ start: '09:00', end: '12:00' }]);
    fixture.componentInstance.save();
    expect(api.updateCompanyShopDateException).toHaveBeenCalledTimes(1);
    refreshed.next({ items: [latest] });
    refreshed.complete();
    fixture.detectChanges();
    expect(fixture.componentInstance.mode()).toBe('edit');
    expect(fixture.componentInstance.selected()?.updatedAt).toBe(latest.updatedAt);
    expect(fixture.componentInstance.date()).toBe('2026-12-26');
    expect(fixture.componentInstance.reason()).toBe('Mon brouillon');
    expect(fixture.componentInstance.ranges()).toEqual([{ start: '09:00', end: '12:00' }]);
    expect(fixture.nativeElement.textContent).toContain('Votre brouillon est conservé');
    expect(api.updateCompanyShopDateException).toHaveBeenCalledTimes(1);
  });

  it('deletes with optimistic version and focuses a surviving action', async () => {
    const pending = new Subject<void>();
    api.listCompanyShopDateExceptions.and.returnValue(of({ items: [item()] }));
    api.deleteCompanyShopDateException.and.returnValue(pending);
    fixture.componentInstance.load();
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('article .actions button:last-child') as HTMLButtonElement).click();
    fixture.detectChanges();
    fixture.componentInstance.remove();
    fixture.componentInstance.remove();
    expect(api.deleteCompanyShopDateException).toHaveBeenCalledOnceWith(item().id, item().updatedAt);
    pending.next();
    pending.complete();
    fixture.detectChanges();
    await fixture.whenStable();
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(fixture.nativeElement.textContent).toContain("Exception d'accès supprimée.");
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('header button'));
  });

  it('reloads a stale deletion without replay', () => {
    api.deleteCompanyShopDateException.and.returnValue(throwError(() => ({
      error: { error: { code: 'stale_company_shop_exception' } },
    })));
    fixture.componentInstance.openDelete(item());
    fixture.componentInstance.remove();
    expect(api.listCompanyShopDateExceptions).toHaveBeenCalledTimes(2);
    expect(api.deleteCompanyShopDateException).toHaveBeenCalledTimes(1);
  });

  it('rejects adjacent ranges before sending and focuses the first range', () => {
    fixture.componentInstance.openCreate();
    fixture.componentInstance.date.set('2026-12-25');
    fixture.componentInstance.ranges.set([
      { start: '10:00', end: '14:00' }, { start: '14:00', end: '18:00' },
    ]);
    fixture.detectChanges();
    fixture.componentInstance.save();
    expect(api.createCompanyShopDateException).not.toHaveBeenCalled();
    expect(fixture.componentInstance.validation()).toContain('se toucher');
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('.range input[type="time"]'));
  });

  it('focuses the reason when its Unicode limit is exceeded without a request', () => {
    fixture.componentInstance.openCreate();
    fixture.componentInstance.date.set('2026-12-25');
    fixture.componentInstance.reason.set('é'.repeat(501));
    fixture.detectChanges();
    fixture.componentInstance.save();
    expect(api.createCompanyShopDateException).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('textarea'));
    expect(fixture.nativeElement.querySelector('textarea[maxlength]')).toBeNull();
  });

  it('shows a duplicate-date error without a second request', () => {
    api.createCompanyShopDateException.and.returnValue(throwError(() => ({
      error: { error: { code: 'company_shop_exception_date_exists' } },
    })));
    fixture.componentInstance.openCreate();
    fixture.componentInstance.date.set('2026-12-25');
    fixture.componentInstance.save();
    expect(fixture.componentInstance.validation()).toContain('existe déjà');
    expect(api.createCompanyShopDateException).toHaveBeenCalledTimes(1);
  });

  it('keeps the draft after technical failure without exposing internals', () => {
    api.createCompanyShopDateException.and.returnValue(throwError(() => new Error('PRIVATE')));
    fixture.componentInstance.openCreate();
    fixture.componentInstance.date.set('2026-12-25');
    fixture.componentInstance.reason.set('Mon motif');
    fixture.componentInstance.save();
    fixture.detectChanges();
    expect(fixture.componentInstance.mode()).toBe('create');
    expect(fixture.componentInstance.reason()).toBe('Mon motif');
    expect(fixture.nativeElement.querySelector('[role="dialog"]')?.textContent).not.toContain('PRIVATE');
  });

  it('separates initial GET failure from the empty state and retries', () => {
    fixture.destroy();
    api.listCompanyShopDateExceptions.and.returnValues(
      throwError(() => new Error('PRIVATE')), of({ items: [] }),
    );
    api.listCompanyShopDateExceptions.calls.reset();
    fixture = TestBed.createComponent(AdminCompanyShopDateExceptionsPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger');
    expect(fixture.nativeElement.textContent).not.toContain("Aucune exception d'accès configurée");
    (fixture.nativeElement.querySelector('.empty button') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(api.listCompanyShopDateExceptions).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain("Aucune exception d'accès configurée");
  });

  it('does not confuse a failed reload after an empty result with a healthy empty state', () => {
    api.listCompanyShopDateExceptions.and.returnValue(throwError(() => new Error('PRIVATE')));
    fixture.componentInstance.load();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger');
    expect(fixture.nativeElement.textContent).not.toContain("Aucune exception d'accès configurée");
    expect(fixture.nativeElement.querySelector('.empty button')).not.toBeNull();
  });

  it('ignores an older GET after a newer reload', () => {
    const older = new Subject<{ items: CompanyShopDateException[] }>();
    api.listCompanyShopDateExceptions.and.returnValues(older, of({ items: [item()] }));
    fixture.componentInstance.load();
    fixture.componentInstance.load();
    older.next({ items: [] });
    older.complete();
    expect(fixture.componentInstance.items()).toEqual([item()]);
  });

  it('ignores an older GET after a successful mutation', () => {
    const older = new Subject<{ items: CompanyShopDateException[] }>();
    api.listCompanyShopDateExceptions.and.returnValue(older);
    api.createCompanyShopDateException.and.returnValue(of(item()));
    fixture.componentInstance.load();
    fixture.componentInstance.openCreate();
    fixture.componentInstance.date.set('2026-12-24');
    fixture.componentInstance.save();
    older.next({ items: [] });
    older.complete();
    expect(fixture.componentInstance.items()).toEqual([item()]);
  });

  it('provides dialog descriptions, initial date focus, Escape and focus restoration', async () => {
    const trigger = fixture.nativeElement.querySelector('header button') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(dialog.getAttribute('aria-describedby')).toBe('shop-exception-form-description');
    expect(document.activeElement).toBe(dialog.querySelector('input[type="date"]'));
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('starts deletion on safe Cancel and restores its trigger without deleting', async () => {
    api.listCompanyShopDateExceptions.and.returnValue(of({ items: [item()] }));
    fixture.componentInstance.load();
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('article .actions button:last-child') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog.getAttribute('aria-describedby')).toBe('delete-shop-exception-description');
    expect(document.activeElement).toBe(dialog.querySelector('button'));
    (dialog.querySelector('button') as HTMLButtonElement).click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(document.activeElement).toBe(trigger);
    expect(api.deleteCompanyShopDateException).not.toHaveBeenCalled();
  });

  it('supports a local 16-range editor and disables adding another', () => {
    fixture.componentInstance.openCreate();
    fixture.componentInstance.ranges.set(Array.from({ length: 16 }, (_, index) => ({
      start: `${String(index).padStart(2, '0')}:00`,
      end: `${String(index).padStart(2, '0')}:30`,
    })));
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.range').length).toBe(16);
    expect((fixture.nativeElement.querySelector('fieldset > button') as HTMLButtonElement).disabled).toBeTrue();
    expect(fixture.nativeElement.querySelectorAll('.range button').length).toBe(16);
  });
});

function item(): CompanyShopDateException {
  return {
    id: '9007199254740993', exceptionDate: '2026-12-24', reason: 'Fête',
    ranges: [{ start: '18:30', end: '24:00' }],
    createdAt: '2026-09-10T08:00:00Z', updatedAt: '2026-09-10T08:00:00.000001Z',
  };
}
