import { RenderMode } from '@angular/ssr';

import { serverRoutes } from './app.routes.server';

describe('serverRoutes', () => {
  it('prerenders exactly the eight localized public pages and leaves everything else CSR', () => {
    expect(serverRoutes).toEqual([
      { path: 'fr', renderMode: RenderMode.Prerender },
      { path: 'de', renderMode: RenderMode.Prerender },
      { path: 'it', renderMode: RenderMode.Prerender },
      { path: 'en', renderMode: RenderMode.Prerender },
      { path: 'fr/contact', renderMode: RenderMode.Prerender },
      { path: 'de/contact', renderMode: RenderMode.Prerender },
      { path: 'it/contact', renderMode: RenderMode.Prerender },
      { path: 'en/contact', renderMode: RenderMode.Prerender },
      { path: '**', renderMode: RenderMode.Client },
    ]);
    expect(serverRoutes.some((route) => route.renderMode === RenderMode.Server)).toBeFalse();
  });
});
