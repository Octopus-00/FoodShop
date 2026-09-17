import { Component, computed, inject, input } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { filter, map } from 'rxjs';

import { SessionState } from '../../../../core/session/session-state';
import { CartState } from '../../state/cart-state';
import { ShopContextService } from '../shop-context';
import { ShopUserMenu } from '../shop-user-menu/shop-user-menu';

type ShopDestination = 'catalog' | 'orders' | 'cart' | 'account' | null;

@Component({
  selector: 'app-shop-primary-navigation',
  imports: [RouterLink, ShopUserMenu],
  templateUrl: './shop-primary-navigation.html',
  styleUrl: './shop-primary-navigation.scss',
})
export class ShopPrimaryNavigation {
  private readonly session = inject(SessionState);
  private readonly context = inject(ShopContextService);
  private readonly router = inject(Router);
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
    const identity = this.session.identity();
    return !(
      identity?.role === 'EMPLOYEE' &&
      identity.customerType === 'INDIVIDUAL' &&
      this.context.selectedCompanyId() === null
    );
  });
  readonly cartAccessibleName = computed(() => {
    const count = this.cart.lineCount();
    if (count === 0) {
      return 'Ouvrir le panier, aucune référence';
    }
    return `Ouvrir le panier, ${count} ${count === 1 ? 'référence' : 'références'}`;
  });
}

function destinationForUrl(url: string): ShopDestination {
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
