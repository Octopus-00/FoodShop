import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

import { cspHash } from './audit-csp-inline.mjs';
import {
  generateCsp,
  inspectBrowserRoot,
  nginxEnforcement,
  validateCsp,
} from './generate-csp.mjs';

function fixture(files) {
  const root = mkdtempSync(join(tmpdir(), 'foodshop-csp-generator-'));
  for (const [name, content] of Object.entries(files)) {
    const path = join(root, name);
    mkdirSync(join(path, '..'), { recursive: true });
    writeFileSync(path, content);
  }
  return root;
}

const replay = 'window.__jsaction_bootstrap = setup;';
const bootstrap = 'window.__jsaction_bootstrap(document.body, "ng", ["click"], []);';

test('computes exact UTF-8 SHA-256 hashes, excludes data scripts and deduplicates scripts', () => {
  const root = fixture({
    'z/index.html': `<script id="ng-event-dispatch-contract">${replay}</script><script>${bootstrap}</script>`,
    'a.html': `<script id="ng-event-dispatch-contract">${replay}</script>
      <script type="application/ld+json">{"name":"Épicerie"}</script>
      <script id="ng-state" type="application/json">{"state":"β"}</script>`,
  });
  const manifest = inspectBrowserRoot(root);

  assert.deepEqual(manifest.html.files.map(({ path }) => path), ['a.html', 'z/index.html']);
  assert.deepEqual(manifest.executableScripts.hashes, [cspHash(replay), cspHash(bootstrap)].sort());
  assert.equal(manifest.executableScripts.count, 3);
  assert.equal(manifest.dataScripts.count, 2);
  assert.deepEqual(manifest.dataScripts.groups.map(({ kind }) => kind), ['angular-state', 'json-ld']);
  assert.equal(manifest.eventHandlers, 0);
  assert.equal(manifest.styleAttributes, 0);
});

test('generates deterministic policy, manifest and Nginx include', () => {
  const browser = fixture({
    'index.csr.html': `<script id="ng-event-dispatch-contract">${replay}</script>`,
  });
  const first = join(browser, '..', 'first-csp');
  const second = join(browser, '..', 'second-csp');
  const manifest = generateCsp(browser, first);
  generateCsp(browser, second);

  assert.equal(
    readFileSync(join(first, 'csp-manifest.json'), 'utf8'),
    readFileSync(join(second, 'csp-manifest.json'), 'utf8'),
  );
  assert.equal(
    readFileSync(join(first, 'csp-enforcement.conf'), 'utf8'),
    nginxEnforcement(manifest),
  );
  assert.match(manifest.html.fingerprint, /^[a-f0-9]{64}$/);
  assert.match(manifest.policy, /script-src 'self' 'sha256-/);
  assert.match(manifest.policy, /style-src-elem 'self' 'unsafe-inline'/);
  assert.match(manifest.policy, /style-src-attr 'none'/);
  assert.doesNotMatch(manifest.policy, /script-src[^;]*'unsafe-inline'/);
  assert.doesNotMatch(manifest.policy, /unsafe-eval|unsafe-hashes|\*|blob:/);
  assert.deepEqual(validateCsp(browser, first), manifest);
});

test('rejects unknown executable scripts, handlers and style attributes', () => {
  assert.throws(
    () => inspectBrowserRoot(fixture({ 'index.html': '<script>alert(1)</script>' })),
    /unknown inline executable script/,
  );
  assert.throws(
    () => inspectBrowserRoot(fixture({ 'index.html': '<body onload="start()"></body>' })),
    /inline event handlers are forbidden/,
  );
  assert.throws(
    () => inspectBrowserRoot(fixture({ 'index.html': '<p style="color:red">x</p>' })),
    /inline style attributes are forbidden/,
  );
  assert.throws(
    () => inspectBrowserRoot(fixture({ 'index.html': '<script id="ng-state">alert(1)</script>' })),
    /unknown inline executable script/,
  );
  assert.throws(
    () => inspectBrowserRoot(fixture({ 'index.html': '<script>console.log("bootstrap")</script>' })),
    /unknown inline executable script/,
  );
});

test('detects HTML drift, a missing include and a modified policy', () => {
  const browser = fixture({ 'index.html': `<script>${bootstrap}</script>` });
  const csp = join(browser, '..', 'csp');
  generateCsp(browser, csp);

  writeFileSync(join(browser, 'index.html'), `<script>${bootstrap}</script><!-- drift -->`);
  assert.throws(() => validateCsp(browser, csp), /manifest does not match/);

  generateCsp(browser, csp);
  writeFileSync(join(csp, 'csp-enforcement.conf'), 'wrong\n');
  assert.throws(() => validateCsp(browser, csp), /include does not match/);
});

test('fingerprint is stable across creation order and changes for Unicode content', () => {
  const first = fixture({ 'b.html': '<p>β</p>', 'a.html': '<p>é</p>' });
  const second = fixture({ 'a.html': '<p>é</p>', 'b.html': '<p>β</p>' });
  assert.equal(inspectBrowserRoot(first).html.fingerprint, inspectBrowserRoot(second).html.fingerprint);
  writeFileSync(join(second, 'b.html'), '<p>Β</p>');
  assert.notEqual(inspectBrowserRoot(first).html.fingerprint, inspectBrowserRoot(second).html.fingerprint);
});
