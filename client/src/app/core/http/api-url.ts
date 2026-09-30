const API_PREFIX = '/api';
const BACKEND_ROOTS = new Set([
  '/admin',
  '/auth',
  '/catalog',
  '/contact',
  '/orders',
  '/profile',
  '/shop',
]);

/** Returns true only for paths owned by the Go HTTP API. */
export function isBackendApiPath(pathname: string): boolean {
  const path = stripApiPrefix(pathname);
  return [...BACKEND_ROOTS].some((root) => path === root || path.startsWith(`${root}/`));
}

/** Removes the public reverse-proxy namespace for internal path comparisons. */
export function stripApiPrefix(pathname: string): string {
  if (pathname === API_PREFIX) return '/';
  return pathname.startsWith(`${API_PREFIX}/`) ? pathname.slice(API_PREFIX.length) : pathname;
}

/**
 * Builds a browser-facing URL for a Go endpoint while keeping Go's internal
 * route unchanged. Only known backend roots are accepted so Angular routes and
 * static assets cannot be prefixed accidentally.
 */
export function apiUrl(path: string): string {
  const suffixIndex = firstSuffixIndex(path);
  const pathname = suffixIndex === -1 ? path : path.slice(0, suffixIndex);
  const suffix = suffixIndex === -1 ? '' : path.slice(suffixIndex);
  const normalized = pathname.startsWith('/') ? pathname : `/${pathname}`;

  if (normalized.startsWith(`${API_PREFIX}/`) && isBackendApiPath(normalized)) {
    return `${normalized}${suffix}`;
  }
  if (!isBackendApiPath(normalized)) {
    throw new TypeError(`Not a FoodShop backend path: ${pathname}`);
  }
  return `${API_PREFIX}${normalized}${suffix}`;
}

function firstSuffixIndex(value: string): number {
  const query = value.indexOf('?');
  const fragment = value.indexOf('#');
  if (query === -1) return fragment;
  if (fragment === -1) return query;
  return Math.min(query, fragment);
}
