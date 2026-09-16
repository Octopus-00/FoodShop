import http from 'k6/http';
import { check, fail, sleep } from 'k6';
import { SharedArray } from 'k6/data';

export const baseURL = (__ENV.BASE_URL || 'https://foodshop.perf.test').replace(/\/$/, '');
const sessionPath = __ENV.PERF_SESSION_FILE || '../runtime/sessions.json';
export const fixture = JSON.parse(open(sessionPath));
export const dataset = JSON.parse(open(__ENV.PERF_DATASET_FILE || '../runtime/dataset.json'));
export const sessions = new SharedArray('synthetic sessions', () => fixture.sessions);
const sessionsByKind = {
  individual: sessions.filter((entry) => entry.kind === 'individual'),
  company: sessions.filter((entry) => entry.kind === 'company'),
  employee: sessions.filter((entry) => entry.kind === 'employee'),
};

export function guardedOptions(thresholds = {}) {
  const vus = Number(__ENV.VUS || 1);
  const duration = __ENV.DURATION || '5s';
  const seconds = duration.endsWith('s') ? Number(duration.slice(0, -1)) : 999999;
  if ((vus > 10 || seconds > 30) && __ENV.PERF_ALLOW_HEAVY !== 'YES') {
    fail('set PERF_ALLOW_HEAVY=YES explicitly beyond the C1 smoke envelope');
  }
  return {
    vus,
    duration,
    insecureSkipTLSVerify: __ENV.INSECURE_SKIP_TLS_VERIFY === 'true',
    thresholds: { http_req_failed: ['rate<0.01'], checks: ['rate>0.99'], ...thresholds },
    summaryTrendStats: ['avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
  };
}

export function identityForVU(kind, vu) {
  const candidates = sessionsByKind[kind];
  if (!candidates) fail(`unknown synthetic identity kind: ${kind}`);
  if (!Number.isInteger(vu) || vu < 1) fail(`invalid VU number: ${vu}`);
  if (vu > candidates.length) {
    fail(`requested VU ${vu} exceeds ${candidates.length} ${kind} identities`);
  }
  const entry = candidates[vu - 1];
  if (!entry || entry.kind !== kind) fail(`invalid ${kind} session fixture`);
  return entry;
}

export function identity(kind) {
  return identityForVU(kind, __VU);
}

export function authParams(session, mutation = false) {
  const headers = { Cookie: `foodshop_session=${session.session}; foodshop_csrf=${session.csrf}` };
  if (mutation) {
    headers['Content-Type'] = 'application/json';
    headers['X-CSRF-Token'] = session.csrf;
  }
  return { headers, tags: { synthetic_identity: session.kind } };
}

export function expect(response, status, label) {
  check(response, { [`${label}: ${status}`]: (value) => value.status === status });
}

export function think() {
  sleep(Number(__ENV.THINK_TIME_SECONDS || 1));
}

export { http };
