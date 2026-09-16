import { authParams, baseURL, dataset, expect, guardedOptions, http, identity, think } from './lib.js';

export const options = guardedOptions({ 'http_req_duration{operation:checkout-hot}': ['p(95)<750', 'p(99)<2000'] });

export default function () {
  const productID = __ENV.PERF_HOT_PRODUCT_ID || dataset.hot_product_id;
  if (!productID) throw new Error('PERF_HOT_PRODUCT_ID is required');
  const session = identity('individual');
  const params = authParams(session, true);
  params.headers['Idempotency-Key'] = `perf-hot-${__VU}-${__ITER}-${Date.now()}`;
  params.tags.operation = 'checkout-hot';
  expect(http.post(`${baseURL}/orders/checkout`, JSON.stringify({ company_id: null, items: [{ product_id: productID, quantity: '1' }] }), params), 200, 'hot checkout');
  think();
}
