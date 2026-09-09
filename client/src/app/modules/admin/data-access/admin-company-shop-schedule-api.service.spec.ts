import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminCompanyShopScheduleApiService } from './admin-company-shop-schedule-api.service';
import { mapCompanyShopSchedule } from './admin-company-shop-schedule.models';

describe('AdminCompanyShopScheduleApiService', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] }));
  it('gets and maps seven days while preserving opaque version and 24:00', () => {
    let value = ''; TestBed.inject(AdminCompanyShopScheduleApiService).getCompanyShopSchedule().subscribe((schedule) => value = schedule.version + '|' + schedule.days[6].ranges[0].end);
    const request = TestBed.inject(HttpTestingController).expectOne('/admin/settings/company-shop-schedule'); expect(request.request.method).toBe('GET'); request.flush(wire()); expect(value).toBe('opaque-version|24:00');
  });
  it('puts the complete week and exact version', () => {
    const service = TestBed.inject(AdminCompanyShopScheduleApiService); const days = mapCompanyShopSchedule(wire()).days;
    service.updateCompanyShopSchedule({ expected_version: 'opaque-version', days: days.map((day) => ({ day_of_week: day.dayOfWeek, ranges: day.ranges })) }).subscribe();
    const request = TestBed.inject(HttpTestingController).expectOne('/admin/settings/company-shop-schedule'); expect(request.request.method).toBe('PUT'); expect(request.request.body.expected_version).toBe('opaque-version'); expect(request.request.body.days.length).toBe(7); request.flush(wire());
  });
  it('rejects unknown keys and noncanonical times', () => {
    expect(() => mapCompanyShopSchedule({ ...wire(), extra: true })).toThrow(); const invalid = wire(); invalid.days[6].ranges[0].end = '23:59:59'; expect(() => mapCompanyShopSchedule(invalid)).toThrow();
  });
});

function wire() { return { timezone: 'Europe/Zurich', version: 'opaque-version', days: [1,2,3,4,5,6,7].map((day) => ({ day_of_week: day, ranges: day === 7 ? [{ start: '18:30', end: '24:00' }] : [] })) }; }
