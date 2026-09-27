import { ParamMap, Params } from '@angular/router';

import { AdminOrdersPeriod, isCivilDate, periodRange } from './admin-orders-date';

export type AdminOrdersView = 'all' | 'pending';
export type AdminOrdersCustomerType = 'INDIVIDUAL' | 'COMPANY' | null;

/** Représentation canonique des filtres et du curseur portés par la query string. */
export interface AdminOrdersState {
  readonly view: AdminOrdersView;
  readonly q: string;
  readonly customerType: AdminOrdersCustomerType;
  readonly period: AdminOrdersPeriod;
  readonly createdFrom: string;
  readonly createdTo: string;
  readonly cursor: string | null;
}

export const DEFAULT_ADMIN_ORDERS_STATE: AdminOrdersState = {
  view: 'all', q: '', customerType: null, period: '30d',
  createdFrom: '', createdTo: '', cursor: null,
};

const URL_KEYS = ['view', 'q', 'customer_type', 'period', 'created_from', 'created_to', 'cursor'] as const;
const PERIODS: readonly AdminOrdersPeriod[] = ['today', '7d', '30d', 'year', 'custom', 'all'];

// Les valeurs inconnues ou non canoniques retombent sur un état sûr avant tout appel API.
export function readAdminOrdersState(params: ParamMap): AdminOrdersState {
  const view = params.get('view') === 'pending' ? 'pending' : 'all';
  const qCandidate = (params.get('q') ?? '').trim();
  const qLength = Array.from(qCandidate).length;
  const q = qLength >= 2 && qLength <= 100 && !/[\u0000-\u001f\u007f]/u.test(qCandidate)
    ? qCandidate : '';
  const rawType = params.get('customer_type');
  const customerType = rawType === 'INDIVIDUAL' || rawType === 'COMPANY' ? rawType : null;
  const rawPeriod = params.get('period');
  const period = PERIODS.find((candidate) => candidate === rawPeriod) ?? '30d';
  const createdFrom = period === 'custom' && isCivilDate(params.get('created_from') ?? '')
    ? params.get('created_from')! : '';
  const createdTo = period === 'custom' && isCivilDate(params.get('created_to') ?? '')
    ? params.get('created_to')! : '';
  const rawCursor = params.get('cursor');
  const cursor = rawCursor !== null && rawCursor.length > 0 && rawCursor.length <= 512 ? rawCursor : null;
  return { view, q, customerType, period, createdFrom, createdTo, cursor };
}

export function adminOrdersQueryParams(state: AdminOrdersState): Params {
  const query: Params = {};
  if (state.view === 'pending') query['view'] = 'pending';
  if (state.q !== '') query['q'] = state.q;
  if (state.customerType !== null) query['customer_type'] = state.customerType;
  if (state.period !== '30d') query['period'] = state.period;
  if (state.period === 'custom') {
    if (state.createdFrom !== '') query['created_from'] = state.createdFrom;
    if (state.createdTo !== '') query['created_to'] = state.createdTo;
  }
  if (state.cursor !== null) query['cursor'] = state.cursor;
  return query;
}

export function isCanonicalAdminOrdersUrl(params: ParamMap, state: AdminOrdersState): boolean {
  const canonical = adminOrdersQueryParams(state);
  return params.keys.length === Object.keys(canonical).length &&
    params.keys.every((key) => URL_KEYS.some((allowed) => allowed === key) &&
      params.getAll(key).length === 1 && params.get(key) === canonical[key]);
}

export function customPeriodError(state: AdminOrdersState): string | null {
  if (state.view === 'pending' || state.period !== 'custom') return null;
  if (state.createdFrom === '' || state.createdTo === '') return 'Indiquez les deux dates de création.';
  if (state.createdFrom > state.createdTo) return 'La date « Du » doit précéder la date « Au ».';
  return null;
}

// La vue PENDING ignore volontairement la période ; les autres vues envoient des dates civiles.
export function effectiveAdminOrdersDates(
  state: AdminOrdersState, today: string,
): { readonly createdFrom?: string; readonly createdTo?: string } {
  if (state.view === 'pending' || state.period === 'all') return {};
  if (state.period === 'custom') {
    return { createdFrom: state.createdFrom, createdTo: state.createdTo };
  }
  const range = periodRange(state.period, today)!;
  return { createdFrom: range.from, createdTo: range.to };
}
