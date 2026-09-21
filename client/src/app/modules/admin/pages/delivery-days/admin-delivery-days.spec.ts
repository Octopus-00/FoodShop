import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';

import { AdminDeliveryDaysApiService } from '../../data-access/admin-delivery-days-api.service';
import { DeliveryDaysConfiguration } from '../../data-access/admin-delivery-days.models';
import { AdminDeliveryDaysPage } from './admin-delivery-days';

describe('AdminDeliveryDaysPage', () => {
  let fixture: ComponentFixture<AdminDeliveryDaysPage>;
  let api: jasmine.SpyObj<AdminDeliveryDaysApiService>;

  beforeEach(() => {
    api = jasmine.createSpyObj('AdminDeliveryDaysApiService', [
      'getDeliveryDays',
      'updateDeliveryDays',
    ]);
    api.getDeliveryDays.and.returnValue(of(configuration()));
    TestBed.configureTestingModule({
      imports: [AdminDeliveryDaysPage],
      providers: [{ provide: AdminDeliveryDaysApiService, useValue: api }],
    });
    fixture = TestBed.createComponent(AdminDeliveryDaysPage);
    fixture.detectChanges();
  });

  it('loads seven ordered days with Tuesday and Thursday active', () => {
    const checkboxes = fixture.nativeElement.querySelectorAll(
      'input[type="checkbox"]',
    ) as NodeListOf<HTMLInputElement>;
    expect(checkboxes.length).toBe(7);
    expect(checkboxes[1].checked).toBeTrue();
    expect(checkboxes[3].checked).toBeTrue();
    expect(Array.from(checkboxes).filter((input) => input.checked).length).toBe(2);
    expect(fixture.nativeElement.textContent).toContain('Dimanche');
    expect(fixture.nativeElement.querySelector('h1')?.textContent).toBe('Jours de livraison Entreprises');
    expect(fixture.nativeElement.querySelector('fieldset legend')?.textContent).toBe('Semaine type');
    expect(fixture.nativeElement.querySelectorAll('.day-status').length).toBe(7);
    expect(fixture.nativeElement.textContent).toContain('Pas de livraison');
    expect(fixture.nativeElement.textContent).toContain('Livraison');
    expect(fixture.nativeElement.querySelector('a[href="/admin/settings/delivery-exceptions"]')).not.toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('10:00');
  });

  it('shows an accessible loading state', () => {
    fixture.destroy();
    api.getDeliveryDays.and.returnValue(new Subject<DeliveryDaysConfiguration>());
    fixture = TestBed.createComponent(AdminDeliveryDaysPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).toContain(
      'Chargement',
    );
    expect(fixture.nativeElement.querySelector('fieldset')).toBeNull();
  });

  it('rejects zero active days and focuses the first checkbox', () => {
    for (let index = 0; index < 7; index++) setDay(fixture, index, false);
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(api.updateDeliveryDays).not.toHaveBeenCalled();
    expect(fixture.nativeElement.textContent).toContain('au moins un jour');
    const fieldset = fixture.nativeElement.querySelector('fieldset') as HTMLFieldSetElement;
    expect(fieldset.getAttribute('aria-invalid')).toBe('true');
    expect(fieldset.getAttribute('aria-describedby')).toBe('delivery-days-validation');
    expect(fixture.nativeElement.querySelectorAll('input[aria-invalid="true"]').length).toBe(0);
    expect(document.activeElement).toBe(
      fixture.nativeElement.querySelector('input[type="checkbox"]'),
    );
  });

  it('accepts one and seven active days and submits the complete week once', () => {
    for (let index = 0; index < 7; index++) setDay(fixture, index, index === 0);
    const pending = new Subject<DeliveryDaysConfiguration>();
    api.updateDeliveryDays.and.returnValue(pending);
    fixture.componentInstance.submit();
    fixture.componentInstance.submit();
    expect(api.updateDeliveryDays).toHaveBeenCalledTimes(1);
    expect(api.updateDeliveryDays.calls.mostRecent().args[0].days.length).toBe(7);
    expect(api.updateDeliveryDays.calls.mostRecent().args[0].expected_version).toBe('opaque-v1');
    pending.next({ ...configuration(true), version: 'opaque-v2' });
    pending.complete();
    fixture.detectChanges();
    expect(fixture.componentInstance.configuration()?.version).toBe('opaque-v2');
    expect(fixture.componentInstance.dirty()).toBeFalse();
    expect(fixture.nativeElement.textContent).toContain('Jours de livraison enregistrés.');
  });

  it('reloads authoritative data after stale without replay', () => {
    api.updateDeliveryDays.and.returnValue(
      throwError(() => ({ error: { error: { code: 'stale_delivery_days' } } })),
    );
    api.getDeliveryDays.and.returnValue(of({ ...configuration(), version: 'server-v2' }));
    setDay(fixture, 0, true);
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(api.getDeliveryDays).toHaveBeenCalledTimes(2);
    expect(api.updateDeliveryDays).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.configuration()?.version).toBe('server-v2');
    expect(fixture.componentInstance.days()[0].active).toBeTrue();
    expect(fixture.componentInstance.dirty()).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('Votre sélection est conservée');
  });

  it('keeps all seven local selections after a stale response and does not resubmit automatically', () => {
    const refreshed = new Subject<DeliveryDaysConfiguration>();
    api.updateDeliveryDays.and.returnValue(
      throwError(() => ({ error: { error: { code: 'stale_delivery_days' } } })),
    );
    api.getDeliveryDays.and.returnValue(refreshed);
    setDay(fixture, 0, true);
    setDay(fixture, 1, false);
    setDay(fixture, 6, true);
    const draft = fixture.componentInstance.days().map((day) => ({ ...day }));
    fixture.componentInstance.submit();
    expect(fixture.componentInstance.reloadNeeded()).toBeTrue();
    expect(api.updateDeliveryDays).toHaveBeenCalledTimes(1);
    refreshed.next({ ...configuration(true), version: 'server-v3' });
    refreshed.complete();
    fixture.detectChanges();
    expect(fixture.componentInstance.configuration()?.version).toBe('server-v3');
    expect(fixture.componentInstance.days()).toEqual(draft);
    expect(api.updateDeliveryDays).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.reloadNeeded()).toBeFalse();
    expect(fixture.nativeElement.textContent).toContain('vérifiez-la avant de l’enregistrer à nouveau');
  });

  it('does not overwrite local edits with a late GET response', () => {
    const pending = new Subject<DeliveryDaysConfiguration>();
    api.getDeliveryDays.and.returnValue(pending);
    fixture.componentInstance.load();
    setDay(fixture, 0, true);
    pending.next({ ...configuration(true), version: 'server-v4' });
    pending.complete();
    expect(fixture.componentInstance.configuration()?.version).toBe('server-v4');
    expect(fixture.componentInstance.days()[0].active).toBeTrue();
    expect(fixture.componentInstance.days()[1].active).toBeTrue();
    expect(fixture.componentInstance.days()[2].active).toBeFalse();
    expect(fixture.componentInstance.dirty()).toBeTrue();
  });

  it('ignores an older GET response after a newer load finishes', () => {
    const older = new Subject<DeliveryDaysConfiguration>();
    const newer = new Subject<DeliveryDaysConfiguration>();
    api.getDeliveryDays.and.returnValues(older, newer);
    fixture.componentInstance.load();
    fixture.componentInstance.load();
    newer.next({ ...configuration(), version: 'newer-version' });
    newer.complete();
    older.next({ ...configuration(true), version: 'older-version' });
    older.complete();
    expect(fixture.componentInstance.configuration()?.version).toBe('newer-version');
    expect(fixture.componentInstance.days()[0].active).toBeFalse();
  });

  it('keeps dirty state after a technical error', () => {
    api.updateDeliveryDays.and.returnValue(throwError(() => new Error('sensitive')));
    setDay(fixture, 0, true);
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(fixture.componentInstance.dirty()).toBeTrue();
    expect(fixture.componentInstance.days()[0].active).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain("Impossible d'enregistrer");
    expect(fixture.nativeElement.textContent).not.toContain('sensitive');
  });

  it('offers a manual retry after loading failure', () => {
    fixture.destroy();
    api.getDeliveryDays.and.returnValue(throwError(() => new Error('failure')));
    fixture = TestBed.createComponent(AdminDeliveryDaysPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger');
    expect(fixture.nativeElement.textContent).toContain('Réessayer');
  });
});

function configuration(allActive = false): DeliveryDaysConfiguration {
  return {
    version: 'opaque-v1',
    days: [1, 2, 3, 4, 5, 6, 7].map((day) => ({
      dayOfWeek: day as 1 | 2 | 3 | 4 | 5 | 6 | 7,
      active: allActive || day === 2 || day === 4,
    })),
  };
}

function setDay(fixture: ComponentFixture<AdminDeliveryDaysPage>, index: number, active: boolean) {
  const checkbox = fixture.nativeElement.querySelectorAll('input')[index] as HTMLInputElement;
  checkbox.checked = active;
  checkbox.dispatchEvent(new Event('change'));
  fixture.detectChanges();
}
