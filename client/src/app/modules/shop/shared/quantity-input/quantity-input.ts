import { Component, computed, effect, input, output, signal } from '@angular/core';
import { TranslocoPipe } from '@jsverse/transloco';

import { QuantityTarget } from '../../models/cart.models';
import { parseCartQuantity } from '../../models/cart-quantity';

/**
 * Contrôle de saisie partagé qui conserve un brouillon local, mais laisse la
 * quantité engagée au parent. Seule une valeur canonique valide est émise.
 */
@Component({
  selector: 'app-quantity-input',
  imports: [TranslocoPipe],
  templateUrl: './quantity-input.html',
  styleUrl: './quantity-input.scss',
})
export class QuantityInput {
  private static nextId = 0;
  readonly target = input.required<QuantityTarget>();
  readonly quantity = input.required<string>();
  readonly allowZero = input(false);
  readonly quantityChange = output<string>();
  readonly draftValue = signal('0');
  readonly errorMessage = signal<string | null>(null);
  readonly editing = signal(false);
  readonly errorId = `quantity-error-${QuantityInput.nextId++}`;
  readonly minimum = computed(() => (this.allowZero() ? 0 : 1));

  constructor() {
    effect(() => {
      // Une mise à jour externe est adoptée hors édition sans écraser les
      // caractères que l'utilisateur est encore en train de saisir.
      if (!this.editing()) {
        this.draftValue.set(this.quantity());
        this.errorMessage.set(null);
      }
    });
  }

  handleFocus(): void {
    this.editing.set(true);
  }

  handleInput(event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.draftValue.set(value);

    if (value === '') {
      this.errorMessage.set(this.allowZero() ? null : 'shop.common.quantity.invalid');
      return;
    }
    const parsed = parseCartQuantity(value, this.target().unit);
    if (parsed !== null && (this.allowZero() || parsed.milliUnits > 0n)) {
      // L'output exprime une intention ; CatalogProductRow puis le parent décident
      // comment elle affecte CartState. Zéro peut ainsi signifier supprimer la ligne.
      this.quantityChange.emit(parsed.canonical);
      this.errorMessage.set(null);
      return;
    }
    this.errorMessage.set(
      value.includes('.') || value.includes(',')
        ? 'shop.common.quantity.integerRequired'
        : parsed?.milliUnits === 0n
          ? 'shop.common.quantity.minimumOne'
          : 'shop.common.quantity.invalid',
    );
  }

  handleBlur(): void {
    // Au blur, la valeur confirmée par le parent redevient l'autorité d'affichage.
    this.editing.set(false);
    this.draftValue.set(this.quantity());
    this.errorMessage.set(null);
  }
}
