import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideTransloco } from '@jsverse/transloco';

import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../../core/i18n/transloco.config';
import { CatalogCategory } from '../../../models/catalog.models';
import {
  CatalogCategoryNavigation,
  CatalogSubcategorySelection,
} from './category-navigation';

// Rendered inputs and outputs verify hierarchical selection together with its keyboard and ARIA contract.
describe('CatalogCategoryNavigation', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [CatalogCategoryNavigation],
      providers: [
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
  });

  it('renders the category navigation landmark and all-products action', () => {
    const fixture = createNavigation();
    const nav = fixture.nativeElement.querySelector('nav') as HTMLElement;
    const allProducts = button(fixture, 'Tous les produits');

    expect(nav.getAttribute('aria-label')).toBe('Navigation par catégorie');
    expect(allProducts.type).toBe('button');
    expect(allProducts.classList).toContain('selected');
    expect(allProducts.getAttribute('aria-current')).toBe('page');
    expect(allProducts.querySelector('img')?.getAttribute('src')).toBe(
      '/icons/categories/all-products.svg',
    );
  });

  it('localizes navigation chrome while preserving category and subcategory data', async () => {
    const fixture = createNavigation({ expandedCategoryId: '30' });
    await TestBed.inject(LocaleService).setLanguage('it');
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('nav').getAttribute('aria-label')).toBe(
      'Navigazione per categoria',
    );
    expect(button(fixture, 'Tutti i prodotti')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Zestes');
    expect(fixture.nativeElement.textContent).toContain('Alizé');
  });

  it('maps every icon key independently from translated category names', () => {
    const expected = [
      ['Lebensmittel', 'grocery', 'grocery.svg'],
      ['Birre', 'beer', 'beer.svg'],
      ['Beverages', 'drinks', 'drinks.svg'],
      ['Obst & Gemüse', 'produce', 'produce.svg'],
      ['Spirits', 'spirits', 'spirits.svg'],
      ['Vino', 'wine', 'wine.svg'],
      ['Dairy products', 'dairy', 'dairy.svg'],
      ['Metzgerei', 'butcher', 'butcher.svg'],
      ['Pulizia', 'cleaning', 'cleaning.svg'],
      ['Cold cuts', 'charcuterie', 'charcuterie.svg'],
      ['Future', 'generic-category', 'generic-category.svg'],
    ] as const;
    const fixture = createNavigation({
      categories: expected.map(([name, iconKey], index) => ({
        id: String(index + 1),
        name,
        iconKey,
        subcategories: [],
      })),
    });
    const buttons = [...fixture.nativeElement.querySelectorAll('.category-button')] as HTMLElement[];

    expect(buttons.map((item) => item.querySelector('.category-label')?.textContent?.trim())).toEqual(
      expected.map(([name]) => name),
    );
    expect(buttons.map((item) => item.querySelector('img')?.getAttribute('src'))).toEqual(
      expected.map(([, , file]) => `/icons/categories/${file}`),
    );
  });

  it('renders unknown categories with a generic icon and their original name', () => {
    const fixture = createNavigation({
      categories: [
        { id: '1', name: 'NOUVEAUTÉS', iconKey: 'unknown', subcategories: [] },
        { id: '2', name: '__proto__', iconKey: '__proto__', subcategories: [] },
      ],
    });
    const buttons = [...fixture.nativeElement.querySelectorAll('.category-button')] as HTMLElement[];

    expect(buttons.length).toBe(2);
    expect(buttons.map((item) => item.querySelector('.category-label')?.textContent?.trim())).toEqual([
      'NOUVEAUTÉS',
      '__proto__',
    ]);
    for (const item of buttons) {
      expect(item.querySelector('img')?.getAttribute('src')).toBe(
        '/icons/categories/generic-category.svg',
      );
    }
  });

  it('keeps illustrations decorative and subcategories text-only', () => {
    const fixture = createNavigation({ expandedCategoryId: '30' });
    const images = fixture.nativeElement.querySelectorAll('.all-products img, .category-button img') as
      NodeListOf<HTMLImageElement>;

    expect(images.length).toBe(4);
    for (const image of images) {
      expect(image.getAttribute('alt')).toBe('');
      expect(image.closest('.category-icon')?.getAttribute('aria-hidden')).toBe('true');
      expect(image.draggable).toBeFalse();
    }
    expect(button(fixture, 'Zestes').querySelector('.category-label')?.textContent?.trim()).toBe(
      'Zestes',
    );
    expect(fixture.nativeElement.querySelector('.subcategory-button img')).toBeNull();
  });

  it('serves all twelve safe SVG assets with a common viewBox', async () => {
    const files = [
      'all-products.svg',
      'grocery.svg',
      'beer.svg',
      'drinks.svg',
      'produce.svg',
      'spirits.svg',
      'wine.svg',
      'dairy.svg',
      'butcher.svg',
      'cleaning.svg',
      'charcuterie.svg',
      'generic-category.svg',
    ];

    for (const file of files) {
      const response = await fetch(`/icons/categories/${file}`);
      expect(response.ok).withContext(file).toBeTrue();
      expect(response.headers.get('content-type')).withContext(file).toContain('image/svg+xml');
      const source = await response.text();
      const svg = new DOMParser().parseFromString(source, 'image/svg+xml');
      const root = svg.documentElement;
      expect(root.localName).withContext(file).toBe('svg');
      expect(root.getAttribute('viewBox')).withContext(file).toBe('0 0 48 48');
      expect(svg.querySelector('parsererror, script, foreignObject, image, style')).withContext(file).toBeNull();
      expect(source).withContext(file).not.toMatch(/(?:xlink:)?href\s*=|\bon[a-z]+\s*=|data:/i);
    }
  });

  it('preserves the input order of categories and subcategories', () => {
    const fixture = createNavigation({ expandedCategoryId: '30' });

    expect(
      [...fixture.nativeElement.querySelectorAll('.category-button > .category-label')].map(
        (element) => element.textContent?.trim(),
      ),
    ).toEqual(['Zestes', 'Agrumes', 'Maraîchage']);
    expect(
      [...fixture.nativeElement.querySelectorAll('.subcategory-button')].map((element) =>
        element.textContent?.trim(),
      ),
    ).toEqual(['Zéphyr', 'Alizé', 'Mistral']);
  });

  it('reflects selected category and subcategory through classes and aria-current', () => {
    const fixture = createNavigation({
      expandedCategoryId: '30',
      selectedCategoryId: '30',
      selectedSubcategoryId: '302',
    });
    const category = button(fixture, 'Zestes');
    const subcategory = button(fixture, 'Alizé');

    expect(category.classList).toContain('selected');
    expect(category.getAttribute('aria-current')).toBeNull();
    expect(subcategory.classList).toContain('selected');
    expect(subcategory.getAttribute('aria-current')).toBe('page');

    fixture.componentRef.setInput('selectedSubcategoryId', null);
    fixture.detectChanges();
    expect(button(fixture, 'Zestes').getAttribute('aria-current')).toBe('page');
  });

  it('exposes expansion, unique controls and a decorative chevron', () => {
    const fixture = createNavigation({ expandedCategoryId: '30', navigationId: 'mobile' });
    const category = button(fixture, 'Zestes');
    const chevron = category.querySelector('.category-chevron') as HTMLElement;

    expect(category.getAttribute('aria-expanded')).toBe('true');
    expect(category.getAttribute('aria-controls')).toBe('subcategory-mobile-30');
    expect(fixture.nativeElement.querySelector('#subcategory-mobile-30')).toBeTruthy();
    expect(chevron.getAttribute('aria-hidden')).toBe('true');

    fixture.componentRef.setInput('navigationId', 'desktop');
    fixture.detectChanges();
    expect(button(fixture, 'Zestes').getAttribute('aria-controls')).toBe('subcategory-desktop-30');
    expect(fixture.nativeElement.querySelector('#subcategory-desktop-30')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('#subcategory-mobile-30')).toBeNull();
  });

  it('emits all category and subcategory selections without owning their state', () => {
    const fixture = createNavigation({ expandedCategoryId: '30' });
    let allSelections = 0;
    let selectedCategory: CatalogCategory | undefined;
    let selectedSubcategory: CatalogSubcategorySelection | undefined;
    fixture.componentInstance.allSelected.subscribe(() => allSelections++);
    fixture.componentInstance.categorySelected.subscribe((value) => (selectedCategory = value));
    fixture.componentInstance.subcategorySelected.subscribe(
      (value) => (selectedSubcategory = value),
    );

    button(fixture, 'Tous les produits').click();
    button(fixture, 'Zestes').click();
    button(fixture, 'Alizé').click();

    expect(allSelections).toBe(1);
    expect(selectedCategory).toEqual(categories[0]);
    expect(selectedSubcategory).toEqual({ categoryId: '30', subcategoryId: '302' });
    expect(fixture.componentInstance.expandedCategoryId()).toBe('30');
  });

  it('renders the loading status', () => {
    const fixture = createNavigation({ loading: true });
    const status = fixture.nativeElement.querySelector('[role="status"]') as HTMLElement;

    expect(status.textContent).toContain('Chargement…');
    expect(fixture.nativeElement.querySelector('.category-button')).toBeNull();
  });

  it('renders the public error and emits retryRequested', () => {
    const fixture = createNavigation({ hasError: true });
    let retries = 0;
    fixture.componentInstance.retryRequested.subscribe(() => retries++);
    const alert = fixture.nativeElement.querySelector('[role="alert"]') as HTMLElement;

    expect(alert.textContent).toContain('Impossible de charger les catégories.');
    button(fixture, 'Réessayer').click();
    expect(retries).toBe(1);
  });
});

