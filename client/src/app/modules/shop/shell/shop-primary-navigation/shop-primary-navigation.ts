import { Component, computed, inject, input } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { filter, map } from 'rxjs';

import { LocaleService } from '../../../../core/i18n/locale.service';
import { SessionState } from '../../../../core/session/session-state';
import { CartState } from '../../state/cart-state';
import { ShopContextService } from '../shop-context';
import { ShopUserMenu } from '../shop-user-menu/shop-user-menu';

type ShopDestination = 'catalog' | 'orders' | 'cart' | 'account' | null;

@Component({
  selector: 'app-shop-primary-navigation',
  imports: [RouterLink, ShopUserMenu, TranslocoPipe],
  templateUrl: './shop-primary-navigation.html',
  styleUrl: './shop-primary-navigation.scss',
})
/** Adapte les destinations communes du Shop à la route, à l'identité et au contexte courant. */
export class ShopPrimaryNavigation {
  private readonly session = inject(SessionState);
  private readonly context = inject(ShopContextService);
  private readonly router = inject(Router);
  private readonly locale = inject(LocaleService);
  private readonly transloco = inject(TranslocoService);
  readonly cart = inject(CartState);

  readonly logoutDisabled = input(false);
  private readonly currentUrl = toSignal(
    this.router.events.pipe(
      filter((event): event is NavigationEnd => event instanceof NavigationEnd),
      map((event) => event.urlAfterRedirects),
    ),
    { initialValue: this.router.url },
  );

  readonly activeDestination = computed(() => destinationForUrl(this.currentUrl()));
  readonly cartAvailable = computed(() => {
    // Un Employee authentifié doit encore choisir sa Company : l'identité seule ne suffit pas
    // à déterminer le panier auquel la navigation doit mener.
    const identity = this.session.identity();
    return !(
      identity?.role === 'EMPLOYEE' &&
      identity.customerType === 'INDIVIDUAL' &&
      this.context.selectedCompanyId() === null
    );
  });
  readonly cartAccessibleName = computed(() => {
    this.locale.activeLanguage();
    // lineCount compte les références du panier et alimente ensemble badge et nom accessible.
    const count = this.cart.lineCount();
    if (count === 0) {
      return this.transloco.translate('shop.shell.cartAria.empty');
    }
    return this.transloco.translate(
      count === 1 ? 'shop.shell.cartAria.one' : 'shop.shell.cartAria.other',
      { count },
    );
  });
  readonly unavailableCartAccessibleName = computed(() => {
    this.locale.activeLanguage();
    return this.transloco.translate('shop.shell.cartAria.unavailable', {
      cart: this.cartAccessibleName(),
    });
  });
}

function destinationForUrl(url: string): ShopDestination {
  // Une famille de routes Orders, facture et confirmation partage la même destination active.
  const path = url.split(/[?#]/, 1)[0].replace(/\/$/, '') || '/';
  if (path === '/shop') {
    return 'catalog';
  }
  if (path === '/shop/cart') {
    return 'cart';
  }
  if (
    path === '/shop/orders' ||
    path.startsWith('/shop/orders/') ||
    path.startsWith('/shop/order-success/')
  ) {
    return 'orders';
  }
  if (path === '/shop/profile') {
    return 'account';
  }
  return null;
}
