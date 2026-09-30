import proxyConfig, { stripPublicApiPrefix } from '../proxy.conf.mjs';

describe('development proxy', () => {
  it('forwards only the public API namespace to Go', () => {
    expect(Object.keys(proxyConfig)).toEqual(['/api']);
    expect(proxyConfig['/api']).toEqual({
      target: 'http://localhost:8080',
      secure: false,
      changeOrigin: false,
      pathRewrite: stripPublicApiPrefix,
    });
  });

  it('removes the public namespace while preserving the Go route and query', () => {
    expect(stripPublicApiPrefix('/api/admin/orders?page=2')).toBe('/admin/orders?page=2');
    expect(stripPublicApiPrefix('/api/auth/login')).toBe('/auth/login');
    expect(stripPublicApiPrefix('/api')).toBe('/');
  });

  it('does not proxy Angular navigation routes through their former backend prefixes', () => {
    for (const route of ['/admin', '/admin/orders', '/shop', '/shop/orders/7']) {
      expect(Object.keys(proxyConfig).some((context) => route.startsWith(context))).toBeFalse();
    }
  });
});