const categories: readonly CatalogCategory[] = [
  {
    id: '30',
    name: 'Zestes',
    iconKey: 'grocery',
    subcategories: [
      { id: '301', name: 'Zéphyr' },
      { id: '302', name: 'Alizé' },
      { id: '303', name: 'Mistral' },
    ],
  },
  { id: '10', name: 'Agrumes', iconKey: 'produce', subcategories: [] },
  { id: '20', name: 'Maraîchage', iconKey: 'generic-category', subcategories: [] },
];

function createNavigation(
  options: {
    readonly categories?: readonly CatalogCategory[];
    readonly loading?: boolean;
    readonly hasError?: boolean;
    readonly selectedCategoryId?: string | null;
    readonly selectedSubcategoryId?: string | null;
    readonly expandedCategoryId?: string | null;
    readonly navigationId?: string;
  } = {},
): ComponentFixture<CatalogCategoryNavigation> {
  const fixture = TestBed.createComponent(CatalogCategoryNavigation);
  fixture.componentRef.setInput('categories', options.categories ?? categories);
  fixture.componentRef.setInput('loading', options.loading ?? false);
  fixture.componentRef.setInput('hasError', options.hasError ?? false);
  fixture.componentRef.setInput('selectedCategoryId', options.selectedCategoryId ?? null);
  fixture.componentRef.setInput('selectedSubcategoryId', options.selectedSubcategoryId ?? null);
  fixture.componentRef.setInput('expandedCategoryId', options.expandedCategoryId ?? null);
  fixture.componentRef.setInput('navigationId', options.navigationId ?? 'test');
  fixture.detectChanges();
  return fixture;
}

function button(
  fixture: ComponentFixture<CatalogCategoryNavigation>,
  text: string,
): HTMLButtonElement {
  const value = [...fixture.nativeElement.querySelectorAll('button')].find((candidate) =>
    candidate.textContent?.trim().includes(text),
  ) as HTMLButtonElement | undefined;
  if (!value) {
    throw new Error(`Bouton introuvable : ${text}`);
  }
  return value;
}
