declare module '*.mjs' {
  interface ProxyTarget {
    readonly target: string;
    readonly secure: boolean;
    readonly changeOrigin: boolean;
    readonly rewrite?: (path: string) => string;
  }

  export function stripPublicApiPrefix(path: string): string;
  const proxyConfig: Readonly<Record<string, ProxyTarget>>;
  export default proxyConfig;
}
