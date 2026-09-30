import { Component, computed, inject, input, output, signal } from '@angular/core';
import { Dialog, DialogRef } from '@angular/cdk/dialog';

import { FormatService } from '../../../../../core/i18n/format.service';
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

/**
 * Ligne de présentation enrichie d'un produit : elle dérive libellés, prix,
 * commandabilité et image, puis réémet la quantité sans devenir propriétaire du panier.
 */
@Component({
  selector: 'article[appCatalogProductRow]',
  imports: [QuantityInput],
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
  private viewerRef: DialogRef<void, ProductImageViewer> | null = null;

  readonly product = input.required<CatalogProduct>();
  readonly quantity = input.required<string>();
  readonly quantityChanged = output<string>();
  private readonly thumbnailState = signal<{
    readonly productId: string;
    readonly imageUrl: string;
    readonly status: 'loaded' | 'error';
  } | null>(null);

  readonly imageStatus = computed<'loading' | 'loaded' | 'error'>(() => {
    // Associer l'état à l'ID et à l'URL empêche une erreur d'une ancienne input
    // de contaminer le produit suivant lorsque Angular réutilise le composant.
    const product = this.product();
    const state = this.thumbnailState();
    return state?.productId === product.id && state.imageUrl === product.imageUrl
      ? state.status
      : 'loading';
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
  readonly promotionOffer = computed(() => promotionOfferView(this.product(), this.format));
  readonly quantityTarget = computed<QuantityTarget>(() => ({
    // QuantityInput ne reçoit que le contrat minimal nécessaire à sa validation.
    id: this.product().id,
    name: this.product().name,
    unit: this.product().unit,
    enabled: this.orderable(),
  }));

  markImageLoaded(): void {
    this.setThumbnailStatus('loaded');
  }

  markImageError(): void {
    this.setThumbnailStatus('error');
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
        data: { imageUrl: product.imageUrl, productName: product.name },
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

  private setThumbnailStatus(status: 'loaded' | 'error'): void {
    const product = this.product();
    this.thumbnailState.set({ productId: product.id, imageUrl: product.imageUrl, status });
  }
}

function catalogPackageWeight(product: CatalogProduct): string | null {
  if (product.unit !== 'KG') return product.weightKg;
  const weight = packageWeightMilliKg(product.weightKg);
  return weight === null ? null : formatMilliValue(weight);
}

function promotionOfferView(product: CatalogProduct, format: FormatService): CatalogPromotionOfferView | null {
  // L'offre à seuil décrit un prix futur selon la quantité ; elle ne remplace pas
  // silencieusement le prix effectif reçu pour la quantité courante.
  const offer = product.promotionOffer;
  if (!offer || !['KG', 'PIECE', 'COLIS', 'BOUTEILLE'].includes(product.unit)) return null;
  const minimumLabel = thresholdQuantityLabel(product.unit, offer.minimumQuantity, format);
  const priceUnit = format.unitLabel(product.unit);
  const oldPrice = `${format.formatCurrency(product.price.normalNetCents)} / ${priceUnit}`;
  const newPrice = `${format.formatCurrency(offer.finalNetCents)} / ${priceUnit}`;
  return {
    minimumLabel,
    oldPrice,
    newPrice,
    accessibleLabel:
      `Dès ${accessibleThresholdLabel(product.unit, offer.minimumQuantity, format)}, ` +
      `ancien prix ${format.formatCurrency(product.price.normalNetCents)} par ${format.unitLabel(product.unit)}, ` +
      `nouveau prix ${format.formatCurrency(offer.finalNetCents)} par ${format.unitLabel(product.unit)}.`,
  };
}

function thresholdQuantityLabel(
  unit: CatalogProductUnit,
  minimum: number,
  format: FormatService,
): string {
  if (unit === 'KG') return `${format.formatNumber(minimum)} cond.`;
  return format.formatQuantity(String(minimum), unit);
}

function accessibleThresholdLabel(
  unit: CatalogProductUnit,
  minimum: number,
  format: FormatService,
): string {
  if (unit === 'KG') {
    return `${format.formatNumber(minimum)} ${minimum === 1 ? 'conditionnement' : 'conditionnements'}`;
  }
  return thresholdQuantityLabel(unit, minimum, format);
}
