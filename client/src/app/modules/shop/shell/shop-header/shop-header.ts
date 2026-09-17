import { Component, computed, inject, input } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';

import { SessionState } from '../../../../core/session/session-state';
import { CartState } from '../../state/cart-state';
import { ShopContextService } from '../shop-context';
import { ShopUserMenu } from '../shop-user-menu/shop-user-menu';

@Component({
  selector: 'app-shop-header',
  imports: [RouterLink, RouterLinkActive, ShopUserMenu],
  templateUrl: './shop-header.html',
  styleUrl: './shop-header.scss',
})
export class ShopHeader {
  private readonly session = inject(SessionState);
  private readonly context = inject(ShopContextService);
  readonly cart = inject(CartState);

  readonly logoutDisabled = input(false);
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
