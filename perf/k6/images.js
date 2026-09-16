import { authParams, baseURL, expect, guardedOptions, http, identity, think } from './lib.js';

export const options = guardedOptions({
  'http_req_duration{cache:cold}': ['p(95)<300'],
  'http_req_duration{cache:warm-304}': ['p(95)<150'],
});

export default function () {
  const session = identity('individual');
  const catalog = http.get(`${baseURL}/catalog/products?page=1&limit=1`, authParams(session));
  expect(catalog, 200, 'image source product');
  const item = catalog.status === 200 ? (catalog.json('items') || [])[0] : null;
  if (!item) return;
  const cold = authParams(session);
  cold.tags.cache = 'cold';
  const first = http.get(`${baseURL}${item.image_url}`, cold);
  expect(first, 200, 'cold image');
  const etag = first.headers.ETag || first.headers.Etag || first.headers.etag;
  if (!etag) return;
  const warm = authParams(session);
  warm.headers['If-None-Match'] = etag;
  warm.tags.cache = 'warm-304';
  expect(http.get(`${baseURL}${item.image_url}`, warm), 304, 'warm image');
  think();
}
