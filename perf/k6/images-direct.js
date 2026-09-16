import { check } from 'k6';
import { authParams, baseURL, dataset, expect, guardedOptions, http, identity, think } from './lib.js';

const directImageProductIDs = (dataset.distinct_product_ids || []).slice(0, 4);
if (dataset.custom_image_count < 4 || directImageProductIDs.length !== 4) {
  throw new Error('the synthetic dataset must provide at least four custom image product IDs');
}

export const options = guardedOptions({
  'http_req_duration{route:image-direct}': ['p(95)<300'],
});

export default function () {
  const session = identity('individual');

  for (const productID of directImageProductIDs) {
    const params = authParams(session);
    params.tags.route = 'image-direct';
    const response = http.get(`${baseURL}/catalog/products/${productID}/image`, params);
    expect(response, 200, 'direct catalog image');
    check(response, {
      'direct catalog image content type is image/png': (candidate) => candidate.headers['Content-Type'] === 'image/png',
    });
  }

  think();
}
