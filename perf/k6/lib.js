import http from 'k6/http';
import { check, fail, sleep } from 'k6';
import { SharedArray } from 'k6/data';

export const baseURL = (__ENV.BASE_URL || 'https://foodshop.perf.test').replace(/\/$/, '');
const sessionPath = __ENV.PERF_SESSION_FILE || '../runtime/sessions.json';
export const fixture = JSON.parse(open(sessionPath));
export const dataset = JSON.parse(open(__ENV.PERF_DATASET_FILE || '../runtime/dataset.json'));
export const sessions = new SharedArray('synthetic sessions', () => fixture.sessions);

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

export function identity(kind) {
  const ranges = { individual: [0, 700], company: [700, 200], employee: [900, 100] };
  const range = ranges[kind];
  if (!range) fail(`unknown synthetic identity kind: ${kind}`);
  const entry = sessions[range[0] + ((__VU - 1) % range[1])];
  if (!entry || entry.kind !== kind) fail(`invalid ${kind} session fixture`);
  return entry;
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
