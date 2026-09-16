import { authParams, baseURL, expect, guardedOptions, http, identity, think } from './lib.js';

export const options = guardedOptions();

export default function () {
  const session = identity('individual');
  const list = http.get(`${baseURL}/orders?page=1&limit=40`, authParams(session));
  expect(list, 200, 'orders list');
  const item = list.status === 200 ? (list.json('items') || [])[0] : null;
  if (item) expect(http.get(`${baseURL}/orders/${item.id}`, authParams(session)), 200, 'order detail');
  think();
}
