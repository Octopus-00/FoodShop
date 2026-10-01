import { DOCUMENT } from '@angular/common';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Meta, Title } from '@angular/platform-browser';
import { provideRouter, Router, Routes } from '@angular/router';

import {
  INDEXABLE_ROBOTS,
  NON_INDEXABLE_ROBOTS,
  SEO_FALLBACK_TITLE,
  seoEntry,
} from './seo-registry';
import { SeoService } from './seo.service';
import {
  FOODSHOP_STRUCTURED_DATA_SELECTOR,
  structuredDataFor,
} from './structured-data';

@Component({ standalone: true, template: '' })
class EmptyPage {}

const testRoutes: Routes = [
  {
    path: ':lang',
    children: [
      { path: '', pathMatch: 'full', component: EmptyPage },
      { path: 'contact', component: EmptyPage },
    ],
  },
  { path: '**', component: EmptyPage },
];

describe('SeoService', () => {
  let document: Document;
  let router: Router;
  let title: Title;
  let meta: Meta;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter(testRoutes)] });
    document = TestBed.inject(DOCUMENT);
    router = TestBed.inject(Router);
    title = TestBed.inject(Title);
    meta = TestBed.inject(Meta);
    clearSeoElements();
    TestBed.inject(SeoService).initialize();
  });

  afterEach(() => clearSeoElements());

  it('replaces metadata through public, private and unknown navigations without stale tags', async () => {
    for (const destination of [
      { url: '/fr/', page: 'home', language: 'fr' },
      { url: '/de/', page: 'home', language: 'de' },
      { url: '/de/contact', page: 'contact', language: 'de' },
    ] as const) {
      await router.navigateByUrl(destination.url);
      expectIndexable(destination.page, destination.language);
    }

    await router.navigateByUrl('/login');
    expectNonIndexable();

    await router.navigateByUrl('/en/');
    expectIndexable('home', 'en');

    await router.navigateByUrl('/unknown');
    expectNonIndexable();
  });

  it('keeps exactly one canonical and five alternates after repeated navigations', async () => {
    document.head.insertAdjacentHTML(
      'beforeend',
      '<meta name="description" content="stale"><meta name="robots" content="stale">' +
        '<link rel="canonical" href="https://example.invalid/stale">' +
        '<link rel="alternate" hreflang="fr-CH" href="https://example.invalid/stale">' +
        '<script type="application/ld+json" data-foodshop-structured-data>{"stale":true}</script>',
    );
    await router.navigateByUrl('/fr/contact?source=test#form');
    await router.navigateByUrl('/it/contact?source=other#captcha');
    await router.navigateByUrl('/it/contact');

    expectIndexable('contact', 'it');
    expect(document.head.querySelectorAll('meta[name="description"]').length).toBe(1);
    expect(document.head.querySelectorAll('meta[name="robots"]').length).toBe(1);
  });

  function expectIndexable(page: 'home' | 'contact', language: 'fr' | 'de' | 'it' | 'en'): void {
    const entry = seoEntry(page, language);
    const canonical = canonicalLinks();
    const alternates = alternateLinks();

    expect(title.getTitle()).toBe(entry.title);
    expect(meta.getTag("name='description'")?.content).toBe(entry.description);
    expect(meta.getTag("name='robots'")?.content).toBe(INDEXABLE_ROBOTS);
    expect(canonical.length).toBe(1);
    expect(canonical[0].href).toBe(entry.canonical);
    expect(alternates.length).toBe(5);
    expect(alternates.map(({ hreflang, href }) => ({ hreflang, href }))).toEqual(entry.alternates);
    const scripts = structuredDataScripts();
    expect(scripts.length).toBe(1);
    expect(scripts[0].textContent).toBe(JSON.stringify(structuredDataFor(entry)));
  }

  function expectNonIndexable(): void {
    expect(title.getTitle()).toBe(SEO_FALLBACK_TITLE);
    expect(meta.getTag("name='description'")).toBeNull();
    expect(meta.getTag("name='robots'")?.content).toBe(NON_INDEXABLE_ROBOTS);
    expect(canonicalLinks()).toEqual([]);
    expect(alternateLinks()).toEqual([]);
    expect(structuredDataScripts()).toEqual([]);
  }

  function canonicalLinks(): HTMLLinkElement[] {
    return [...document.head.querySelectorAll<HTMLLinkElement>('link[rel="canonical"]')];
  }

  function alternateLinks(): HTMLLinkElement[] {
    return [
      ...document.head.querySelectorAll<HTMLLinkElement>('link[rel="alternate"][hreflang]'),
    ];
  }

  function structuredDataScripts(): HTMLScriptElement[] {
    return [...document.head.querySelectorAll<HTMLScriptElement>(FOODSHOP_STRUCTURED_DATA_SELECTOR)];
  }

  function clearSeoElements(): void {
    document.head
      .querySelectorAll(
        `meta[name="description"], meta[name="robots"], link[rel="canonical"], link[rel="alternate"][hreflang], ${FOODSHOP_STRUCTURED_DATA_SELECTOR}`,
      )
      .forEach((element) => element.remove());
  }
});
