import { computed, DestroyRef, effect, inject, Injectable, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { debounceTime, distinctUntilChanged, Subject } from 'rxjs';

import { CatalogApiService } from '../data-access/catalog-api.service';
import { LocaleService } from '../../../core/i18n/locale.service';
import { SupportedLanguage } from '../../../core/i18n/supported-languages';
import { ShopStatusService } from '../shell/shop-status';
import {
  CatalogCategory,
  CatalogProduct,
  CatalogProductPage,
  CatalogProductQuery,
} from '../models/catalog.models';

const CATALOG_PAGE_SIZE = 40;
const SEARCH_DEBOUNCE_MS = 250;
const INVALID_TOTAL_ERROR = 'La réponse du catalogue est invalide.';

interface SearchChange {
  readonly query: string;
  readonly contextGeneration: number;
}

/**
 * Feature state de la branche Catalogue : il centralise taxonomie, filtres,
 * résultats, pagination et concurrence HTTP. Son instance suit la route Shop et
 * ne constitue donc pas un store global pour toute l'application.
 */
@Injectable()
export class CatalogState {
  private readonly api = inject(CatalogApiService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly shopStatus = inject(ShopStatusService);
  private readonly locale = inject(LocaleService);

  // Les signaux privés sont les sources modifiables ; les vues publiques plus bas
  // empêchent les composants de contourner les transitions du feature state.
  private readonly categoriesValue = signal<readonly CatalogCategory[]>([]);
  private readonly categoriesLoadingValue = signal(false);
  private readonly categoriesLoadedValue = signal(false);
  private readonly categoriesErrorValue = signal<unknown | null>(null);
  private readonly selectedCategoryIdValue = signal<string | null>(null);
  private readonly selectedSubcategoryIdValue = signal<string | null>(null);
  private readonly searchQueryValue = signal('');
  private readonly productsValue = signal<readonly CatalogProduct[]>([]);
  private readonly currentPageValue = signal(0);
  private readonly totalValue = signal('0');
  private readonly initialLoadingValue = signal(false);
  private readonly nextPageLoadingValue = signal(false);
  private readonly productsErrorValue = signal<unknown | null>(null);
  private readonly searchChanges = new Subject<SearchChange>();

  // Chaque famille de requêtes possède une génération. Une réponse ne peut
  // modifier l'état que si elle appartient encore au contexte qui l'a lancée.
  private productGeneration = 0;
  private categoryGeneration = 0;
  private contextGeneration = 0;
  private sessionContextKey: string | null | undefined;
  private companyId: string | undefined;
  private categoriesLanguage: SupportedLanguage | null = null;
  private initialized = false;

  readonly categories = this.categoriesValue.asReadonly();
  readonly categoriesLoading = this.categoriesLoadingValue.asReadonly();
  readonly categoriesLoaded = this.categoriesLoadedValue.asReadonly();
  readonly categoriesError = this.categoriesErrorValue.asReadonly();
  readonly selectedCategoryId = this.selectedCategoryIdValue.asReadonly();
  readonly selectedSubcategoryId = this.selectedSubcategoryIdValue.asReadonly();
  readonly searchQuery = this.searchQueryValue.asReadonly();
  readonly products = this.productsValue.asReadonly();
  readonly currentPage = this.currentPageValue.asReadonly();
  readonly total = this.totalValue.asReadonly();
  readonly initialLoading = this.initialLoadingValue.asReadonly();
  readonly nextPageLoading = this.nextPageLoadingValue.asReadonly();
  readonly productsError = this.productsErrorValue.asReadonly();
  readonly hasMore = computed(() => {
    // Le total reste une chaîne exacte : BigInt évite de perdre un grand entier API.
    const total = canonicalTotal(this.totalValue());
    return total !== null && BigInt(this.productsValue().length) < total;
  });

  constructor() {
    effect(() => {
      const language = this.locale.activeLanguage();
      if (language === this.categoriesLanguage) {
        return;
      }
      this.categoriesLanguage = language;
      if (this.initialized) {
        // La langue ne change que la projection taxonomique. Les produits, le
        // panier et les filtres restent donc intacts pendant ce rechargement.
        this.reloadCategories();
      }
    });
    // Le champ reste réactif immédiatement dans la page, tandis que les lectures
    // HTTP attendent 250 ms et ignorent les valeurs identiques. La génération de
    // contexte empêche une recherche encore en attente de survivre à un logout.
    this.searchChanges
      .pipe(debounceTime(SEARCH_DEBOUNCE_MS), distinctUntilChanged(), takeUntilDestroyed(this.destroyRef))
      .subscribe(({ query, contextGeneration }) => {
        if (contextGeneration !== this.contextGeneration) {
          return;
        }
        if (query === this.searchQueryValue()) {
          return;
        }
        this.searchQueryValue.set(query);
        this.reloadProducts();
      });
  }

  initialize(): void {
    // Taxonomie et première page sont indépendantes et peuvent démarrer ensemble.
    this.initialized = true;
    this.categoriesLanguage = this.locale.activeLanguage();
    this.reloadCategories();
    this.reloadProducts();
  }

  setSessionContext(sessionKey: string | null, companyId: string | null): void {
    const nextCompanyId = companyId ?? undefined;
    const nextContextKey = sessionKey === null ? null : `${sessionKey}\u0000${nextCompanyId ?? ''}`;
    if (this.sessionContextKey === nextContextKey) {
      return;
    }
    // Changer d'identité ou de Company change l'audience du catalogue : les filtres,
    // résultats et requêtes de l'ancien contexte sont tous invalidés.
    this.sessionContextKey = nextContextKey;
    this.companyId = nextCompanyId;
    this.contextGeneration++;
    this.productGeneration++;
    this.categoryGeneration++;
    this.categoriesValue.set([]);
    this.categoriesLoadedValue.set(false);
    this.categoriesLoadingValue.set(false);
    this.categoriesErrorValue.set(null);
    this.selectedCategoryIdValue.set(null);
    this.selectedSubcategoryIdValue.set(null);
    this.searchQueryValue.set('');
    this.productsValue.set([]);
    this.currentPageValue.set(0);
    this.totalValue.set('0');
    this.initialLoadingValue.set(false);
    this.nextPageLoadingValue.set(false);
    this.productsErrorValue.set(null);
  }

  loadCategories(): void {
    if (this.categoriesLoadingValue() || this.categoriesLoadedValue()) {
      return;
    }
    // Une ancienne réponse, succès comme erreur, ne doit pas remplacer la
    // taxonomie du contexte courant.
    const generation = ++this.categoryGeneration;
    this.categoriesLoadingValue.set(true);
    this.categoriesErrorValue.set(null);
    this.api
      .getCategories(this.categoriesLanguage ?? this.locale.activeLanguage(), this.companyId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (categories) => {
          if (generation !== this.categoryGeneration) {
            return;
          }
          this.categoriesValue.set(categories);
          this.categoriesLoadedValue.set(true);
          this.categoriesLoadingValue.set(false);
        },
        error: (error: unknown) => {
          if (generation !== this.categoryGeneration) {
            return;
          }
          this.handleShopClosed(error);
          this.categoriesErrorValue.set(error);
          this.categoriesLoadingValue.set(false);
        },
      });
  }

  loadInitialProducts(): void {
    if (this.initialLoadingValue()) {
      return;
    }
    this.reloadProducts();
  }

  loadNextPage(): void {
    // La première page remplace la liste ; une page suivante conserve les produits
    // visibles et une seule requête d'append peut être active à la fois.
    if (
      this.initialLoadingValue() ||
      this.nextPageLoadingValue() ||
      this.currentPageValue() < 1 ||
      !this.hasMore()
    ) {
      return;
    }
    const generation = this.productGeneration;
    const page = this.currentPageValue() + 1;
    this.nextPageLoadingValue.set(true);
    this.productsErrorValue.set(null);
    this.api
      .getProducts(this.productQuery(page))
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (response) => {
          // Si un filtre a relancé la page 1 entre-temps, cette page est obsolète.
          if (generation !== this.productGeneration) {
            return;
          }
          if (!this.acceptTotal(response)) {
            this.nextPageLoadingValue.set(false);
            return;
          }
          this.productsValue.update((current) => appendUniqueProducts(current, response.items));
          this.currentPageValue.set(response.page);
          this.totalValue.set(response.total);
          this.nextPageLoadingValue.set(false);
        },
        error: (error: unknown) => {
          if (generation !== this.productGeneration) {
            return;
          }
          this.handleShopClosed(error);
          this.productsErrorValue.set(error);
          this.nextPageLoadingValue.set(false);
        },
      });
  }

  selectCategory(id: string | null): void {
    if (id === this.selectedCategoryIdValue() && this.selectedSubcategoryIdValue() === null) {
      if (id === null) {
        this.reloadProducts();
      }
      return;
    }
    // Une sous-catégorie appartient à la catégorie précédente : elle est donc
    // remise à zéro avant de reconstruire la première page.
    this.selectedCategoryIdValue.set(id);
    this.selectedSubcategoryIdValue.set(null);
    this.reloadProducts();
  }

  selectSubcategory(id: string | null): void {
    if (id === this.selectedSubcategoryIdValue()) {
      return;
    }
    this.selectedSubcategoryIdValue.set(id);
    this.reloadProducts();
  }

  setSearchQuery(query: string): void {
    this.searchChanges.next({ query, contextGeneration: this.contextGeneration });
  }

  resetFilters(): void {
    if (
      this.selectedCategoryIdValue() === null &&
      this.selectedSubcategoryIdValue() === null &&
      this.searchQueryValue() === ''
    ) {
      return;
    }
    this.selectedCategoryIdValue.set(null);
    this.selectedSubcategoryIdValue.set(null);
    this.searchQueryValue.set('');
    this.reloadProducts();
  }

  private reloadProducts(): void {
    // Incrémenter avant l'appel rend aussitôt obsolètes les succès et erreurs des
    // requêtes précédentes. Un rechargement repart toujours d'une liste vide/page 1.
    const generation = ++this.productGeneration;
    this.productsValue.set([]);
    this.currentPageValue.set(0);
    this.totalValue.set('0');
    this.productsErrorValue.set(null);
    this.nextPageLoadingValue.set(false);
    this.initialLoadingValue.set(true);
    this.api
      .getProducts(this.productQuery(1))
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (response) => {
          if (generation !== this.productGeneration) {
            return;
          }
          if (!this.acceptTotal(response)) {
            this.initialLoadingValue.set(false);
            return;
          }
          this.productsValue.set(appendUniqueProducts([], response.items));
          this.currentPageValue.set(response.page);
          this.totalValue.set(response.total);
          this.initialLoadingValue.set(false);
        },
        error: (error: unknown) => {
          if (generation !== this.productGeneration) {
            return;
          }
          this.handleShopClosed(error);
          this.productsErrorValue.set(error);
          this.initialLoadingValue.set(false);
        },
      });
  }

  private reloadCategories(): void {
    this.categoryGeneration++;
    this.categoriesValue.set([]);
    this.categoriesLoadedValue.set(false);
    this.categoriesLoadingValue.set(false);
    this.categoriesErrorValue.set(null);
    this.loadCategories();
  }

  private productQuery(page: number): CatalogProductQuery {
    // Les champs absents restent `undefined` afin que le service omette leurs query params.
    return {
      ...(this.companyId === undefined ? {} : { companyId: this.companyId }),
      categoryId: this.selectedCategoryIdValue() ?? undefined,
      subcategoryId: this.selectedSubcategoryIdValue() ?? undefined,
      query: this.searchQueryValue() || undefined,
      page,
      limit: CATALOG_PAGE_SIZE,
    };
  }

  private acceptTotal(response: CatalogProductPage): boolean {
    // Un total non canonique rendrait `hasMore` et l'infinite loading non fiables.
    if (canonicalTotal(response.total) !== null) {
      return true;
    }
    this.productsErrorValue.set(new Error(INVALID_TOTAL_ERROR));
    return false;
  }

  private handleShopClosed(error: unknown): void {
    // CatalogState ne gère pas tout le statut Shop : il transmet seulement le code
    // autoritaire qui doit refermer la gate Company.
    if (
      typeof error === 'object' &&
      error !== null &&
      'status' in error &&
      error.status === 409 &&
      'error' in error &&
      typeof error.error === 'object' &&
      error.error !== null &&
      'error' in error.error &&
      typeof error.error.error === 'object' &&
      error.error.error !== null &&
      'code' in error.error.error &&
      error.error.error.code === 'company_shop_closed'
    ) {
      this.shopStatus.markClosed();
    }
  }
}

function canonicalTotal(value: string): bigint | null {
  if (!/^(0|[1-9][0-9]*)$/.test(value)) {
    return null;
  }
  try {
    return BigInt(value);
  } catch {
    return null;
  }
}

function appendUniqueProducts(
  current: readonly CatalogProduct[],
  incoming: readonly CatalogProduct[],
): readonly CatalogProduct[] {
  // L'API fixe l'ordre ; la déduplication conserve donc la première occurrence
  // plutôt que de trier ou remplacer silencieusement un produit déjà affiché.
  const ids = new Set(current.map((product) => product.id));
  const result = [...current];
  for (const product of incoming) {
    if (!ids.has(product.id)) {
      ids.add(product.id);
      result.push(product);
    }
  }
  return result;
}
