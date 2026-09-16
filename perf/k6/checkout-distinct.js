import { authParams, baseURL, dataset, expect, guardedOptions, http, identity, think } from './lib.js';

export const options = guardedOptions({ 'http_req_duration{operation:checkout}': ['p(95)<750', 'p(99)<2000'] });
const productIDs = __ENV.PERF_DISTINCT_PRODUCT_IDS
  ? __ENV.PERF_DISTINCT_PRODUCT_IDS.split(',').filter(Boolean)
  : dataset.distinct_product_ids;

export default function () {
  if (productIDs.length === 0) throw new Error('PERF_DISTINCT_PRODUCT_IDS is required');
  const session = identity('individual');
  const productID = productIDs[(__VU + __ITER) % productIDs.length];
  const params = authParams(session, true);
  params.headers['Idempotency-Key'] = `perf-distinct-${__VU}-${__ITER}-${Date.now()}`;
  params.tags.operation = 'checkout';
  expect(http.post(`${baseURL}/orders/checkout`, JSON.stringify({ company_id: null, items: [{ product_id: productID, quantity: '1' }] }), params), 200, 'distinct checkout');
  think();
}
