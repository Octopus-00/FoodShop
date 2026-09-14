declare module '*.mjs' {
  interface ProxyRequest {
    readonly method?: string;
    readonly url?: string;
    readonly headers: { readonly accept?: string };
  }

  interface ProxyTarget {
    readonly target: string;
    readonly secure: boolean;
    readonly changeOrigin: boolean;
    readonly bypass?: (request: ProxyRequest) => string | undefined;
  }

  export function shouldServeAngular(request: ProxyRequest): boolean;
  const proxyConfig: Readonly<Record<string, ProxyTarget>>;
  export default proxyConfig;
}
