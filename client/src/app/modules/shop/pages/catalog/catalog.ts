import {
  AfterViewInit,
  Component,
  computed,
  ElementRef,
  inject,
  OnDestroy,
  OnInit,
  signal,
  ViewChild,
} from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { MatButtonModule } from '@angular/material/button';
import { MatInputModule } from '@angular/material/input';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatDrawer, MatSidenavModule } from '@angular/material/sidenav';
import { Router, RouterLink } from '@angular/router';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { SessionState } from '../../../../core/session/session-state';
import { QuantityInput } from '../../components/quantity-input/quantity-input';
import { QuantityTarget } from '../../models/cart.models';
import { CatalogProduct, CatalogProductUnit } from '../../models/catalog.models';
import { formatCHF, unitLabel } from '../../models/shop-formatters';
import { CartSessionCoordinator } from '../../state/cart-session-coordinator';
import { CartState } from '../../state/cart-state';
import { CatalogState } from '../../state/catalog-state';

interface CatalogProductView {
  readonly product: CatalogProduct;
  readonly normalGross: string;
  readonly effectiveGross: string;
  readonly effectiveNet: string;
  readonly unit: string;
  readonly commercialMetadata: string | null;
}

@Component({
  selector: 'app-catalog',
  imports: [
    NgTemplateOutlet,
    MatButtonModule,
    MatInputModule,
    MatProgressSpinnerModule,
    MatSidenavModule,
    QuantityInput,
    RouterLink,
  ],
  templateUrl: './catalog.html',
  styleUrl: './catalog.scss',
})
export class CatalogPage implements OnInit, AfterViewInit, OnDestroy {
  readonly state = inject(CatalogState);
  readonly cart = inject(CartState);
  private readonly cartSession = inject(CartSessionCoordinator);
  private readonly authSession = inject(AuthSessionCoordinator);
  private readonly session = inject(SessionState);
  private readonly router = inject(Router);

  @ViewChild('loadMoreSentinel', { static: true })
  private readonly loadMoreSentinel?: ElementRef<HTMLElement>;

  private observer: IntersectionObserver | null = null;

  readonly logoutPending = signal(false);
  readonly logoutError = signal<string | null>(null);
  readonly searchInput = signal('');
  readonly expandedCategoryId = signal<string | null>(null);
  readonly isIndividual = computed(
    () =>
      this.session.identity()?.role === 'USER' &&
      this.session.identity()?.customerType === 'INDIVIDUAL',
  );
  readonly displayedProducts = computed<readonly CatalogProductView[]>(() =>
    this.state.products().map((product) => ({
      product,
      normalGross: formatCHF(product.price.normalGrossCents),
      effectiveGross: formatCHF(product.price.effectiveGrossCents),
      effectiveNet: formatCHF(product.price.effectiveNetCents),
      unit: unitLabel(product.unit),
      commercialMetadata: commercialMetadata(product),
    })),
  );

  ngOnInit(): void {
    this.cartSession.synchronize();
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

  selectCategory(id: string): void {
    this.expandedCategoryId.update((current) => (current === id ? null : id));
    this.state.selectCategory(id);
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

  hideBrokenImage(event: Event): void {
    (event.target as HTMLImageElement).hidden = true;
  }

  quantityTarget(product: CatalogProduct): QuantityTarget {
    return { id: product.id, name: product.name, enabled: product.available };
  }

  logout(): void {
    if (this.logoutPending()) {
      return;
    }
    this.logoutPending.set(true);
    this.logoutError.set(null);
    this.authSession.logout().subscribe({
      next: () => {
        this.cartSession.detachUser();
        void this.router.navigateByUrl('/login').then((navigated) => {
          if (!navigated) {
            this.logoutError.set(
              'Déconnexion effectuée. Impossible d’afficher la page de connexion.',
            );
          }
        });
      },
      error: () => {
        this.logoutPending.set(false);
        this.logoutError.set('Impossible de vous déconnecter. Réessayez.');
      },
    });
  }
}

function commercialMetadata(product: CatalogProduct): string | null {
  if (product.unitContentValue && product.unitContentUnit) {
    return `${product.unitContentValue} ${unitLabel(product.unitContentUnit)}`;
  }
  if (product.unitQuantity) {
    return `${product.unitQuantity} ${unitLabel(product.unit)}`;
  }
  return null;
}
