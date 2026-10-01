import { DOCUMENT } from '@angular/common';
import { DestroyRef, inject, Injectable } from '@angular/core';
import { Meta, Title } from '@angular/platform-browser';
import { NavigationEnd, Router } from '@angular/router';
import { filter } from 'rxjs';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { localizedPublicRouteFromUrlTree } from '../i18n/localized-public-routing';
import {
  NON_INDEXABLE_ROBOTS,
  SEO_FALLBACK_TITLE,
  SeoAlternate,
  SeoEntry,
  seoEntry,
} from './seo-registry';
import {
  FOODSHOP_STRUCTURED_DATA_ATTRIBUTE,
  FOODSHOP_STRUCTURED_DATA_SELECTOR,
  serializeStructuredData,
  structuredDataFor,
} from './structured-data';
import { OpenGraphMetadata, openGraphFor } from './open-graph';

@Injectable({ providedIn: 'root' })
export class SeoService {
  private readonly router = inject(Router);
  private readonly title = inject(Title);
  private readonly meta = inject(Meta);
  private readonly document = inject(DOCUMENT);
  private readonly destroyRef = inject(DestroyRef);
  private initialized = false;

  initialize(): void {
    if (this.initialized) {
      return;
    }
    this.initialized = true;

    this.router.events
      .pipe(
        filter((event): event is NavigationEnd => event instanceof NavigationEnd),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((event) => this.applyForUrl(event.urlAfterRedirects));
  }

  private applyForUrl(url: string): void {
    this.removeStructuredData();
    this.removeOpenGraph();
    const publicRoute = localizedPublicRouteFromUrlTree(this.router.parseUrl(url));
    if (publicRoute === null) {
      this.applyNonIndexable();
      return;
    }

    this.applyIndexable(seoEntry(publicRoute.page, publicRoute.language));
  }

  private applyIndexable(entry: SeoEntry): void {
    this.title.setTitle(entry.title);
    this.replaceMeta('description', entry.description);
    this.replaceMeta('robots', entry.robots);
    this.replaceLinks(entry.canonical, entry.alternates);
    this.appendOpenGraph(openGraphFor(entry));
    this.appendStructuredData(entry);
  }

  private applyNonIndexable(): void {
    this.title.setTitle(SEO_FALLBACK_TITLE);
    this.removeMeta('description');
    this.replaceMeta('robots', NON_INDEXABLE_ROBOTS);
    this.removeSeoLinks();
  }

  private replaceMeta(name: 'description' | 'robots', content: string): void {
    this.removeMeta(name);
    this.meta.addTag({ name, content });
  }

  private removeMeta(name: 'description' | 'robots'): void {
    for (const tag of this.meta.getTags(`name='${name}'`)) {
      this.meta.removeTagElement(tag);
    }
  }

  private replaceLinks(canonical: string, alternates: readonly SeoAlternate[]): void {
    this.removeSeoLinks();
    this.appendLink('canonical', canonical);
    for (const alternate of alternates) {
      this.appendLink('alternate', alternate.href, alternate.hreflang);
    }
  }

  private removeSeoLinks(): void {
    this.document.head
      .querySelectorAll('link[rel="canonical"], link[rel="alternate"][hreflang]')
      .forEach((link) => link.remove());
  }

  private appendOpenGraph(metadata: OpenGraphMetadata): void {
    const singletonProperties: readonly [string, string][] = [
      ['og:title', metadata.title],
      ['og:description', metadata.description],
      ['og:url', metadata.url],
      ['og:type', metadata.type],
      ['og:site_name', metadata.siteName],
      ['og:locale', metadata.locale],
      ['og:image', metadata.image],
      ['og:image:width', String(metadata.imageWidth)],
      ['og:image:height', String(metadata.imageHeight)],
      ['og:image:type', metadata.imageType],
      ['og:image:alt', metadata.imageAlt],
    ];
    for (const [property, content] of singletonProperties) {
      this.meta.addTag({ property, content }, true);
    }
    for (const alternate of metadata.localeAlternates) {
      this.meta.addTag({ property: 'og:locale:alternate', content: alternate }, true);
    }
  }

  private removeOpenGraph(): void {
    this.document.head
      .querySelectorAll('meta[property^="og:"]')
      .forEach((tag) => tag.remove());
  }

  private appendLink(rel: 'canonical' | 'alternate', href: string, hreflang?: string): void {
    const link = this.document.createElement('link');
    link.rel = rel;
    link.href = href;
    if (hreflang !== undefined) {
      link.hreflang = hreflang;
    }
    // appendChild est pris en charge à la fois par le DOM navigateur et par le DOM serveur
    // utilisé pendant le prerender Angular.
    this.document.head.appendChild(link);
  }

  private appendStructuredData(entry: SeoEntry): void {
    const script = this.document.createElement('script');
    script.type = 'application/ld+json';
    script.setAttribute(FOODSHOP_STRUCTURED_DATA_ATTRIBUTE, '');
    script.textContent = serializeStructuredData(structuredDataFor(entry));
    this.document.head.appendChild(script);
  }

  private removeStructuredData(): void {
    this.document.head
      .querySelectorAll(FOODSHOP_STRUCTURED_DATA_SELECTOR)
      .forEach((script) => script.remove());
  }
}
