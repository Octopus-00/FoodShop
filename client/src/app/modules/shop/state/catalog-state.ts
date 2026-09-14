import { computed, DestroyRef, inject, Injectable, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { debounceTime, distinctUntilChanged, Subject } from 'rxjs';

import { CatalogApiService } from '../data-access/catalog-api.service';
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

@Injectable()
export class CatalogState {
  private readonly api = inject(CatalogApiService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly shopStatus = inject(ShopStatusService);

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

  private productGeneration = 0;
  private categoryGeneration = 0;
  private contextGeneration = 0;
  private sessionContextKey: string | null | undefined;
  private companyId: string | undefined;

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
    const total = canonicalTotal(this.totalValue());
    return total !== null && BigInt(this.productsValue().length) < total;
  });

  constructor() {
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
    this.reloadCategories();
    this.reloadProducts();
  }

  setSessionContext(sessionKey: string | null, companyId: string | null): void {
    const nextCompanyId = companyId ?? undefined;
    const nextContextKey = sessionKey === null ? null : `${sessionKey}\u0000${nextCompanyId ?? ''}`;
    if (this.sessionContextKey === nextContextKey) {
      return;
    }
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
    const generation = ++this.categoryGeneration;
    this.categoriesLoadingValue.set(true);
    this.categoriesErrorValue.set(null);
    this.api
      .getCategories(this.companyId)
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
    if (canonicalTotal(response.total) !== null) {
      return true;
    }
    this.productsErrorValue.set(new Error(INVALID_TOTAL_ERROR));
    return false;
  }

  private handleShopClosed(error: unknown): void {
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
