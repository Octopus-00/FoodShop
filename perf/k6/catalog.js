import { authParams, baseURL, expect, guardedOptions, http, identity, think } from './lib.js';

export const options = guardedOptions({ 'http_req_duration{route:catalog-json}': ['p(95)<300', 'p(99)<800'] });

export default function () {
  const session = identity('individual');
  const params = authParams(session);
  params.tags.route = 'catalog-json';
  expect(http.get(`${baseURL}/catalog/categories`, params), 200, 'catalog categories');
  const products = http.get(`${baseURL}/catalog/products?page=1&limit=40`, params);
  expect(products, 200, 'catalog products');
  if (products.status === 200) {
    const items = products.json('items') || [];
    for (const item of items.slice(0, Number(__ENV.IMAGES_PER_ITERATION || 4))) {
      expect(http.get(`${baseURL}${item.image_url}`, authParams(session)), 200, 'catalog image');
    }
  }
  think();
}
