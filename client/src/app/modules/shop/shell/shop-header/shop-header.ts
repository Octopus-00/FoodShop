import { Component, input } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';

import { ShopPrimaryNavigation } from '../shop-primary-navigation/shop-primary-navigation';

@Component({
  selector: 'app-shop-header',
  imports: [RouterLink, RouterLinkActive, ShopPrimaryNavigation],
  templateUrl: './shop-header.html',
  styleUrl: './shop-header.scss',
})
export class ShopHeader {
  readonly logoutDisabled = input(false);
}
