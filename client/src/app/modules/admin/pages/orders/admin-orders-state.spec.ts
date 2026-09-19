import { convertToParamMap } from '@angular/router';
import {
  adminOrdersQueryParams, customPeriodError, effectiveAdminOrdersDates,
  isCanonicalAdminOrdersUrl, readAdminOrdersState,
} from './admin-orders-state';

describe('Admin Orders URL state', () => {
  it('uses a short default URL and a 30-day Zurich range', () => {
    const params = convertToParamMap({});
    const state = readAdminOrdersState(params);
    expect(isCanonicalAdminOrdersUrl(params, state)).toBeTrue();
    expect(adminOrdersQueryParams(state)).toEqual({});
    expect(effectiveAdminOrdersDates(state, '2026-09-19')).toEqual({
      createdFrom: '2026-08-21', createdTo: '2026-09-19',
    });
  });

  it('preserves the All period but omits dates for Pending', () => {
    const state = readAdminOrdersState(convertToParamMap({
      view: 'pending', period: 'custom', created_from: '2026-01-01', created_to: '2026-02-01',
      customer_type: 'COMPANY',
    }));
    expect(adminOrdersQueryParams(state)).toEqual({
      view: 'pending', customer_type: 'COMPANY', period: 'custom',
      created_from: '2026-01-01', created_to: '2026-02-01',
    });
    expect(effectiveAdminOrdersDates(state, '2026-09-19')).toEqual({});
  });

  it('normalizes invalid and duplicate URL parameters', () => {
    const params = convertToParamMap({
      view: 'unknown', customer_type: 'EMPLOYEE', period: 'wrong', q: ' x ',
      cursor: '', extra: 'ignored',
    });
    const state = readAdminOrdersState(params);
    expect(adminOrdersQueryParams(state)).toEqual({});
    expect(isCanonicalAdminOrdersUrl(params, state)).toBeFalse();
    const duplicates = convertToParamMap({ q: ['AB', 'CD'] });
    expect(isCanonicalAdminOrdersUrl(duplicates, readAdminOrdersState(duplicates))).toBeFalse();
  });

  it('blocks incomplete, reversed and invalid custom ranges', () => {
    const incomplete = readAdminOrdersState(convertToParamMap({ period: 'custom', created_from: '2026-09-19' }));
    expect(customPeriodError(incomplete)).toContain('deux dates');
    const reversed = readAdminOrdersState(convertToParamMap({
      period: 'custom', created_from: '2026-09-20', created_to: '2026-09-19',
    }));
    expect(customPeriodError(reversed)).toContain('précéder');
    const invalid = readAdminOrdersState(convertToParamMap({
      period: 'custom', created_from: '2026-02-30', created_to: '2026-03-01',
    }));
    expect(invalid.createdFrom).toBe('');
    expect(customPeriodError(invalid)).not.toBeNull();
  });
});
