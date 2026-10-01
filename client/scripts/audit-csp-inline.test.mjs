import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

import { auditDirectory, auditHtml, cspHash } from './audit-csp-inline.mjs';

test('computes the CSP SHA-256 hash over exact UTF-8 content', () => {
  assert.equal(cspHash(''), "'sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU='");
  assert.equal(cspHash('é'), "'sha256-SplVfkAzw1Od4utlRyAXytX5VX96BiWgnxw/biumnEw='");
});

test('inventories multiple inline scripts, styles, handlers and style attributes in source order', () => {
  const html = `<!doctype html>
    <html><head>
      <script src="main.js"></script>
      <script type="application/ld+json">{"name":"FoodShop"}</script>
      <script></script>
      <style>.a { color: red; }</style><style></style>
    </head><body onload="this.media='all'">
      <button onclick="go()" style="left: 2px">Go</button>
    </body></html>`;
  const audit = auditHtml(html, 'index.html');

  assert.deepEqual(audit.inlineScripts.map(({ kind }) => kind), ['json-ld', 'other']);
  assert.deepEqual(audit.inlineScripts.map(({ hash }) => hash), [
    cspHash('{"name":"FoodShop"}'),
    cspHash(''),
  ]);
  assert.deepEqual(audit.inlineStyles.map(({ hash }) => hash), [
    cspHash('.a { color: red; }'),
    cspHash(''),
  ]);
  assert.deepEqual(audit.eventHandlers.map(({ element, attribute, value }) => ({ element, attribute, value })), [
    { element: 'body', attribute: 'onload', value: "this.media='all'" },
    { element: 'button', attribute: 'onclick', value: 'go()' },
  ]);
  assert.deepEqual(audit.styleAttributes.map(({ element, value }) => ({ element, value })), [
    { element: 'button', value: 'left: 2px' },
  ]);
});

test('returns an empty deterministic inventory when the document has no inline content', () => {
  const audit = auditHtml('<!doctype html><html><script src="main.js"></script></html>');
  assert.deepEqual(audit.inlineScripts, []);
  assert.deepEqual(audit.inlineStyles, []);
  assert.deepEqual(audit.eventHandlers, []);
  assert.deepEqual(audit.styleAttributes, []);
});

test('classifies Angular event replay, bootstrap and state scripts', () => {
  const audit = auditHtml(`
    <script id="ng-event-dispatch-contract">window.__jsaction_bootstrap = setup;</script>
    <script>window.__jsaction_bootstrap(document.body, "ng", ["click"], []);</script>
    <script id="ng-state" type="application/json">{"__nghData__":[]}</script>
  `);
  assert.deepEqual(audit.inlineScripts.map(({ kind }) => kind), [
    'angular-event-replay',
    'angular-bootstrap',
    'angular-state',
  ]);
});

test('sorts files and distinct hashes deterministically', () => {
  const root = mkdtempSync(join(tmpdir(), 'foodshop-csp-audit-'));
  mkdirSync(join(root, 'z'));
  writeFileSync(join(root, 'z', 'second.html'), '<script>β()</script><style>.b{}</style>');
  writeFileSync(join(root, 'first.html'), '<script>α()</script><style>.a{}</style>');

  const report = auditDirectory(root);
  assert.deepEqual(report.files.map(({ file }) => file), ['first.html', 'z/second.html']);
  assert.deepEqual(report.totals.distinctScriptHashes, [cspHash('α()'), cspHash('β()')].sort());
  assert.deepEqual(report.totals.distinctStyleHashes, [cspHash('.a{}'), cspHash('.b{}')].sort());
});
