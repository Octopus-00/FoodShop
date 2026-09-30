const goApi = {
  target: 'http://localhost:8080',
  secure: false,
  changeOrigin: false,
};

export function stripPublicApiPrefix(path) {
  return path.replace(/^\/api(?=\/|$)/, '') || '/';
}

export default {
  '/api': {
    ...goApi,
    pathRewrite: stripPublicApiPrefix,
  },
};
