import proxyConfig, { stripPublicApiPrefix } from '../proxy.conf.mjs';

describe('development proxy', () => {
  it('forwards only the public API namespace to Go', () => {
    expect(Object.keys(proxyConfig)).toEqual(['/api']);
    expect(proxyConfig['/api']).toEqual({
      target: 'http://localhost:8080',
      secure: false,
      changeOrigin: false,
      rewrite: stripPublicApiPrefix,
    });
  });

  it('exposes the Vite rewrite option that removes the public namespace', () => {
    const rewrite = proxyConfig['/api'].rewrite;

    expect(rewrite).toBe(stripPublicApiPrefix);
    expect(rewrite?.('/api/admin/orders?page=2')).toBe('/admin/orders?page=2');
    expect(rewrite?.('/api/auth/login')).toBe('/auth/login');
    expect(rewrite?.('/api')).toBe('/');
  });

  it('does not proxy Angular navigation routes through their former backend prefixes', () => {
    for (const route of ['/admin', '/admin/orders', '/shop', '/shop/orders/7']) {
      expect(Object.keys(proxyConfig).some((context) => route.startsWith(context))).toBeFalse();
    }
  });
});
