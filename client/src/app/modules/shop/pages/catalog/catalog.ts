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
import { MatButtonModule } from '@angular/material/button';
import { Overlay } from '@angular/cdk/overlay';
import { MatInputModule } from '@angular/material/input';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatDrawer, MatSidenavModule } from '@angular/material/sidenav';
import { QuantityInput } from '../../shared/quantity-input/quantity-input';
import { QuantityTarget } from '../../models/cart.models';
import { CatalogProduct, CatalogProductUnit } from '../../models/catalog.models';
import {
  formatMilliValue,
  isOrderablePackage,
  packageWeightMilliKg,
  priceUnitLabel,
} from '../../models/package-v2';
import { formatCHF, unitLabel } from '../../shared/shop-formatters';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { CartState } from '../../state/cart-state';
import { CatalogState } from '../../state/catalog-state';
import { CatalogCategoryNavigation } from './category-navigation/category-navigation';

interface CatalogProductView {
  readonly product: CatalogProduct;
  readonly normalNet: string;
  readonly effectiveNet: string;
  readonly unit: string;
  readonly commercialMetadata: string | null;
  readonly orderable: boolean;
  readonly priceUnit: string;
  readonly packageWeight: string | null;
	readonly promotionOffer: CatalogPromotionOfferView | null;
}

interface CatalogPromotionOfferView {
	readonly minimumLabel: string;
	readonly oldPrice: string;
	readonly newPrice: string;
	readonly accessibleLabel: string;
}

@Component({
  selector: 'app-catalog',
  imports: [
    CatalogCategoryNavigation,
    MatButtonModule,
    MatInputModule,
    MatProgressSpinnerModule,
    MatSidenavModule,
    QuantityInput,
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
  readonly displayedProducts = computed<readonly CatalogProductView[]>(() =>
    this.state.products().map((product) => ({
      product,
      normalNet: formatCHF(product.price.normalNetCents),
      effectiveNet: formatCHF(product.price.effectiveNetCents),
      unit: unitLabel(product.unit),
      commercialMetadata: commercialMetadata(product),
      orderable: product.available && isOrderablePackage(product.unit, product.weightKg),
      priceUnit: priceUnitLabel(product.unit),
      packageWeight: catalogPackageWeight(product),
			promotionOffer: promotionOfferView(product),
    })),
  );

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

  hideBrokenImage(event: Event): void {
    (event.target as HTMLImageElement).hidden = true;
  }

  quantityTarget(product: CatalogProduct): QuantityTarget {
    return {
      id: product.id,
      name: product.name,
      unit: product.unit,
      enabled: product.available && isOrderablePackage(product.unit, product.weightKg),
    };
  }

}

function catalogPackageWeight(product: CatalogProduct): string | null {
  if (product.unit !== 'KG') return product.weightKg;
  const weight = packageWeightMilliKg(product.weightKg);
  return weight === null ? null : formatMilliValue(weight);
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

function promotionOfferView(product: CatalogProduct): CatalogPromotionOfferView | null {
	const offer = product.promotionOffer;
	if (!offer || !['KG', 'PIECE', 'COLIS', 'BOUTEILLE'].includes(product.unit)) return null;
	const minimumLabel = thresholdQuantityLabel(product.unit, offer.minimumQuantity);
	const priceUnit = priceUnitLabel(product.unit);
	const oldPrice = `${formatCHF(product.price.normalNetCents)} / ${priceUnit}`;
	const newPrice = `${formatCHF(offer.finalNetCents)} / ${priceUnit}`;
	return {
		minimumLabel,
		oldPrice,
		newPrice,
		accessibleLabel: `Dès ${accessibleThresholdLabel(product.unit, offer.minimumQuantity)}, ancien prix ${formatCHF(product.price.normalNetCents)} par ${accessiblePriceUnit(product.unit)}, nouveau prix ${formatCHF(offer.finalNetCents)} par ${accessiblePriceUnit(product.unit)}.`,
	};
}

function thresholdQuantityLabel(unit: CatalogProductUnit, minimum: number): string {
	if (unit === 'KG') return `${minimum} cond.`;
	if (unit === 'PIECE') return `${minimum} ${minimum === 1 ? 'pièce' : 'pièces'}`;
	if (unit === 'BOUTEILLE') return `${minimum} ${minimum === 1 ? 'bouteille' : 'bouteilles'}`;
	return `${minimum} colis`;
}

function accessibleThresholdLabel(unit: CatalogProductUnit, minimum: number): string {
	if (unit === 'KG') return `${minimum} ${minimum === 1 ? 'conditionnement' : 'conditionnements'}`;
	return thresholdQuantityLabel(unit, minimum);
}

function accessiblePriceUnit(unit: CatalogProductUnit): string {
	if (unit === 'KG') return 'kilogramme';
	if (unit === 'PIECE') return 'pièce';
	if (unit === 'BOUTEILLE') return 'bouteille';
	return 'colis';
}
