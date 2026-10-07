import { Component, computed, inject, input, output, signal } from '@angular/core';
import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';

import { FormatService } from '../../../../../core/i18n/format.service';
import { LocaleService } from '../../../../../core/i18n/locale.service';
import { QuantityTarget } from '../../../models/cart.models';
import { CatalogProduct, CatalogProductUnit } from '../../../models/catalog.models';
import {
  formatMilliValue,
  isOrderablePackage,
  packageWeightMilliKg,
} from '../../../models/package-v2';
import { QuantityInput } from '../../../shared/quantity-input/quantity-input';
import {
  ProductImageViewer,
  ProductImageViewerData,
} from '../product-image-viewer/product-image-viewer';

interface CatalogPromotionOfferView {
  readonly minimumLabel: string;
  readonly oldPrice: string;
  readonly newPrice: string;
  readonly accessibleLabel: string;
}

interface ProductImageRequest {
  readonly key: string;
  readonly productId: string;
  readonly displayUrl: string;
}

/**
 * Ligne de présentation enrichie d'un produit : elle dérive libellés, prix,
 * commandabilité et image, puis réémet la quantité sans devenir propriétaire du panier.
 */
@Component({
  selector: 'article[appCatalogProductRow]',
  imports: [QuantityInput, TranslocoPipe],
  templateUrl: './product-row.html',
  styleUrl: './product-row.scss',
  host: {
    class: 'product-row',
    '[class.product-unavailable]': '!orderable()',
  },
})
export class CatalogProductRow {
  private readonly dialog = inject(Dialog);
  private readonly format = inject(FormatService);
  private readonly locale = inject(LocaleService);
  private readonly transloco = inject(TranslocoService);
  private viewerRef: DialogRef<void, ProductImageViewer> | null = null;

  readonly product = input.required<CatalogProduct>();
  readonly quantity = input.required<string>();
  readonly quantityChanged = output<string>();
  private readonly thumbnailState = signal<{
    readonly productId: string;
    readonly displayUrl: string;
    readonly status: 'loaded' | 'error';
  } | null>(null);

  readonly imageStatus = computed<'loading' | 'loaded' | 'error'>(() => {
    // Associer l'état à l'ID et à l'URL empêche une erreur d'une ancienne input
    // de contaminer le produit suivant lorsque Angular réutilise le composant.
    const product = this.product();
    const displayUrl = product.thumbnailUrl ?? product.imageUrl;
    const state = this.thumbnailState();
    return state?.productId === product.id && state.displayUrl === displayUrl
      ? state.status
      : 'loading';
  });
  readonly imageRequests = computed<readonly ProductImageRequest[]>(() => {
    const product = this.product();
    // Une miniature absente dans un ancien état API retombe une seule fois sur
    // l'original. Une erreur réseau ne déclenche pas de nouvelle requête en boucle.
    const displayUrl = product.thumbnailUrl ?? product.imageUrl;
    return [
      {
        key: JSON.stringify([product.id, displayUrl]),
        productId: product.id,
        displayUrl,
      },
    ];
  });

  readonly normalNet = computed(() => this.format.formatCurrency(this.product().price.normalNetCents));
  readonly effectiveNet = computed(() => this.format.formatCurrency(this.product().price.effectiveNetCents));
  readonly unit = computed(() => this.format.unitLabel(this.product().unit));
  readonly orderable = computed(
    // La visibilité ne suffit pas : Package V2 et le poids KG conditionnent la saisie locale.
    () =>
      this.product().available &&
      isOrderablePackage(this.product().unit, this.product().weightKg),
  );
  readonly priceUnit = computed(() => this.format.unitLabel(this.product().unit));
  readonly packageWeight = computed(() => {
    const weight = catalogPackageWeight(this.product());
    return weight === null ? null : this.format.formatQuantity(weight, 'KG');
  });
  readonly vatRate = computed(() => this.format.formatPercent(this.product().price.vatRate));
  readonly promotionOffer = computed(() => {
    this.locale.activeLanguage();
    return promotionOfferView(this.product(), this.format, this.transloco);
  });
  readonly quantityTarget = computed<QuantityTarget>(() => ({
    // QuantityInput ne reçoit que le contrat minimal nécessaire à sa validation.
    id: this.product().id,
    name: this.product().name,
    unit: this.product().unit,
    enabled: this.orderable(),
  }));

