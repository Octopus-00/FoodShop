import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { Router, RouterLink } from '@angular/router';
import { finalize } from 'rxjs';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { SessionState } from '../../../../core/session/session-state';
import { QuantityInput } from '../../components/quantity-input/quantity-input';
import { checkoutRequestFromCart } from '../../data-access/checkout-api.mapper';
import { CheckoutRequestDto } from '../../data-access/checkout-api.models';
import { CheckoutApiService } from '../../data-access/checkout-api.service';
import { CartLine, QuantityTarget } from '../../models/cart.models';
import { formatBigIntCHF, unitLabel } from '../../models/shop-formatters';
import { CartSessionCoordinator } from '../../state/cart-session-coordinator';
import { CartState } from '../../state/cart-state';

@Component({
  selector: 'app-cart',
  imports: [MatButtonModule, QuantityInput, RouterLink],
  templateUrl: './cart.html',
  styleUrl: './cart.scss',
})
export class CartPage implements OnInit {
  readonly cart = inject(CartState);
  private readonly cartSession = inject(CartSessionCoordinator);
  private readonly authSession = inject(AuthSessionCoordinator);
  private readonly checkoutApi = inject(CheckoutApiService);
  private readonly router = inject(Router);
  private readonly session = inject(SessionState);
  private retryAttempt: CheckoutAttempt | null = null;

  readonly logoutPending = signal(false);
  readonly logoutError = signal<string | null>(null);
  readonly checkoutPending = signal(false);
  readonly checkoutError = signal<string | null>(null);
  readonly isIndividual = computed(
    () =>
      this.session.identity()?.role === 'USER' &&
      this.session.identity()?.customerType === 'INDIVIDUAL',
  );
  readonly formattedTotalNet = computed(() => formatBigIntCHF(this.cart.totalNetCents()));
  readonly lineViews = computed(() =>
    this.cart.lines().map((line) => ({
      line,
      target: quantityTarget(line, !this.checkoutPending()),
      unit: unitLabel(line.unit),
      netPrice: formatBigIntCHF(BigInt(line.effectiveNetCents)),
      netSubtotal: formatBigIntCHF(this.cart.lineNetCents(line)),
    })),
  );

  ngOnInit(): void {
    this.cartSession.synchronize();
  }

  hideBrokenImage(event: Event): void {
    (event.target as HTMLImageElement).hidden = true;
  }

  checkout(): void {
    if (this.checkoutPending() || this.cart.isEmpty()) {
      return;
    }

    const request = checkoutRequestFromCart(this.cart.lines(), this.cart.activeCompanyId());
    const fingerprint = JSON.stringify(request);
    if (this.retryAttempt?.fingerprint !== fingerprint) {
      this.retryAttempt = {
        fingerprint,
        key: this.checkoutApi.newIdempotencyKey(),
      };
    }

    const attempt = this.retryAttempt;
    this.checkoutPending.set(true);
    this.checkoutError.set(null);
    this.checkoutApi
      .checkout(request, attempt.key)
      .pipe(finalize(() => this.checkoutPending.set(false)))
      .subscribe({
        next: (result) => {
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

  logout(): void {
    if (this.logoutPending() || this.checkoutPending()) {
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
