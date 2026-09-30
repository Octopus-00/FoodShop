import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { MatButtonModule } from '@angular/material/button';
import { Router, RouterLink } from '@angular/router';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { finalize } from 'rxjs';

import { FormatService } from '../../../../core/i18n/format.service';
import { LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopMascotComponent } from '../../../../shared/foodshop-mascot/foodshop-mascot';
import { QuantityInput } from '../../shared/quantity-input/quantity-input';
import { CartValidationApiService } from '../../data-access/cart-validation-api.service';
import { checkoutRequestFromCart } from '../../data-access/checkout-api.mapper';
import { CheckoutRequestDto } from '../../data-access/checkout-api.models';
import { CheckoutApiService } from '../../data-access/checkout-api.service';
import { CartLine, QuantityTarget } from '../../models/cart.models';
import {
  formatMilliValue,
  packageWeightMilliKg,
} from '../../models/package-v2';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { ShopSessionCoordinator } from '../../shell/shop-session-coordinator';
import { CartState } from '../../state/cart-state';

@Component({
  selector: 'app-cart',
  imports: [MatButtonModule, QuantityInput, RouterLink, ShopHeader, FoodShopMascotComponent, TranslocoPipe],
  templateUrl: './cart.html',
  styleUrl: './cart.scss',
})
export class CartPage implements OnInit {
  readonly cart = inject(CartState);
  private readonly shopSession = inject(ShopSessionCoordinator);
  private readonly checkoutApi = inject(CheckoutApiService);
  private readonly cartValidationApi = inject(CartValidationApiService);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly format = inject(FormatService);
  private readonly locale = inject(LocaleService);
  private readonly transloco = inject(TranslocoService);
  private retryAttempt: CheckoutAttempt | null = null;
  private validationGeneration = 0;

  readonly checkoutPending = signal(false);
  readonly checkoutError = signal<string | null>(null);
  readonly validationStatus = signal<'idle' | 'loading' | 'ready' | 'error'>('idle');
  readonly validationError = signal<string | null>(null);
  readonly unavailableProductIds = signal<ReadonlySet<string>>(new Set());
  readonly formattedTotalNet = computed(() => this.format.formatCurrency(this.cart.totalNetCents()));
  readonly pricesReady = computed(() => this.validationStatus() === 'ready');
  readonly canCheckout = computed(
    () => this.pricesReady() && this.unavailableProductIds().size === 0 && !this.cart.isEmpty(),
  );
  readonly lineViews = computed(() => {
    this.locale.activeLanguage();
    return this.cart.lines().map((line) => ({
      line,
      target: quantityTarget(
        line,
        this.pricesReady() &&
          !this.unavailableProductIds().has(line.productId) &&
          !this.checkoutPending(),
      ),
      unit: this.format.unitLabel(line.unit),
      quantitySummary: cartQuantityLabel(line, this.format, this.transloco),
      priceUnit: this.format.unitLabel(line.unit),
      packageWeight: cartPackageWeight(line, this.format),
      totalWeight: cartTotalWeight(line, this.format),
      netPrice: this.format.formatCurrency(BigInt(line.effectiveNetCents)),
      netSubtotal: this.format.formatCurrency(this.cart.lineNetCents(line)),
    }));
  });

  ngOnInit(): void {
    // L'ordre est intentionnel : restaurer le panier du bon binding avant d'envoyer ses lignes
    // à la validation serveur.
    this.shopSession.synchronizeCart();
    this.revalidateCart();
  }

