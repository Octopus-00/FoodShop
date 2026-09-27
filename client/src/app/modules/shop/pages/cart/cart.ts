import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { MatButtonModule } from '@angular/material/button';
import { Router, RouterLink } from '@angular/router';
import { finalize } from 'rxjs';

import { FoodShopMascotComponent } from '../../../../shared/foodshop-mascot/foodshop-mascot';
import { QuantityInput } from '../../shared/quantity-input/quantity-input';
import { CartValidationApiService } from '../../data-access/cart-validation-api.service';
import { checkoutRequestFromCart } from '../../data-access/checkout-api.mapper';
import { CheckoutRequestDto } from '../../data-access/checkout-api.models';
import { CheckoutApiService } from '../../data-access/checkout-api.service';
import { CartLine, QuantityTarget } from '../../models/cart.models';
import {
  formatMilliValue,
  packageQuantityLabel,
  packageWeightMilliKg,
  priceUnitLabel,
} from '../../models/package-v2';
import { formatBigIntCHF, unitLabel } from '../../shared/shop-formatters';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { ShopSessionCoordinator } from '../../shell/shop-session-coordinator';
import { CartState } from '../../state/cart-state';

@Component({
  selector: 'app-cart',
  imports: [MatButtonModule, QuantityInput, RouterLink, ShopHeader, FoodShopMascotComponent],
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
  private retryAttempt: CheckoutAttempt | null = null;
  private validationGeneration = 0;

  readonly checkoutPending = signal(false);
  readonly checkoutError = signal<string | null>(null);
  readonly validationStatus = signal<'idle' | 'loading' | 'ready' | 'error'>('idle');
  readonly validationError = signal<string | null>(null);
  readonly unavailableProductIds = signal<ReadonlySet<string>>(new Set());
  readonly formattedTotalNet = computed(() => formatBigIntCHF(this.cart.totalNetCents()));
  readonly pricesReady = computed(() => this.validationStatus() === 'ready');
  readonly canCheckout = computed(
    () => this.pricesReady() && this.unavailableProductIds().size === 0 && !this.cart.isEmpty(),
  );
  readonly lineViews = computed(() =>
    this.cart.lines().map((line) => ({
      line,
      target: quantityTarget(
        line,
        this.pricesReady() &&
          !this.unavailableProductIds().has(line.productId) &&
          !this.checkoutPending(),
      ),
      unit: unitLabel(line.unit),
      quantitySummary: packageQuantityLabel(line.unit, line.quantity),
      priceUnit: priceUnitLabel(line.unit),
      packageWeight: cartPackageWeight(line),
      totalWeight: cartTotalWeight(line),
      netPrice: formatBigIntCHF(BigInt(line.effectiveNetCents)),
      netSubtotal: formatBigIntCHF(this.cart.lineNetCents(line)),
    })),
  );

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
            this.validationError.set('Impossible de vérifier les prix du panier. Réessayez.');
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
          this.validationError.set('Impossible de vérifier les prix du panier. Réessayez.');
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

function cartPackageWeight(line: CartLine): string | null {
  const weight = packageWeightMilliKg(line.weightKg);
  return line.unit === 'KG' && weight !== null ? formatMilliValue(weight) : null;
}

function cartTotalWeight(line: CartLine): string | null {
  const weight = packageWeightMilliKg(line.weightKg);
  return line.unit === 'KG' && weight !== null
    ? formatMilliValue(weight * BigInt(line.quantity))
    : null;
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
    return 'Impossible d’enregistrer la commande. Réessayez.';
  }

  const code = httpErrorCode(error);
  switch (error.status) {
    case 400:
      return 'Le panier contient une donnée invalide. Vérifiez les quantités.';
    case 401:
      return 'Votre session a expiré. Reconnectez-vous pour commander.';
    case 403:
      return code === 'csrf_invalid'
        ? 'La vérification de sécurité a échoué. Rechargez la page puis réessayez.'
        : 'Vous n’êtes pas autorisé à créer cette commande.';
    case 404:
      return 'Un produit du panier n’est plus disponible.';
    case 409:
      if (code === 'company_shop_closed') {
        return "Le Shop Company est actuellement fermé. Veuillez réessayer pendant les horaires d'ouverture.";
      }
      return 'Le panier n’est plus compatible avec le catalogue ou le stock. Vérifiez-le puis réessayez.';
    case 422:
      return 'La commande ne peut pas être traitée. Vérifiez votre profil et le montant minimum.';
    default:
      return 'Impossible d’enregistrer la commande. Réessayez.';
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
