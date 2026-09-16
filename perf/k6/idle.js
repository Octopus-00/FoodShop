import { authParams, baseURL, expect, guardedOptions, http, identity, think } from './lib.js';

export const options = guardedOptions();

export default function () {
  const session = identity('individual');
  expect(http.get(`${baseURL}/auth/me`, authParams(session)), 200, 'authenticated idle probe');
  think();
}