  revalidateCart(): void {
    const generation = ++this.validationGeneration;
    this.validationError.set(null);
    this.unavailableProductIds.set(new Set());
    if (this.cart.isEmpty()) {
      this.validationStatus.set('ready');
      return;
    }
    const lines = this.cart.lines();
    const companyId = this.cart.activeCompanyId();
    // Un panier local cohérent peut être devenu obsolète : prix, promotion, poids, visibilité
    // ou stock sont donc relus sans encore créer de commande.
    const fingerprint = this.cart.validationFingerprint();
    this.validationStatus.set('loading');
    this.cartValidationApi
      .validate(lines, companyId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (result) => {
          // Génération et empreinte empêchent une ancienne réponse d'écraser un panier modifié
          // ou rattaché entre-temps à une autre Company.
          if (
            generation !== this.validationGeneration ||
            this.cart.validationFingerprint() !== fingerprint
          ) {
            return;
          }
          const returned = new Set([
            ...result.products.map((product) => product.id),
            ...result.unavailableProductIds,
          ]);
          if (
            returned.size !== lines.length ||
            lines.some((line) => !returned.has(line.productId))
          ) {
            this.validationStatus.set('error');
            this.validationError.set('shop.cart.errors.validation');
            return;
          }
          if (!this.cart.applyValidation(result.products, fingerprint)) {
            return;
          }
          this.unavailableProductIds.set(
            new Set([
              ...result.unavailableProductIds,
              ...result.products
                .filter((product) => !product.available)
                .map((product) => product.id),
            ]),
          );
          this.validationStatus.set('ready');
        },
        error: () => {
          if (generation !== this.validationGeneration) {
            return;
          }
          this.validationStatus.set('error');
          this.validationError.set('shop.cart.errors.validation');
        },
      });
  }

  updateQuantity(productId: string, quantity: string): void {
    const result = this.cart.setExistingQuantity(productId, quantity);
    if (result.ok) {
      this.revalidateCart();
    }
  }

  removeLine(productId: string): void {
    this.cart.remove(productId);
    this.revalidateCart();
  }

  hideBrokenImage(event: Event): void {
    (event.target as HTMLImageElement).hidden = true;
  }

  checkout(): void {
    if (this.checkoutPending() || !this.canCheckout()) {
      return;
    }

    const request = checkoutRequestFromCart(this.cart.lines(), this.cart.activeCompanyId());
    const fingerprint = JSON.stringify(request);
    // Une nouvelle intention logique reçoit une nouvelle clé. Un retry strictement identique
    // conserve la précédente afin que le backend puisse dédupliquer une réponse réseau ambiguë.
    if (this.retryAttempt?.fingerprint !== fingerprint) {
      this.retryAttempt = {
        fingerprint,
        key: this.checkoutApi.newIdempotencyKey(),
      };
    }

    const attempt = this.retryAttempt;
    // L'état pending bloque les doubles clics pour l'UX ; Idempotency-Key protège en plus la
    // répétition protocolaire d'une même création de commande.
    this.checkoutPending.set(true);
    this.checkoutError.set(null);
    this.checkoutApi
      .checkout(request, attempt.key)
      .pipe(finalize(() => this.checkoutPending.set(false)))
      .subscribe({
        next: (result) => {
          // Le panier et la tentative ne sont effacés qu'après le succès autoritaire du serveur.
          this.retryAttempt = null;
          this.cart.clear();
          void this.router.navigate(['/shop/order-success', result.orderNumber], {
            state: {
              confirmedOrderNumber: result.orderNumber,
              confirmedOrderId: result.orderId,
              totalTtcCents: result.totalTtcCents,
            },
          });
        },
        error: (error: unknown) => this.checkoutError.set(checkoutErrorMessage(error)),
      });
  }

}

function cartPackageWeight(line: CartLine, format: FormatService): string | null {
  const weight = packageWeightMilliKg(line.weightKg);
  return line.unit === 'KG' && weight !== null
    ? format.formatQuantity(formatMilliValue(weight), 'KG')
    : null;
}

function cartTotalWeight(line: CartLine, format: FormatService): string | null {
  const weight = packageWeightMilliKg(line.weightKg);
  return line.unit === 'KG' && weight !== null
    ? format.formatQuantity(formatMilliValue(weight * BigInt(line.quantity)), 'KG')
    : null;
}

function cartQuantityLabel(
  line: CartLine,
  format: FormatService,
  transloco: TranslocoService,
): string {
  if (line.unit !== 'KG') {
    return format.formatQuantity(line.quantity, line.unit);
  }
  const count = BigInt(line.quantity);
  const packageLabel = transloco.translate(
    count === 1n ? 'shop.cart.package.one' : 'shop.cart.package.other',
  );
  return `${format.formatNumber(count)} ${packageLabel}`;
}

interface CheckoutAttempt {
  readonly fingerprint: string;
  readonly key: string;
}

function quantityTarget(line: CartLine, enabled: boolean): QuantityTarget {
  return { id: line.productId, name: line.name, unit: line.unit, enabled };
}

function checkoutErrorMessage(error: unknown): string {
  if (!(error instanceof HttpErrorResponse)) {
    return 'shop.cart.errors.generic';
  }

  const code = httpErrorCode(error);
  switch (error.status) {
    case 400:
      return 'shop.cart.errors.invalidRequest';
    case 401:
      return 'shop.cart.errors.unauthorized';
    case 403:
      return code === 'csrf_invalid'
        ? 'shop.cart.errors.csrf'
        : 'shop.cart.errors.forbidden';
    case 404:
      return 'shop.cart.errors.productUnavailable';
    case 409:
      if (code === 'company_shop_closed') {
        return 'shop.cart.errors.companyClosed';
      }
      return 'shop.cart.errors.conflict';
    case 422:
      return 'shop.cart.errors.unprocessable';
    default:
      return 'shop.cart.errors.generic';
  }
}

function httpErrorCode(error: HttpErrorResponse): string | null {
  const body: unknown = error.error;
  if (typeof body !== 'object' || body === null || Array.isArray(body)) {
    return null;
  }
  const envelope = body as Record<string, unknown>;
  const detail = envelope['error'];
  if (typeof detail !== 'object' || detail === null || Array.isArray(detail)) {
    return null;
  }
  const code = (detail as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}
