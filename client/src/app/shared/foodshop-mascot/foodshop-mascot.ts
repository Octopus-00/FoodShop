import { Component, signal } from '@angular/core';
import { TranslocoPipe } from '@jsverse/transloco';

@Component({
  selector: 'app-foodshop-mascot',
  imports: [TranslocoPipe],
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

  // L'animation ne se superpose pas et respecte la préférence système de réduction des mouvements.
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
