import { Component, computed, input, output } from '@angular/core';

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

interface CatalogPromotionOfferView {
  readonly minimumLabel: string;
  readonly oldPrice: string;
  readonly newPrice: string;
  readonly accessibleLabel: string;
}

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
  readonly product = input.required<CatalogProduct>();
  readonly quantity = input.required<string>();
  readonly quantityChanged = output<string>();

  readonly normalNet = computed(() => formatCHF(this.product().price.normalNetCents));
  readonly effectiveNet = computed(() => formatCHF(this.product().price.effectiveNetCents));
  readonly unit = computed(() => unitLabel(this.product().unit));
  readonly orderable = computed(
    () =>
      this.product().available &&
      isOrderablePackage(this.product().unit, this.product().weightKg),
  );
  readonly priceUnit = computed(() => priceUnitLabel(this.product().unit));
  readonly packageWeight = computed(() => catalogPackageWeight(this.product()));
  readonly promotionOffer = computed(() => promotionOfferView(this.product()));
  readonly quantityTarget = computed<QuantityTarget>(() => ({
    id: this.product().id,
    name: this.product().name,
    unit: this.product().unit,
    enabled: this.orderable(),
  }));

  hideBrokenImage(event: Event): void {
    (event.target as HTMLImageElement).hidden = true;
  }
}

function catalogPackageWeight(product: CatalogProduct): string | null {
  if (product.unit !== 'KG') return product.weightKg;
  const weight = packageWeightMilliKg(product.weightKg);
  return weight === null ? null : formatMilliValue(weight);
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
