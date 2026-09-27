import { Component, computed, inject, input, output, signal } from '@angular/core';
import { Dialog, DialogRef } from '@angular/cdk/dialog';

import { QuantityTarget } from '../../../models/cart.models';
import { CatalogProduct, CatalogProductUnit } from '../../../models/catalog.models';
import {
  formatMilliValue,
  isOrderablePackage,
  packageWeightMilliKg,
  priceUnitLabel,
} from '../../../models/package-v2';
import { QuantityInput } from '../../../shared/quantity-input/quantity-input';
import { formatCHF, unitLabel } from '../../../shared/shop-formatters';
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

  readonly normalNet = computed(() => formatCHF(this.product().price.normalNetCents));
  readonly effectiveNet = computed(() => formatCHF(this.product().price.effectiveNetCents));
  readonly unit = computed(() => unitLabel(this.product().unit));
  readonly orderable = computed(
    // La visibilité ne suffit pas : Package V2 et le poids KG conditionnent la saisie locale.
    () =>
      this.product().available &&
      isOrderablePackage(this.product().unit, this.product().weightKg),
  );
  readonly priceUnit = computed(() => priceUnitLabel(this.product().unit));
  readonly packageWeight = computed(() => catalogPackageWeight(this.product()));
  readonly promotionOffer = computed(() => promotionOfferView(this.product()));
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

function promotionOfferView(product: CatalogProduct): CatalogPromotionOfferView | null {
  // L'offre à seuil décrit un prix futur selon la quantité ; elle ne remplace pas
  // silencieusement le prix effectif reçu pour la quantité courante.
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
    accessibleLabel:
      `Dès ${accessibleThresholdLabel(product.unit, offer.minimumQuantity)}, ` +
      `ancien prix ${formatCHF(product.price.normalNetCents)} par ${accessiblePriceUnit(product.unit)}, ` +
      `nouveau prix ${formatCHF(offer.finalNetCents)} par ${accessiblePriceUnit(product.unit)}.`,
  };
}

function thresholdQuantityLabel(unit: CatalogProductUnit, minimum: number): string {
  if (unit === 'KG') return `${minimum} cond.`;
  if (unit === 'PIECE') return `${minimum} ${minimum === 1 ? 'pièce' : 'pièces'}`;
  if (unit === 'BOUTEILLE') return `${minimum} ${minimum === 1 ? 'bouteille' : 'bouteilles'}`;
  return `${minimum} colis`;
}

function accessibleThresholdLabel(unit: CatalogProductUnit, minimum: number): string {
  if (unit === 'KG') {
    return `${minimum} ${minimum === 1 ? 'conditionnement' : 'conditionnements'}`;
  }
  return thresholdQuantityLabel(unit, minimum);
}

function accessiblePriceUnit(unit: CatalogProductUnit): string {
  if (unit === 'KG') return 'kilogramme';
  if (unit === 'PIECE') return 'pièce';
  if (unit === 'BOUTEILLE') return 'bouteille';
  return 'colis';
}
