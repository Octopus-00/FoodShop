import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { AdminCompanyShopScheduleApiService } from '../../data-access/admin-company-shop-schedule-api.service';
import { CompanyShopSchedule } from '../../data-access/admin-company-shop-schedule.models';
import { AdminCompanyShopSchedulePage } from './admin-company-shop-schedule';

// Cross-field schedule validation and pending mutation Subjects exercise the form and optimistic update as one transaction-like workflow.
describe('AdminCompanyShopSchedulePage', () => {
  let fixture: ComponentFixture<AdminCompanyShopSchedulePage>;
  let api: jasmine.SpyObj<AdminCompanyShopScheduleApiService>;

  function mount(): void {
    fixture = TestBed.createComponent(AdminCompanyShopSchedulePage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
  }

  beforeEach(() => {
    api = jasmine.createSpyObj('AdminCompanyShopScheduleApiService', ['getCompanyShopSchedule', 'updateCompanyShopSchedule']);
    api.getCompanyShopSchedule.and.returnValue(of(schedule()));
    TestBed.configureTestingModule({
      imports: [AdminCompanyShopSchedulePage],
      providers: [{ provide: AdminCompanyShopScheduleApiService, useValue: api }],
    });
    mount();
  });
  afterEach(() => fixture.nativeElement.remove());

  it('loads timezone, seven ordered days and a closed weekend', () => {
    expect(fixture.componentInstance.days().length).toBe(7);
    expect(fixture.nativeElement.textContent).toContain('Europe/Zurich');
    expect(fixture.nativeElement.textContent).toContain('Dimanche');
    expect(fixture.nativeElement.textContent).toContain('Fermé');
    expect(fixture.nativeElement.querySelectorAll('fieldset').length).toBe(7);
    expect(fixture.nativeElement.textContent).toContain("Horaires d'accès au Shop Entreprises");
    expect(fixture.nativeElement.textContent).toContain('Les Employees autorisés ne sont pas soumis');
  });

  it('adds, edits and removes a range without Date conversion', () => {
    fixture.componentInstance.addRange(5);
    fixture.componentInstance.setStart(5, 0, { target: { value: '09:30' } } as unknown as Event);
    fixture.componentInstance.setMidnight(5, 0);
    expect(fixture.componentInstance.days()[5].ranges[0]).toEqual({ start: '09:30', end: '24:00' });
    fixture.componentInstance.removeRange(5, 0);
    expect(fixture.componentInstance.days()[5].ranges).toEqual([]);
  });

  it('rejects start 24:00, overlap and adjacency locally', () => {
    fixture.componentInstance.addRange(5);
    fixture.componentInstance.setStart(5, 0, { target: { value: '24:00' } } as unknown as Event);
    fixture.componentInstance.submit();
    expect(api.updateCompanyShopSchedule).not.toHaveBeenCalled();
    expect(fixture.componentInstance.validation()).toContain('24:00');
    fixture.componentInstance.days.set(scheduleWithMonday([{ start: '12:00', end: '15:00' }, { start: '15:00', end: '18:00' }]).days);
    fixture.componentInstance.submit();
    expect(fixture.componentInstance.validation()).toContain('adjacentes');
    fixture.componentInstance.days.set(scheduleWithMonday([{ start: '12:00', end: '16:00' }, { start: '15:00', end: '18:00' }]).days);
    fixture.componentInstance.submit();
    expect(fixture.componentInstance.validation()).toContain('chevaucher');
  });

  it('marks only an invalid time and focuses that input on submit', async () => {
    fixture.componentInstance.setStart(0, 0, { target: { value: '99:99' } } as unknown as Event);
    fixture.detectChanges();
    let invalid = fixture.nativeElement.querySelectorAll('input[aria-invalid="true"]') as NodeListOf<HTMLInputElement>;
    expect(invalid.length).toBe(1);
    expect(invalid[0].getAttribute('aria-describedby')).toBe('start-error-0-0');
    expect(fixture.nativeElement.querySelector('#start-error-0-0')?.textContent).toContain('HH:mm');
    fixture.componentInstance.submit();
    fixture.detectChanges();
    await fixture.whenStable();
    invalid = fixture.nativeElement.querySelectorAll('input[aria-invalid="true"]');
    expect(document.activeElement).toBe(invalid[0]);
    expect(api.updateCompanyShopSchedule).not.toHaveBeenCalled();
  });

  it('identifies the affected day and range for adjacency and overlap', () => {
    fixture.componentInstance.days.set(scheduleWithMonday([{ start: '08:00', end: '10:00' }, { start: '10:00', end: '12:00' }]).days);
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(fixture.componentInstance.dayError(0)).toContain('adjacentes');
    expect(fixture.nativeElement.querySelectorAll('input[aria-invalid="true"]').length).toBe(1);
    fixture.componentInstance.days.set(scheduleWithMonday([{ start: '08:00', end: '11:00' }, { start: '10:00', end: '12:00' }]).days);
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(fixture.componentInstance.dayError(0)).toContain('chevauchantes');
    expect(fixture.nativeElement.querySelectorAll('input[aria-invalid="true"]').length).toBe(1);
  });

  it('submits the whole week once and adopts exact returned version', () => {
    const pending = new Subject<CompanyShopSchedule>();
    api.updateCompanyShopSchedule.and.returnValue(pending);
    fixture.componentInstance.submit();
    fixture.componentInstance.submit();
    expect(api.updateCompanyShopSchedule).toHaveBeenCalledTimes(1);
    expect(api.updateCompanyShopSchedule.calls.mostRecent().args[0].days.length).toBe(7);
    expect(api.updateCompanyShopSchedule.calls.mostRecent().args[0].expected_version).toBe('opaque-v1');
    pending.next({ ...schedule(), version: 'opaque-v2' });
    pending.complete();
    fixture.detectChanges();
    expect(fixture.componentInstance.schedule()?.version).toBe('opaque-v2');
    expect(fixture.nativeElement.textContent).toContain('Horaires enregistrés.');
  });

  it('keeps edits after a technical error', () => {
    api.updateCompanyShopSchedule.and.returnValue(throwError(() => new Error('internal detail')));
    fixture.componentInstance.setStart(0, 0, { target: { value: '07:00' } } as unknown as Event);
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(fixture.componentInstance.days()[0].ranges[0].start).toBe('07:00');
    expect(fixture.componentInstance.dirty()).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain("Impossible d'enregistrer les horaires.");
    expect(fixture.nativeElement.textContent).not.toContain('internal detail');
  });

  it('shows initial GET errors and retries without a phantom week', () => {
    fixture.nativeElement.remove();
    fixture.destroy();
    api.getCompanyShopSchedule.and.returnValues(throwError(() => new Error('GET failed')), of(schedule()));
    mount();
    expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain('Impossible de charger');
    expect(fixture.nativeElement.querySelector('fieldset')).toBeNull();
    const retry = Array.from(fixture.nativeElement.querySelectorAll('button') as NodeListOf<HTMLButtonElement>)
      .find((button) => button.textContent?.includes('Réessayer'));
    expect(retry).toBeDefined();
    retry?.click();
    fixture.detectChanges();
    expect(api.getCompanyShopSchedule).toHaveBeenCalledTimes(3);
    expect(fixture.nativeElement.querySelectorAll('fieldset').length).toBe(7);
  });

  it('does not replace a draft with a late GET response', () => {
    const pending = new Subject<CompanyShopSchedule>();
    api.getCompanyShopSchedule.and.returnValue(pending);
    fixture.componentInstance.load();
    fixture.componentInstance.setStart(0, 0, { target: { value: '07:00' } } as unknown as Event);
    pending.next({ ...schedule(), version: 'server-v2' });
    pending.complete();
    expect(fixture.componentInstance.days()[0].ranges[0].start).toBe('07:00');
    expect(fixture.componentInstance.schedule()?.version).toBe('server-v2');
    expect(fixture.componentInstance.dirty()).toBeTrue();
  });

  it('preserves the complete draft and server version after stale without replay', () => {
    const refreshed = new Subject<CompanyShopSchedule>();
    api.updateCompanyShopSchedule.and.returnValue(throwError(() => ({ error: { error: { code: 'stale_shop_schedule' } } })));
    api.getCompanyShopSchedule.and.returnValue(refreshed);
    fixture.componentInstance.addRange(5);
    fixture.componentInstance.setStart(5, 0, { target: { value: '09:30' } } as unknown as Event);
    fixture.componentInstance.removeRange(0, 0);
    const draft = fixture.componentInstance.days();
    fixture.componentInstance.submit();
    expect(api.updateCompanyShopSchedule).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.reloadNeeded()).toBeTrue();
    refreshed.next({ ...schedule(), version: 'server-v2' });
    refreshed.complete();
    fixture.detectChanges();
    expect(api.getCompanyShopSchedule).toHaveBeenCalledTimes(2);
    expect(api.updateCompanyShopSchedule).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.schedule()?.version).toBe('server-v2');
    expect(fixture.componentInstance.days()).toEqual(draft);
    expect(fixture.componentInstance.dirty()).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('Votre saisie est conservée');
  });

  it('requires an accessible confirmation before saving a closed week', () => {
    fixture.componentInstance.days.set(emptyDays());
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(api.updateCompanyShopSchedule).not.toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    expect(fixture.nativeElement.textContent).toContain('ne pourront plus accéder au Shop');
    expect(fixture.nativeElement.textContent).not.toContain('sera activée dans');
  });

  it('closes the confirmation with Escape and restores the save focus', async () => {
    fixture.componentInstance.days.set(emptyDays());
    fixture.detectChanges();
    const save = fixture.nativeElement.querySelector('.save-button') as HTMLButtonElement;
    save.focus();
    save.click();
    fixture.detectChanges();
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.componentInstance.confirmClosed()).toBeFalse();
    expect(document.activeElement).toBe(save);
  });

  it('confirms closed week and sends seven empty days', () => {
    api.updateCompanyShopSchedule.and.returnValue(of({ ...schedule(), days: emptyDays(), version: 'closed-v2' }));
    fixture.componentInstance.days.set(emptyDays());
    fixture.componentInstance.submit();
    fixture.detectChanges();
    fixture.componentInstance.confirmClosedWeek();
    expect(api.updateCompanyShopSchedule.calls.mostRecent().args[0].days.every((day) => day.ranges.length === 0)).toBeTrue();
  });
});

function emptyDays() {
  return [1, 2, 3, 4, 5, 6, 7].map((day) => ({ dayOfWeek: day as 1 | 2 | 3 | 4 | 5 | 6 | 7, ranges: [] }));
}
function schedule(): CompanyShopSchedule {
  return {
    timezone: 'Europe/Zurich',
    version: 'opaque-v1',
    days: [1, 2, 3, 4, 5, 6, 7].map((day) => ({
      dayOfWeek: day as 1 | 2 | 3 | 4 | 5 | 6 | 7,
      ranges: day <= 5 ? [{ start: '08:00', end: day === 5 ? '16:00' : '17:00' }] : [],
    })),
  };
}
function scheduleWithMonday(ranges: { start: string; end: string }[]): CompanyShopSchedule {
  const value = schedule();
  value.days[0].ranges = ranges;
  return value;
}
