import { createHash } from 'node:crypto';
import {
  existsSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  writeFileSync,
} from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { auditHtml, cspHash } from './audit-csp-inline.mjs';

export const FORMAT_VERSION = 1;
export const ENFORCEMENT_DIRECTIVES = [
  "default-src 'self'",
  "base-uri 'self'",
  "object-src 'none'",
  "frame-ancestors 'none'",
  "form-action 'self'",
  // script hashes are inserted here in deterministic order.
  "script-src 'self'",
  "script-src-attr 'none'",
  "style-src 'self'",
  "style-src-elem 'self' 'unsafe-inline'",
  "style-src-attr 'none'",
  "img-src 'self' data:",
  "font-src 'self' https://fonts.gstatic.com",
  "connect-src 'self'",
  "frame-src 'none'",
  "media-src 'none'",
  "worker-src 'self'",
  "manifest-src 'self'",
];

const EXECUTABLE_KINDS = new Set(['angular-event-replay', 'angular-bootstrap']);
const DATA_KINDS = new Set(['json-ld', 'angular-state']);

function sha256(value) {
  return createHash('sha256').update(value).digest('hex');
}

function htmlPaths(root) {
  const paths = [];
  function walk(directory) {
    for (const entry of readdirSync(directory, { withFileTypes: true })) {
      const path = join(directory, entry.name);
      if (entry.isDirectory()) walk(path);
      else if (entry.isFile() && entry.name.endsWith('.html')) paths.push(path);
    }
  }
  walk(root);
  return paths.sort((left, right) => left.localeCompare(right, 'en'));
}

function policyFor(hashes) {
  const directives = [...ENFORCEMENT_DIRECTIVES];
  const scriptIndex = directives.findIndex((directive) => directive.startsWith('script-src '));
  directives[scriptIndex] = `${directives[scriptIndex]}${hashes.length === 0 ? '' : ` ${hashes.join(' ')}`}`;
  return `${directives.join('; ')};`;
}

function groupedScripts(scripts) {
  const groups = new Map();
  for (const script of scripts) {
    const key = `${script.kind}\0${script.hash}`;
    const group = groups.get(key) ?? {
      kind: script.kind,
      hash: script.hash,
      occurrences: 0,
      files: new Set(),
    };
    group.occurrences += 1;
    group.files.add(script.file);
    groups.set(key, group);
  }
  return [...groups.values()]
    .map((group) => ({ ...group, files: [...group.files].sort() }))
    .sort((left, right) => left.kind.localeCompare(right.kind) || left.hash.localeCompare(right.hash));
}

export function inspectBrowserRoot(browserRoot) {
  const root = resolve(browserRoot);
  if (!existsSync(root)) throw new Error(`browser output does not exist: ${root}`);

  const files = htmlPaths(root).map((path) => {
    const content = readFileSync(path);
    const name = relative(root, path).replaceAll('\\', '/');
    return {
      path: name,
      bytes: content.byteLength,
      sha256: sha256(content),
      audit: auditHtml(content.toString('utf8'), name),
    };
  });
  if (files.length === 0) throw new Error(`no HTML files found under ${root}`);

  const handlers = files.flatMap((file) =>
    file.audit.eventHandlers.map((handler) => ({ file: file.path, ...handler })),
  );
  if (handlers.length > 0) {
    throw new Error(`inline event handlers are forbidden (${handlers[0].file}: ${handlers[0].attribute})`);
  }

  const styleAttributes = files.flatMap((file) =>
    file.audit.styleAttributes.map((attribute) => ({ file: file.path, ...attribute })),
  );
  if (styleAttributes.length > 0) {
    throw new Error(`inline style attributes are forbidden (${styleAttributes[0].file})`);
  }

  const scripts = files.flatMap((file) =>
    file.audit.inlineScripts.map((script) => ({ file: file.path, ...script })),
  );
  const unknown = scripts.filter(
    (script) => !EXECUTABLE_KINDS.has(script.kind) && !DATA_KINDS.has(script.kind),
  );
  if (unknown.length > 0) {
    throw new Error(`unknown inline executable script (${unknown[0].file}, ${unknown[0].hash})`);
  }

  const executable = scripts.filter((script) => EXECUTABLE_KINDS.has(script.kind));
  const data = scripts.filter((script) => DATA_KINDS.has(script.kind));
  const hashes = [...new Set(executable.map((script) => script.hash))].sort();
  const htmlFiles = files.map(({ path, bytes, sha256: digest }) => ({ path, bytes, sha256: digest }));
  const fingerprintSource = htmlFiles
    .map((file) => `${file.path}\0${file.bytes}\0${file.sha256}\n`)
    .join('');

  return {
    formatVersion: FORMAT_VERSION,
    html: {
      algorithm: 'sha256(path\\0bytes\\0sha256\\n)',
      fingerprint: sha256(fingerprintSource),
      files: htmlFiles,
    },
    executableScripts: {
      count: executable.length,
      hashes,
      groups: groupedScripts(executable),
    },
    dataScripts: {
      count: data.length,
      groups: groupedScripts(data),
    },
    eventHandlers: 0,
    styleAttributes: 0,
    policy: policyFor(hashes),
  };
}

export function nginxEnforcement(manifest) {
  return `add_header Content-Security-Policy "${manifest.policy}" always;\n`;
}

function stableJson(value) {
  return `${JSON.stringify(value, null, 2)}\n`;
}

export function generateCsp(browserRoot, cspRoot) {
  const manifest = inspectBrowserRoot(browserRoot);
  mkdirSync(cspRoot, { recursive: true });
  writeFileSync(join(cspRoot, 'csp-manifest.json'), stableJson(manifest));
  writeFileSync(join(cspRoot, 'csp-enforcement.conf'), nginxEnforcement(manifest));
  return manifest;
}

export function validateCsp(browserRoot, cspRoot) {
  const manifestPath = join(cspRoot, 'csp-manifest.json');
  const configPath = join(cspRoot, 'csp-enforcement.conf');
  if (!existsSync(manifestPath)) throw new Error(`missing CSP manifest: ${manifestPath}`);
  if (!existsSync(configPath)) throw new Error(`missing CSP enforcement include: ${configPath}`);

  const expected = inspectBrowserRoot(browserRoot);
  const actualText = readFileSync(manifestPath, 'utf8');
  let actual;
  try {
    actual = JSON.parse(actualText);
  } catch (error) {
    throw new Error(`invalid CSP manifest JSON: ${error.message}`);
  }
  if (stableJson(actual) !== stableJson(expected)) {
    throw new Error('CSP manifest does not match the current HTML artifacts');
  }
  if (readFileSync(configPath, 'utf8') !== nginxEnforcement(expected)) {
    throw new Error('CSP enforcement include does not match the manifest policy');
  }
  return expected;
}

const currentFile = fileURLToPath(import.meta.url);
if (process.argv[1] !== undefined && resolve(process.argv[1]) === currentFile) {
  const outputRoot = resolve(dirname(currentFile), '..', 'dist', 'foodshop-client');
  const browserRoot = join(outputRoot, 'browser');
  const cspRoot = join(outputRoot, 'csp');
  const validate = process.argv.includes('--validate');
  const manifest = validate ? validateCsp(browserRoot, cspRoot) : generateCsp(browserRoot, cspRoot);
  process.stdout.write(
    `${validate ? 'Validated' : 'Generated'} CSP for ${manifest.html.files.length} HTML files, ` +
      `${manifest.executableScripts.hashes.length} executable script hashes\n`,
  );
}