  markImageLoaded(productId: string, displayUrl: string): void {
    this.setThumbnailStatus('loaded', productId, displayUrl);
  }

  markImageError(productId: string, displayUrl: string): void {
    this.setThumbnailStatus('error', productId, displayUrl);
  }

  openImage(): void {
    const product = this.product();
    if (!product.hasImage || this.imageStatus() !== 'loaded' || this.viewerRef !== null) {
      return;
    }
    // Une seule dialog est ouverte par ligne ; CDK prend en charge backdrop, focus,
    // Escape et restauration du focus à partir de cette configuration.
    const ref = this.dialog.open<void, ProductImageViewerData, ProductImageViewer>(
      ProductImageViewer,
      {
        data: {
          productId: product.id,
          name: product.name,
          thumbnailUrl: product.thumbnailUrl ?? null,
          imageUrl: product.imageUrl || null,
        },
        role: 'dialog',
        ariaModal: true,
        ariaLabelledBy: 'product-image-viewer-title',
        hasBackdrop: true,
        disableClose: false,
        autoFocus: 'first-tabbable',
        restoreFocus: true,
        width: 'calc(100vw - 2rem)',
        maxWidth: '72rem',
        maxHeight: 'calc(100dvh - 2rem)',
      },
    );
    this.viewerRef = ref;
    ref.closed.subscribe(() => {
      if (this.viewerRef === ref) {
        this.viewerRef = null;
      }
    });
  }

  private setThumbnailStatus(status: 'loaded' | 'error', productId: string, displayUrl: string): void {
    const product = this.product();
    if (product.id !== productId || (product.thumbnailUrl ?? product.imageUrl) !== displayUrl) return;
    this.thumbnailState.set({ productId, displayUrl, status });
  }
}

function catalogPackageWeight(product: CatalogProduct): string | null {
  if (product.unit !== 'KG') return product.weightKg;
  const weight = packageWeightMilliKg(product.weightKg);
  return weight === null ? null : formatMilliValue(weight);
}

function promotionOfferView(
  product: CatalogProduct,
  format: FormatService,
  transloco: TranslocoService,
): CatalogPromotionOfferView | null {
  // L'offre à seuil décrit un prix futur selon la quantité ; elle ne remplace pas
  // silencieusement le prix effectif reçu pour la quantité courante.
  const offer = product.promotionOffer;
  if (!offer || !['KG', 'PIECE', 'COLIS', 'BOUTEILLE'].includes(product.unit)) return null;
  const minimumLabel = thresholdQuantityLabel(product.unit, offer.minimumQuantity, format, transloco);
  const priceUnit = format.unitLabel(product.unit);
  const oldPrice = `${format.formatCurrency(product.price.normalNetCents)} / ${priceUnit}`;
  const newPrice = `${format.formatCurrency(offer.finalNetCents)} / ${priceUnit}`;
  const threshold = accessibleThresholdLabel(product.unit, offer.minimumQuantity, format, transloco);
  return {
    minimumLabel,
    oldPrice,
    newPrice,
    accessibleLabel: transloco.translate('shop.catalog.promotion.accessible', {
      threshold,
      oldPrice: format.formatCurrency(product.price.normalNetCents),
      newPrice: format.formatCurrency(offer.finalNetCents),
      unit: format.unitLabel(product.unit),
    }),
  };
}

function thresholdQuantityLabel(
  unit: CatalogProductUnit,
  minimum: number,
  format: FormatService,
  transloco: TranslocoService,
): string {
  if (unit === 'KG') {
    return `${format.formatNumber(minimum)} ${transloco.translate('shop.catalog.promotion.packageAbbreviation')}`;
  }
  return format.formatQuantity(String(minimum), unit);
}

function accessibleThresholdLabel(
  unit: CatalogProductUnit,
  minimum: number,
  format: FormatService,
  transloco: TranslocoService,
): string {
  if (unit === 'KG') {
    const packageLabel = transloco.translate(
      minimum === 1 ? 'shop.catalog.product.packageOne' : 'shop.catalog.product.packageOther',
    );
    return `${format.formatNumber(minimum)} ${packageLabel}`;
  }
  return thresholdQuantityLabel(unit, minimum, format, transloco);
}
