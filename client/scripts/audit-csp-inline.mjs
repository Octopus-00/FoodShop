import { createHash } from 'node:crypto';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

export function cspHash(content) {
  return `'sha256-${createHash('sha256').update(content, 'utf8').digest('base64')}'`;
}

function attributes(source) {
  const result = new Map();
  const pattern = /([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g;
  for (const match of source.matchAll(pattern)) {
    result.set(match[1].toLowerCase(), match[2] ?? match[3] ?? match[4] ?? '');
  }
  return result;
}

function scriptKind(attrs, content) {
  const type = attrs.get('type')?.toLowerCase();
  const id = attrs.get('id')?.toLowerCase();
  if (type === 'application/ld+json') return 'json-ld';
  if (id === 'ng-state' && type === 'application/json') return 'angular-state';
  if (id === 'ng-event-dispatch-contract' && (type === undefined || type === 'text/javascript')) {
    return 'angular-event-replay';
  }
  if (
    id === undefined &&
    type === undefined &&
    /^window\.__jsaction_bootstrap\(document\.body,[\s\S]*\);$/.test(content)
  ) {
    return 'angular-bootstrap';
  }
  return 'other';
}

function inlineElements(html, tagName) {
  const result = [];
  const pattern = new RegExp(`<${tagName}\\b([^>]*)>([\\s\\S]*?)<\\/${tagName}>`, 'gi');
  for (const match of html.matchAll(pattern)) {
    const attrs = attributes(match[1]);
    if (tagName === 'script' && attrs.has('src')) continue;
    result.push({ attrs, content: match[2], offset: match.index });
  }
  return result;
}

export function auditHtml(html, file = '<memory>') {
  const inlineScripts = inlineElements(html, 'script').map(({ attrs, content, offset }) => ({
    kind: scriptKind(attrs, content),
    id: attrs.get('id') ?? null,
    type: attrs.get('type')?.toLowerCase() ?? null,
    hash: cspHash(content),
    bytes: Buffer.byteLength(content, 'utf8'),
    offset,
  }));
  const inlineStyles = inlineElements(html, 'style').map(({ content, offset }) => ({
    hash: cspHash(content),
    bytes: Buffer.byteLength(content, 'utf8'),
    offset,
  }));

  const eventHandlers = [];
  const styleAttributes = [];
  const tagPattern = /<([A-Za-z][\w:-]*)\b([^>]*)>/g;
  for (const tag of html.matchAll(tagPattern)) {
    const attrs = attributes(tag[2]);
    for (const [name, value] of attrs) {
      if (/^on[a-z]+$/.test(name)) {
        eventHandlers.push({ element: tag[1].toLowerCase(), attribute: name, value, offset: tag.index });
      }
      if (name === 'style') {
        styleAttributes.push({ element: tag[1].toLowerCase(), value, offset: tag.index });
      }
    }
  }

  return { file, inlineScripts, inlineStyles, eventHandlers, styleAttributes };
}

function htmlFiles(root) {
  const found = [];
  function walk(directory) {
    for (const entry of readdirSync(directory, { withFileTypes: true })) {
      const path = join(directory, entry.name);
      if (entry.isDirectory()) walk(path);
      else if (entry.isFile() && entry.name.endsWith('.html')) found.push(path);
    }
  }
  walk(root);
  return found.sort((left, right) => left.localeCompare(right, 'en'));
}

export function auditDirectory(root) {
  const absoluteRoot = resolve(root);
  const files = htmlFiles(absoluteRoot).map((path) =>
    auditHtml(readFileSync(path, 'utf8'), relative(absoluteRoot, path).replaceAll('\\', '/')),
  );
  const distinctScriptHashes = [...new Set(files.flatMap((file) => file.inlineScripts.map((item) => item.hash)))].sort();
  const distinctStyleHashes = [...new Set(files.flatMap((file) => file.inlineStyles.map((item) => item.hash)))].sort();
  return {
    root: absoluteRoot,
    files,
    totals: {
      files: files.length,
      inlineScripts: files.reduce((sum, file) => sum + file.inlineScripts.length, 0),
      distinctScriptHashes,
      inlineStyles: files.reduce((sum, file) => sum + file.inlineStyles.length, 0),
      distinctStyleHashes,
      eventHandlers: files.reduce((sum, file) => sum + file.eventHandlers.length, 0),
      styleAttributes: files.reduce((sum, file) => sum + file.styleAttributes.length, 0),
    },
  };
}

const currentFile = fileURLToPath(import.meta.url);
if (process.argv[1] !== undefined && resolve(process.argv[1]) === currentFile) {
  const defaultRoot = resolve(dirname(currentFile), '..', 'dist', 'foodshop-client', 'browser');
  const report = auditDirectory(process.argv[2] ?? defaultRoot);
  process.stdout.write(`${JSON.stringify(report, null, 2)}\n`);
}
