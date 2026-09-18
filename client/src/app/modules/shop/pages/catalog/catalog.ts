import {
  AfterViewInit,
  Component,
  ElementRef,
  inject,
  OnDestroy,
  OnInit,
  signal,
  ViewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { Overlay } from '@angular/cdk/overlay';
import { MatInputModule } from '@angular/material/input';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatDrawer, MatSidenavModule } from '@angular/material/sidenav';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { CartState } from '../../state/cart-state';
import { CatalogState } from '../../state/catalog-state';
import { CatalogCategoryNavigation } from './category-navigation/category-navigation';
import { CatalogProductRow } from './product-row/product-row';

@Component({
  selector: 'app-catalog',
  imports: [
    CatalogCategoryNavigation,
    MatButtonModule,
    MatInputModule,
    MatProgressSpinnerModule,
    MatSidenavModule,
    CatalogProductRow,
    ShopHeader,
  ],
  templateUrl: './catalog.html',
  styleUrl: './catalog.scss',
})
export class CatalogPage implements OnInit, AfterViewInit, OnDestroy {
  readonly state = inject(CatalogState);
  readonly cart = inject(CartState);

  @ViewChild('loadMoreSentinel', { static: true })
  private readonly loadMoreSentinel?: ElementRef<HTMLElement>;

  @ViewChild('mobileCategoriesTrigger', { static: true, read: ElementRef })
  private readonly mobileCategoriesTrigger?: ElementRef<HTMLButtonElement>;

  private observer: IntersectionObserver | null = null;
  private readonly documentScroll = inject(Overlay).scrollStrategies.block();

  readonly searchInput = signal('');
  readonly expandedCategoryId = signal<string | null>(null);
  readonly displayedProducts = this.state.products;

  ngOnInit(): void {
    this.searchInput.set(this.state.searchQuery());
    this.expandedCategoryId.set(this.state.selectedCategoryId());
    this.state.initialize();
  }

  ngAfterViewInit(): void {
    if (!this.loadMoreSentinel || typeof IntersectionObserver === 'undefined') {
      return;
    }
    this.observer = new IntersectionObserver(
      ([entry]) => {
        if (
          entry?.isIntersecting &&
          this.state.hasMore() &&
          !this.state.initialLoading() &&
          !this.state.nextPageLoading()
        ) {
          this.state.loadNextPage();
        }
      },
      { rootMargin: '300px 0px' },
    );
    this.observer.observe(this.loadMoreSentinel.nativeElement);
  }

  ngOnDestroy(): void {
    this.observer?.disconnect();
    this.documentScroll.disable();
  }

  openMobileCategories(drawer: MatDrawer): void {
    this.documentScroll.enable();
    void drawer.open('mouse');
  }

  handleMobileCategoriesOpened(opened: boolean): void {
    if (opened) {
      this.documentScroll.enable();
    } else {
      this.documentScroll.disable();
      this.mobileCategoriesTrigger?.nativeElement.focus({ preventScroll: true });
    }
  }

  updateSearch(event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.searchInput.set(value);
    this.state.setSearchQuery(value);
  }

  clearSearch(): void {
    this.searchInput.set('');
    this.state.setSearchQuery('');
  }

  selectAll(drawer?: MatDrawer): void {
    this.state.selectCategory(null);
    void drawer?.close();
  }

  selectCategory(id: string, hasSubcategories = false, drawer?: MatDrawer): void {
    this.expandedCategoryId.update((current) => (current === id ? null : id));
    this.state.selectCategory(id);
    if (!hasSubcategories) {
      void drawer?.close();
    }
  }

  selectSubcategory(categoryId: string, id: string, drawer?: MatDrawer): void {
    this.expandedCategoryId.set(categoryId);
    this.state.selectSubcategory(id);
    void drawer?.close();
  }

  resetFilters(): void {
    this.searchInput.set('');
    this.state.resetFilters();
  }

  retryProducts(): void {
    if (this.state.products().length === 0) {
      this.state.loadInitialProducts();
    } else {
      this.state.loadNextPage();
    }
  }
}
