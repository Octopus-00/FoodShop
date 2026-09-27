import { Component, input } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';

import { ShopPrimaryNavigation } from '../shop-primary-navigation/shop-primary-navigation';

@Component({
  selector: 'app-shop-header',
  imports: [RouterLink, RouterLinkActive, ShopPrimaryNavigation],
  templateUrl: './shop-header.html',
  styleUrl: './shop-header.scss',
})
/** Compose la marque et la navigation communes aux pages Shop sans posséder leur état métier. */
export class ShopHeader {
  // Une page en mutation peut bloquer le logout sans dupliquer la logique du menu utilisateur.
  readonly logoutDisabled = input(false);
}
