const goApi = {
  target: 'http://localhost:8080',
  secure: false,
  changeOrigin: false,
};

const invoicePdfPath = /^\/admin\/orders\/[1-9]\d*\/invoice\/pdf(?:[?#]|$)/;

export function shouldServeAngular(request) {
  const acceptsHtml = (request.headers.accept ?? '')
    .split(',')
    .some((value) => value.trim().split(';', 1)[0] === 'text/html');
  return request.method === 'GET' && acceptsHtml && !invoicePdfPath.test(request.url ?? '');
}

export default {
  '/auth': goApi,
  '/catalog': goApi,
  '^/contact(?:\\?.*)?$': {
    ...goApi,
    bypass(request) {
      if (request.method === 'POST') {
        return undefined;
      }
      return shouldServeAngular(request) ? '/index.html' : (request.url ?? '/contact');
    },
  },
  '/admin': {
    ...goApi,
    bypass(request) {
      return shouldServeAngular(request) ? '/index.html' : undefined;
    },
  },
  '/orders': goApi,
  '/profile': goApi,
  '/shop/company-status': goApi,
  '/shop/employee-companies': goApi,
  '/health': goApi,
};
