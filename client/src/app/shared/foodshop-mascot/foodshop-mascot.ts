import { Component, signal } from '@angular/core';

@Component({
  selector: 'app-foodshop-mascot',
  templateUrl: './foodshop-mascot.html',
  styleUrl: './foodshop-mascot.scss',
})
export class FoodShopMascotComponent {
  readonly shaking = signal(false);

  onHover(): void {
    if (window.matchMedia('(hover: hover)').matches) {
      this.shake();
    }
  }

  shake(): void {
    if (this.shaking() || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      return;
    }
    this.shaking.set(true);
  }

  finishShake(): void {
    this.shaking.set(false);
  }
}
