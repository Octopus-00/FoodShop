import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { AdminDeliveryDaysApiService } from './admin-delivery-days-api.service';
import { mapDeliveryDays } from './admin-delivery-days.models';

describe('AdminDeliveryDaysApiService', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] }),
  );

  it('gets seven canonical days while preserving the opaque version', () => {
    let version = '';
    TestBed.inject(AdminDeliveryDaysApiService)
      .getDeliveryDays()
      .subscribe((value) => (version = value.version));
    const request = TestBed.inject(HttpTestingController).expectOne('/admin/settings/delivery-days');
    expect(request.request.method).toBe('GET');
    request.flush(wire());
    expect(version).toBe('opaque-version');
  });

  it('puts the complete week and exact opaque version', () => {
    const service = TestBed.inject(AdminDeliveryDaysApiService);
    const days = mapDeliveryDays(wire()).days;
    service
      .updateDeliveryDays({
        expected_version: 'opaque-version',
        days: days.map((day) => ({ day_of_week: day.dayOfWeek, active: day.active })),
      })
      .subscribe();
    const request = TestBed.inject(HttpTestingController).expectOne('/admin/settings/delivery-days');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body.expected_version).toBe('opaque-version');
    expect(request.request.body.days.length).toBe(7);
    request.flush(wire());
  });

  it('rejects malformed, reordered, duplicate and additional wire data', () => {
    expect(() => mapDeliveryDays({ ...wire(), extra: true })).toThrow();
    expect(() => mapDeliveryDays({ ...wire(), version: { invalid: true } })).toThrow();
    expect(() => mapDeliveryDays({ ...wire(), days: wire().days.slice(0, 6) })).toThrow();
    const reordered = wire();
    [reordered.days[0], reordered.days[1]] = [reordered.days[1], reordered.days[0]];
    expect(() => mapDeliveryDays(reordered)).toThrow();
    const duplicate = wire();
    duplicate.days[6].day_of_week = 1;
    expect(() => mapDeliveryDays(duplicate)).toThrow();
    const wrong = wire();
    (wrong.days[0] as { active: unknown }).active = 'true';
    expect(() => mapDeliveryDays(wrong)).toThrow();
  });
});

function wire() {
  return {
    version: 'opaque-version',
    days: [1, 2, 3, 4, 5, 6, 7].map((day) => ({
      day_of_week: day,
      active: day === 2 || day === 4,
    })),
  };
}
