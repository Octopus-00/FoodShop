import { RenderMode, ServerRoute } from '@angular/ssr';

/** Seules les huit pages publiques localisées sont produites en HTML statique. */
export const serverRoutes: ServerRoute[] = [
  { path: 'fr', renderMode: RenderMode.Prerender },
  { path: 'de', renderMode: RenderMode.Prerender },
  { path: 'it', renderMode: RenderMode.Prerender },
  { path: 'en', renderMode: RenderMode.Prerender },
  { path: 'fr/contact', renderMode: RenderMode.Prerender },
  { path: 'de/contact', renderMode: RenderMode.Prerender },
  { path: 'it/contact', renderMode: RenderMode.Prerender },
  { path: 'en/contact', renderMode: RenderMode.Prerender },
  { path: '**', renderMode: RenderMode.Client },
];
